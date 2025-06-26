//go:build !onnx

package llmservice

import "fmt"

// onnxService is a no-op implementation used when the `onnx` build tag is
// missing. The real backend depends on CGO and ONNX Runtime, so this stub keeps
// the codebase buildable without those dependencies.
type onnxService struct{}

// NewONNXService reports that the ONNX backend is unavailable unless the
// package was compiled with the `onnx` build tag.
func NewONNXService(string) (Service, error) {
	return nil, fmt.Errorf("ONNX backend requires build tag 'onnx'")
}

// Generate always fails because the ONNX backend was not compiled in.
func (o *onnxService) Generate(string, int, func(string) bool) error {
	return fmt.Errorf("ONNX backend disabled")
}

// Embed always fails for the same reason as Generate.
func (o *onnxService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("ONNX backend disabled")
}

func (o *onnxService) Close() error { return fmt.Errorf("ONNX backend disabled") }
