// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx && cgo

package latent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
	ort "github.com/yalue/onnxruntime_go"
)

var (
	ortOnce    sync.Once
	ortInitErr error
)

func ensureOrt() error {
	ortOnce.Do(func() {
		candidatePaths := collectOnnxruntimePaths()
		seen := make(map[string]struct{}, len(candidatePaths))
		var errors []string
		for _, rawPath := range candidatePaths {
			path := strings.TrimSpace(rawPath)
			if path == "" {
				continue
			}
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			ort.SetSharedLibraryPath(path)
			if err := ort.InitializeEnvironment(); err == nil {
				ortInitErr = nil
				return
			} else {
				errors = append(errors, fmt.Sprintf("%s: %v", path, err))
			}
		}
		if len(errors) > 0 {
			ortInitErr = fmt.Errorf("initialize onnxruntime with %d path candidates failed: %s", len(errors), strings.Join(errors, "; "))
		} else {
			ortInitErr = fmt.Errorf("initialize onnxruntime: no shared library paths provided")
		}
	})
	return ortInitErr
}

func collectOnnxruntimePaths() []string {
	// Allow manual override via environment variables. Honor the first non-empty entry
	// in priority order and support colon-delimited lists for multi-path overrides.
	envKeys := []string{
		"LATENT_ONNXRUNTIME_PATH",
		"ONNXRUNTIME_SHARED_LIBRARY",
		"ORT_SHARED_LIBRARY_PATH",
	}
	var paths []string
	for _, key := range envKeys {
		if val := strings.TrimSpace(viper.GetString(key)); val != "" {
			for _, segment := range strings.Split(val, string(os.PathListSeparator)) {
				segment = strings.TrimSpace(segment)
				if segment != "" {
					paths = append(paths, segment)
				}
			}
			break
		}
	}

	repoRootCandidates := []string{
		strings.TrimSpace(viper.GetString("FLUXIBRI_ROOT")),
		strings.TrimSpace(viper.GetString("REPO_ROOT")),
		detectExecutableDir(),
	}

	for _, root := range repoRootCandidates {
		if root == "" {
			continue
		}
		paths = appendGlobbed(paths,
			filepath.Join(root, ".venv-export", "lib", "python*", "site-packages", "onnxruntime", "capi", "libonnxruntime.so*"),
			filepath.Join(root, ".venv-export", "Lib", "site-packages", "onnxruntime", "capi", "onnxruntime.dll"),
		)
	}

	if venv := strings.TrimSpace(viper.GetString("VIRTUAL_ENV")); venv != "" {
		paths = appendGlobbed(paths,
			filepath.Join(venv, "lib", "python*", "site-packages", "onnxruntime", "capi", "libonnxruntime.so*"),
			filepath.Join(venv, "Lib", "site-packages", "onnxruntime", "capi", "onnxruntime.dll"),
		)
	}

	// Default search order prefers the export venv (quantized runtime) before system libs.
	defaultLibs := []string{
		"libonnxruntime.so",
		"/lib/aarch64-linux-gnu/libonnxruntime.so",
		"/usr/lib/aarch64-linux-gnu/libonnxruntime.so",
		"/lib/x86_64-linux-gnu/libonnxruntime.so",
		"/usr/lib/x86_64-linux-gnu/libonnxruntime.so",
		"/usr/local/lib/libonnxruntime.so",
	}

	// macOS deployments install ONNX Runtime as a dylib via brew or venv wheels.
	defaultLibs = append(defaultLibs,
		"libonnxruntime.dylib",
		"/usr/local/lib/libonnxruntime.dylib",
		"/usr/lib/libonnxruntime.dylib",
		"/opt/homebrew/lib/libonnxruntime.dylib",
	)

	// Windows wheels expose the DLL inside the site-packages capi directory and
	// allow colocating the DLL next to the binary.
	defaultLibs = append(defaultLibs,
		"onnxruntime.dll",
		filepath.Join(detectExecutableDir(), "onnxruntime.dll"),
	)

	if runtime.GOOS == "windows" {
		if programFiles := strings.TrimSpace(cfgpkg.GetEnvDirect("ProgramFiles")); programFiles != "" {
			defaultLibs = append(defaultLibs,
				filepath.Join(programFiles, "onnxruntime", "onnxruntime.dll"),
			)
		}
		if programFilesX86 := strings.TrimSpace(cfgpkg.GetEnvDirect("ProgramFiles(x86)")); programFilesX86 != "" {
			defaultLibs = append(defaultLibs,
				filepath.Join(programFilesX86, "onnxruntime", "onnxruntime.dll"),
			)
		}
	}

	paths = append(paths, defaultLibs...)
	return paths
}

