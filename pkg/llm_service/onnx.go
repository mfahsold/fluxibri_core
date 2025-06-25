//go:build onnx && cgo

package llmservice

import (
	"fmt"
	"os"
	"runtime"
	"strconv"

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

func (o *onnxService) Generate(string, int, func(string) bool) error {
	return fmt.Errorf("Generate not implemented for ONNX backend")
}

func (o *onnxService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("Embed not implemented for ONNX backend")
}
