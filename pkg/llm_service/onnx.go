// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx && cgo

package llm_service

import (
	"context"
	"fmt"
	"hash/fnv"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/viper"
	ort "github.com/yalue/onnxruntime_go"
)

func elemSize(t ort.TensorElementDataType) int {
	switch t {
	case ort.TensorElementDataTypeFloat16, ort.TensorElementDataTypeBFloat16,
		ort.TensorElementDataTypeUint16, ort.TensorElementDataTypeInt16:
		return 2
	case ort.TensorElementDataTypeDouble, ort.TensorElementDataTypeUint64,
		ort.TensorElementDataTypeInt64:
		return 8
	case ort.TensorElementDataTypeFloat, ort.TensorElementDataTypeUint32,
		ort.TensorElementDataTypeInt32:
		return 4
	default:
		return 1
	}
}

// onnxService wraps an ONNX Runtime session.
type pastInput struct {
	name     string
	shape    ort.Shape
	dataType ort.TensorElementDataType
}

type onnxService struct {
	session    *ort.DynamicAdvancedSession
	pastInputs []pastInput
	past       []ort.Value
	// maskBuf is reused to build attention masks and avoid per-step allocations.
	maskBuf []int64
}

// NewONNXService loads the model at path when compiled with the 'onnx' tag.
func NewONNXService(path string) (Service, error) {
	if err := ort.InitializeEnvironment(); err != nil {
		return nil, err
	}
	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	threads := runtime.NumCPU()
	if v := viper.GetString("WORKER_THREADS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			threads = n
		}
	}
	if err := opts.SetIntraOpNumThreads(threads); err != nil {
		return nil, err
	}

	inputNames := []string{"input_ids", "attention_mask"}
	var pastInputs []pastInput
	var outputNames []string // Start with empty, detect from model
	infos, outs, err := ort.GetInputOutputInfo(path)
	if err == nil {
		// Detect outputs from model metadata
		for _, out := range outs {
			// For embedding models: last_hidden_state, token_embeddings, etc.
			// For LLM models: logits, past_key_values.*
			if out.Name == "last_hidden_state" || out.Name == "token_embeddings" ||
				out.Name == "logits" || out.Name == "pooler_output" ||
				strings.HasPrefix(out.Name, "past_key_values") {
				outputNames = append(outputNames, out.Name)
			}
		}
		// If no known outputs found, use first output
		if len(outputNames) == 0 && len(outs) > 0 {
			outputNames = append(outputNames, outs[0].Name)
		}

		for _, inf := range infos {
			if strings.HasPrefix(inf.Name, "past_key_values") {
				inputNames = append(inputNames, inf.Name)
				shape := make(ort.Shape, len(inf.Dimensions))
				copy(shape, inf.Dimensions)
				for i, d := range shape {
					if d < 0 {
						shape[i] = 1
					}
				}
				pastInputs = append(pastInputs, pastInput{
					name:     inf.Name,
					shape:    shape,
					dataType: inf.DataType,
				})
			}
		}
	} else {
		// Fallback if GetInputOutputInfo fails: assume LLM model
		outputNames = []string{"logits"}
	}

	s, err := ort.NewDynamicAdvancedSession(path, inputNames, outputNames, opts)
	if err != nil {
		ort.DestroyEnvironment()
		return nil, err
	}
	past, err := initPast(pastInputs)
	if err != nil {
		s.Destroy()
		ort.DestroyEnvironment()
		return nil, err
	}
	return &onnxService{session: s, pastInputs: pastInputs, past: past}, nil
}

var (
	tokenMu   sync.Mutex
	tokenToID = map[uint64]int64{}
	idToToken []string
)

func hashToken(w string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(w))
	return h.Sum64()
}