func appendGlobbed(paths []string, patterns ...string) []string {
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		paths = append(paths, matches...)
	}
	return paths
}

func detectExecutableDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(exePath)
	if err == nil && resolved != "" {
		exePath = resolved
	}
	return filepath.Dir(exePath)
}

type onnxModelRunner struct {
	refineSession *ort.DynamicAdvancedSession
	decodeSession *ort.DynamicAdvancedSession
	opts          RunnerOptions
}

func loadModelRunnerInternal(opts RunnerOptions) (ModelRunner, error) {
	if err := ensureOrt(); err != nil {
		return nil, fmt.Errorf("initialize onnxruntime: %w", err)
	}
	if opts.RefineModelPath == "" {
		return nil, ErrModelNotConfigured
	}
	if err := applyRunnerDefaults(&opts); err != nil {
		return nil, fmt.Errorf("normalize runner options: %w", err)
	}

	refineSession, err := newOnnxSession(opts.RefineModelPath, []string{opts.PanelInputName}, []string{opts.LatentOutputName}, opts)
	if err != nil {
		return nil, fmt.Errorf("load refine session: %w", err)
	}

	var decodeSession *ort.DynamicAdvancedSession
	decodeInputs := []string{}
	if opts.DecodeLatentInputName != "" {
		decodeInputs = append(decodeInputs, opts.DecodeLatentInputName)
	}
	if opts.DecodeQuestionInputName != "" {
		decodeInputs = append(decodeInputs, opts.DecodeQuestionInputName)
	}
	if opts.DecodeModelPath != "" {
		decodeSession, err = newOnnxSession(opts.DecodeModelPath, decodeInputs, []string{opts.DecodeOutputName}, opts)
		if err != nil {
			refineSession.Destroy()
			return nil, fmt.Errorf("load decode session: %w", err)
		}
	}

	return &onnxModelRunner{
		refineSession: refineSession,
		decodeSession: decodeSession,
		opts:          opts,
	}, nil
}

func applyRunnerDefaults(opts *RunnerOptions) error {
	if opts.PanelInputName == "" {
		opts.PanelInputName = "panel"
	}
	if opts.LatentOutputName == "" {
		opts.LatentOutputName = "latent"
	}
	if opts.DecodeLatentInputName == "" {
		opts.DecodeLatentInputName = "latent"
	}
	if opts.DecodeOutputName == "" {
		opts.DecodeOutputName = "short_answer"
	}
	if opts.LatentSize <= 0 {
		opts.LatentSize = 32
	}
	if opts.VectorDim <= 0 {
		opts.VectorDim = 256
	}
	opts.Provider = strings.ToLower(strings.TrimSpace(opts.Provider))
	normalized, err := normalizeProvider(opts.Provider)
	if err != nil {
		return err
	}
	opts.Provider = normalized
	return nil
}

