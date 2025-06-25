//go:build !onnx

package llmservice

import "fmt"

// onnxService is a placeholder when the ONNX build tag is not enabled.
type onnxService struct{}

// NewONNXService returns an error unless compiled with the 'onnx' tag.
func NewONNXService(string) (Service, error) {
	return nil, fmt.Errorf("ONNX backend requires build tag 'onnx'")
}

func (o *onnxService) Generate(string, int, func(string) bool) error {
	return fmt.Errorf("ONNX backend disabled")
}

func (o *onnxService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("ONNX backend disabled")
}