// tokenize maps each distinct word to a stable integer ID.
func tokenize(text string) []int64 {
	words := strings.Fields(text)
	ids := make([]int64, len(words))
	tokenMu.Lock()
	defer tokenMu.Unlock()
	for i, w := range words {
		h := hashToken(w)
		id, ok := tokenToID[h]
		if !ok {
			id = int64(len(idToToken))
			tokenToID[h] = id
			idToToken = append(idToToken, w)
		}
		ids[i] = id
	}
	return ids
}

func (o *onnxService) run(tokens []int64) ([]float32, []ort.Value, error) {
	shape := ort.NewShape(1, int64(len(tokens)))
	in, err := ort.NewTensor[int64](shape, tokens)
	if err != nil {
		return nil, nil, err
	}
	maskData := o.ensureMask(len(tokens))
	mask, err := ort.NewTensor[int64](shape, maskData)
	if err != nil {
		return nil, nil, err
	}

	inputs := []ort.Value{in, mask}
	temp := []ort.Value{in, mask}
	if o.past == nil {
		o.past, err = initPast(o.pastInputs)
		if err != nil {
			for _, v := range temp {
				if v != nil {
					v.Destroy()
				}
			}
			return nil, nil, err
		}
	}
	for _, t := range o.past {
		inputs = append(inputs, t)
	}

	outputs := make([]ort.Value, 1+len(o.past))
	if err := o.session.Run(inputs, outputs); err != nil {
		for _, v := range temp {
			if v != nil {
				v.Destroy()
			}
		}
		return nil, nil, err
	}
	for _, v := range temp {
		if v != nil {
			v.Destroy()
		}
	}
	out, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, nil, fmt.Errorf("unexpected output type %T", outputs[0])
	}
	data := out.GetData()
	out.Destroy()
	return data, outputs[1:], nil
}

// ensureMask returns a slice of length n filled with 1s, reusing the
// service's buffer to avoid heap growth when decoding token-by-token.
func (o *onnxService) ensureMask(n int) []int64 {
	if cap(o.maskBuf) < n {
		o.maskBuf = make([]int64, n)
	}
	o.maskBuf = o.maskBuf[:n]
	for i := 0; i < n; i++ {
		o.maskBuf[i] = 1
	}
	return o.maskBuf
}

func (o *onnxService) Generate(ctx context.Context, prompt string, _ GenerateOptions, cb func(string) bool) error {
	ids := tokenize(prompt)
	if _, _, err := o.run(ids); err != nil {
		return err
	}
	ids = ids[len(ids)-1:]
	for {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		logits, pastOut, err := o.run(ids)
		if err != nil {
			return err
		}
		id := sampleGreedy(logits)
		tok := decode(id)
		if !cb(tok + " ") {
			break
		}
		ids = []int64{id}
		updatePast(o.past, pastOut)
	}
	return nil
}

func (o *onnxService) Embed(input string) ([]float64, error) {
	tokens := tokenize(input)
	data, _, err := o.run(tokens)
	if err != nil {
		return nil, err
	}

	// For sentence-transformers models: output shape is [batch_size, seq_len, hidden_dim]
	// Flattened as: batch_size * seq_len * hidden_dim
	// We need to mean-pool over seq_len dimension to get [batch_size, hidden_dim]
	seqLen := len(tokens)
	if seqLen == 0 {
		return nil, fmt.Errorf("empty input tokens")
	}

	// Detect if this is a sentence-transformers model (3D output) or LLM (2D logits)
	// Sentence-transformers: len(data) = seqLen * hiddenDim (e.g., 23 * 384 = 8832)
	// LLM logits: len(data) = seqLen * vocabSize (e.g., 1 * 32000)

	// Common sentence-transformers hidden dims: 384, 768, 1024
	// If len(data) is divisible by seqLen and quotient is in [128, 2048], assume embeddings
	if len(data)%seqLen == 0 {
		hiddenDim := len(data) / seqLen
		if hiddenDim >= 128 && hiddenDim <= 2048 {
			// Mean pooling over sequence dimension
			vec := make([]float64, hiddenDim)
			for i := 0; i < hiddenDim; i++ {
				sum := float64(0)
				for j := 0; j < seqLen; j++ {
					sum += float64(data[j*hiddenDim+i])
				}
				vec[i] = sum / float64(seqLen)
			}
			return vec, nil
		}
	}

	// Fallback: return raw data (for LLM models or unknown shapes)
	vec := make([]float64, len(data))
	for i, v := range data {
		vec[i] = float64(v)
	}
	return vec, nil
}