func newOnnxSession(modelPath string, inputNames, outputNames []string, opts RunnerOptions) (*ort.DynamicAdvancedSession, error) {
	sessOpts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer sessOpts.Destroy()
	if opts.Threads > 0 {
		_ = sessOpts.SetIntraOpNumThreads(opts.Threads)
		_ = sessOpts.SetInterOpNumThreads(opts.Threads)
	}

	switch opts.Provider {
	case "cpu":
		// Default execution provider (CPU) requires no extra configuration.
	case "cuda":
		cudaOpts, err := ort.NewCUDAProviderOptions()
		if err != nil {
			return nil, fmt.Errorf("init cuda provider: %w", err)
		}
		defer cudaOpts.Destroy()
		if err := sessOpts.AppendExecutionProviderCUDA(cudaOpts); err != nil {
			return nil, fmt.Errorf("append cuda provider: %w", err)
		}
	case "tensorrt":
		trtOpts, err := ort.NewTensorRTProviderOptions()
		if err != nil {
			return nil, fmt.Errorf("init tensorrt provider: %w", err)
		}
		defer trtOpts.Destroy()
		if err := sessOpts.AppendExecutionProviderTensorRT(trtOpts); err != nil {
			return nil, fmt.Errorf("append tensorrt provider: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported onnx provider %q (expected cpu, cuda, tensorrt)", opts.Provider)
	}

	return ort.NewDynamicAdvancedSession(modelPath, inputNames, outputNames, sessOpts)
}

func normalizeProvider(provider string) (string, error) {
	switch provider {
	case "", "cpu":
		return "cpu", nil
	case "onnx":
		return "cpu", nil
	case "cuda", "tensorrt":
		return provider, nil
	default:
		return "", fmt.Errorf("unsupported onnx provider %q (expected cpu, cuda, tensorrt)", provider)
	}
}

func (o *onnxModelRunner) Close() error {
	var err error
	if o.decodeSession != nil {
		err = o.decodeSession.Destroy()
		o.decodeSession = nil
	}
	if o.refineSession != nil {
		if destroyErr := o.refineSession.Destroy(); destroyErr != nil && err == nil {
			err = destroyErr
		}
		o.refineSession = nil
	}
	return err
}

func (o *onnxModelRunner) Refine(ctx context.Context, panel [][]float32) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(panel) == 0 {
		return nil, fmt.Errorf("onnx refine: empty panel")
	}
	vectorDim := len(panel[0])
	if vectorDim == 0 {
		return nil, fmt.Errorf("onnx refine: zero-length vectors")
	}
	flattened := make([]float32, len(panel)*vectorDim)
	for i, row := range panel {
		if len(row) != vectorDim {
			return nil, fmt.Errorf("onnx refine: vector %d dimension mismatch: got %d want %d", i, len(row), vectorDim)
		}
		start := i * vectorDim
		copy(flattened[start:start+vectorDim], row)
	}

	shape := ort.NewShape(1, int64(len(panel)), int64(vectorDim))
	inputTensor, err := ort.NewTensor[float32](shape, flattened)
	if err != nil {
		return nil, fmt.Errorf("onnx refine: create input tensor: %w", err)
	}
	defer inputTensor.Destroy()

	inputs := []ort.Value{inputTensor}
	outputs := []ort.Value{nil}
	if err := o.refineSession.Run(inputs, outputs); err != nil {
		return nil, fmt.Errorf("onnx refine: session run: %w", err)
	}

	outTensor, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		if outputs[0] != nil {
			outputs[0].Destroy()
		}
		return nil, fmt.Errorf("onnx refine: unexpected output type %T", outputs[0])
	}
	defer outTensor.Destroy()

	outData := outTensor.GetData()
	if len(outData) == 0 {
		return nil, fmt.Errorf("onnx refine: empty output tensor")
	}
	latentSize := o.opts.LatentSize
	vectorDim = o.opts.VectorDim
	if len(outData)%vectorDim != 0 {
		vectorDim = len(panel[0])
	}
	latentSize = len(outData) / vectorDim
	refined := make([][]float32, latentSize)
	written := latentSize
	for i := 0; i < latentSize; i++ {
		start := i * vectorDim
		end := start + vectorDim
		if end > len(outData) {
			written = i
			break
		}
		row := make([]float32, vectorDim)
		copy(row, outData[start:end])
		refined[i] = row
	}
	if written != latentSize {
		refined = refined[:written]
	}
	return refined, nil
}

