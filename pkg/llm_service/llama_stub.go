//go:build !cgo

package llmservice

import "fmt"

type llamaService struct{}

func NewLLama(string) (Service, error) {
	return nil, fmt.Errorf("llama backend requires cgo")
}

func (l *llamaService) Generate(string, int, func(string) bool) error {
	return fmt.Errorf("llama backend unavailable")
}

func (l *llamaService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("llama backend unavailable")
}