func (o *onnxService) Close() error {
	if o.session != nil {
		o.session.Destroy()
		for _, v := range o.past {
			if v != nil {
				v.Destroy()
			}
		}
		ort.DestroyEnvironment()
	}
	return nil
}

// GetLastMetrics returns nil (ONNX backend doesn't provide token metrics)
func (o *onnxService) GetLastMetrics() *TokenMetrics { return nil }

// initPast allocates the past_key_values tensors for the model. The actual
// shapes depend on the exported ONNX graph and will be filled in once the
// tokenizer and decoding logic are ready.
func initPast(inputs []pastInput) ([]ort.Value, error) {
	past := make([]ort.Value, len(inputs))
	for i, p := range inputs {
		shape := make(ort.Shape, len(p.shape))
		copy(shape, p.shape)
		for j, d := range shape {
			if d < 0 {
				shape[j] = 1
			}
		}
		count := int(shape.FlattenedSize()) * elemSize(p.dataType)
		zeros := make([]byte, count)
		t, err := ort.NewCustomDataTensor(shape, zeros, p.dataType)
		if err != nil {
			for _, v := range past {
				if v != nil {
					v.Destroy()
				}
			}
			return nil, err
		}
		past[i] = t
	}
	return past, nil
}

// forward runs a single inference step. Only the token IDs and past tensors are
// passed in. Future versions will reuse the past outputs to speed up decoding.
func forward(sess *ort.DynamicAdvancedSession, ids []int64, past []ort.Value) ([]float32, []ort.Value, error) {
	shape := ort.NewShape(1, int64(len(ids)))
	input, err := ort.NewTensor[int64](shape, ids)
	if err != nil {
		return nil, nil, err
	}
	maskData := make([]int64, len(ids))
	for i := range maskData {
		maskData[i] = 1
	}
	mask, err := ort.NewTensor[int64](shape, maskData)
	if err != nil {
		input.Destroy()
		return nil, nil, err
	}

	temp := []ort.Value{input, mask}
	inputs := []ort.Value{input, mask}
	inputs = append(inputs, past...)

	outputs := make([]ort.Value, 1+len(past))
	if err := sess.Run(inputs, outputs); err != nil {
		for _, v := range temp {
			if v != nil {
				v.Destroy()
			}
		}
		return nil, nil, err
	}
	for _, v := range temp {
		if v != nil {
			v.Destroy()
		}
	}

	out, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, nil, fmt.Errorf("unexpected output type %T", outputs[0])
	}
	data := out.GetData()
	out.Destroy()
	return data, outputs[1:], nil
}

// sampleGreedy picks the highest logit as the next token. More advanced
// sampling will arrive later.
func sampleGreedy(logits []float32) int64 {
	var id int64
	var best float32
	for i, v := range logits {
		if i == 0 || v > best {
			id = int64(i)
			best = v
		}
	}
	return id
}

// decode converts a token ID back to text. The real tokenizer will handle
// merges and UTF-8 once implemented.
func decode(id int64) string {
	if id >= 0 && int(id) < len(idToToken) {
		return idToToken[id]
	}
	return fmt.Sprintf("<%d>", id)
}

// updatePast replaces the contents of the past tensors with the values produced
// by the last forward call. This is a placeholder until the graph outputs are
// parsed properly.
func updatePast(past []ort.Value, states []ort.Value) {
	for i := range past {
		if i >= len(states) || states[i] == nil {
			continue
		}
		if past[i] != nil {
			past[i].Destroy()
		}
		past[i] = states[i]
	}
}
