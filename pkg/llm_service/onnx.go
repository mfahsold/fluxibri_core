//go:build onnx && cgo

package llmservice

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	ort "github.com/yalue/onnxruntime_go"
)

// onnxService wraps an ONNX Runtime session.
type onnxService struct {
	session *ort.DynamicAdvancedSession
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
	if v := os.Getenv("WORKER_THREADS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			threads = n
		}
	}
	if err := opts.SetIntraOpNumThreads(threads); err != nil {
		return nil, err
	}
	s, err := ort.NewDynamicAdvancedSession(path, []string{"input_ids"}, []string{"logits"}, opts)
	if err != nil {
		ort.DestroyEnvironment()
		return nil, err
	}
	return &onnxService{session: s}, nil
}

// tokenize is a temporary placeholder until a real tokenizer is integrated.
func tokenize(text string) []int64 {
	words := strings.Fields(text)
	ids := make([]int64, len(words))
	for i := range words {
		ids[i] = int64(i)
	}
	return ids
}

func (o *onnxService) run(tokens []int64) ([]float32, error) {
	in, err := ort.NewTensorFromInt64Data(tokens, []int64{1, int64(len(tokens))})
	if err != nil {
		return nil, err
	}
	out, err := ort.NewEmptyTensor[float32](ort.NewShape(1, 1, 1))
	if err != nil {
		return nil, err
	}
	if err := o.session.Run([]*ort.Tensor[int64]{in}, []*ort.Tensor[float32]{out}); err != nil {
		return nil, err
	}
	return out.GetData(), nil
}

func (o *onnxService) Generate(prompt string, _ int, cb func(string) bool) error {
	tokens := tokenize(prompt)
	if _, err := o.run(tokens); err != nil {
		return err
	}
	// TODO: decode tokens from model output instead of echoing the prompt
	words := strings.Fields(prompt)
	for _, w := range words {
		if !cb(w + " ") {
			break
		}
	}
	return nil
}

func (o *onnxService) Embed(input string) ([]float64, error) {
	tokens := tokenize(input)
	data, err := o.run(tokens)
	if err != nil {
		return nil, err
	}
	vec := make([]float64, len(data))
	for i, v := range data {
		vec[i] = float64(v)
	}
	return vec, nil
}

func (o *onnxService) Close() error {
	if o.session != nil {
		if err := o.session.Destroy(); err != nil {
			return err
		}
	}
	ort.DestroyEnvironment()
	return nil
}
