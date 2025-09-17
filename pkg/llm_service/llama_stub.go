//go:build !cgo || !llama

package llm_service

import "fmt"

type llamaService struct{}

var _ Service = (*llamaService)(nil)

// NewLLama reports that the llama.cpp backend is unavailable when the project
// was built without CGO support.
func NewLLama(string) (Service, error) {
	return nil, fmt.Errorf("llama backend requires cgo")
}

// Generate always fails in the stub build.
func (l *llamaService) Generate(string, GenerateOptions, func(string) bool) error {
	return fmt.Errorf("llama backend unavailable")
}

// Embed likewise does nothing.
func (l *llamaService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("llama backend unavailable")
}

func (l *llamaService) Close() error { return fmt.Errorf("llama backend unavailable") }
