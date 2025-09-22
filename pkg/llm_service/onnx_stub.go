//go:build !onnx
// +build !onnx

package llm_service

import "fmt"

// NewONNXService is a stub for the ONNX backend when built without the 'onnx' tag.
func NewONNXService(path string) (Service, error) {
	return nil, fmt.Errorf("onnx backend not implemented")
}