func (o *onnxModelRunner) Decode(ctx context.Context, latentVectors [][]float32, question string) (string, float32, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if o.decodeSession == nil {
		return "", 0, ErrDecodeUnavailable
	}
	if len(latentVectors) == 0 {
		return "", 0, fmt.Errorf("onnx decode: empty latent vectors")
	}
	vectorDim := len(latentVectors[0])
	flattened := make([]float32, len(latentVectors)*vectorDim)
	for i, row := range latentVectors {
		if len(row) != vectorDim {
			return "", 0, fmt.Errorf("onnx decode: latent vector %d dimension mismatch: got %d want %d", i, len(row), vectorDim)
		}
		start := i * vectorDim
		copy(flattened[start:start+vectorDim], row)
	}

	latentShape := ort.NewShape(1, int64(len(latentVectors)), int64(vectorDim))
	latentTensor, err := ort.NewTensor[float32](latentShape, flattened)
	if err != nil {
		return "", 0, fmt.Errorf("onnx decode: latent tensor: %w", err)
	}
	defer latentTensor.Destroy()

	inputs := []ort.Value{}
	if o.opts.DecodeLatentInputName != "" {
		inputs = append(inputs, latentTensor)
	}
	if o.opts.DecodeQuestionInputName != "" {
		questionTensor, err := encodeQuestionTensor(question)
		if err != nil {
			return "", 0, fmt.Errorf("onnx decode: encode question: %w", err)
		}
		defer questionTensor.Destroy()
		inputs = append(inputs, questionTensor)
	}

	outputs := []ort.Value{nil}
	if err := o.decodeSession.Run(inputs, outputs); err != nil {
		return "", 0, fmt.Errorf("onnx decode: session run: %w", err)
	}

	// Check output type - ONNX Runtime only supports numeric types in TensorData
	// String outputs would need special handling via GetStringData() if available
	switch out := outputs[0].(type) {
	case *ort.Tensor[float32]:
		defer out.Destroy()
		vals := out.GetData()
		if len(vals) == 0 {
			return "", 0, fmt.Errorf("onnx decode: empty float output")
		}
		summary := summarizeLogits(vals)
		return summary.Text, summary.Confidence, nil
	case *ort.Tensor[int64]:
		// Token IDs output - would need tokenizer to decode
		defer out.Destroy()
		tokens := out.GetData()
		if len(tokens) == 0 {
			return "", 0, fmt.Errorf("onnx decode: empty token output")
		}
		// For now, just return token count as placeholder
		return fmt.Sprintf("[%d tokens]", len(tokens)), 0.75, nil
	default:
		if outputs[0] != nil {
			outputs[0].Destroy()
		}
		return "", 0, fmt.Errorf("onnx decode: unsupported output type %T (expected float32 or int64)", outputs[0])
	}
}

type decodeSummary struct {
	Text       string
	Confidence float32
}

func summarizeLogits(vals []float32) decodeSummary {
	var max float32
	var sum float32
	for _, v := range vals {
		if v > max {
			max = v
		}
		sum += v
	}
	avg := sum / float32(len(vals))
	conf := max
	if max != 0 {
		conf = avg / max
	}
	if conf < 0 {
		conf = 0
	}
	if conf > 1 {
		conf = 1
	}
	return decodeSummary{
		Text:       fmt.Sprintf("Latent decode logits summary: avg=%.3f max=%.3f (dim=%d)", avg, max, len(vals)),
		Confidence: conf,
	}
}

func encodeQuestionTensor(question string) (*ort.Tensor[int64], error) {
	if question == "" {
		return ort.NewTensor[int64](ort.NewShape(1, 1), []int64{0})
	}
	runes := []rune(question)
	tokens := make([]int64, len(runes))
	for i, r := range runes {
		tokens[i] = int64(r)
	}
	shape := ort.NewShape(1, int64(len(tokens)))
	return ort.NewTensor[int64](shape, tokens)
}
