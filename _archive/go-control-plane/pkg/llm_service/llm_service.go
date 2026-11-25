// Package llm_service provides LLM service interface (stub implementation)
package llm_service

import "context"

// Service represents an LLM service
type Service interface {
	Generate(ctx context.Context, prompt string, opts GenerateOptions, callback func(string) bool) error
	Embed(input string) ([]float64, error)
	Close() error
}

// GenerateOptions configures text generation
type GenerateOptions struct {
	MaxTokens int
}

// NewFromEnv creates a new LLM service from environment variables
func NewFromEnv(modelPath string) (Service, error) {
	return &stubService{}, nil
}

// NewLLama creates a new LLM service with Llama backend
func NewLLama(modelPath string) (Service, error) {
	return &stubService{}, nil
}

// stubService is a stub implementation
type stubService struct{}

func (s *stubService) Generate(ctx context.Context, prompt string, opts GenerateOptions, callback func(string) bool) error {
	// Stub implementation - just call callback with empty string
	callback("")
	return nil
}

func (s *stubService) Embed(input string) ([]float64, error) {
	// Stub implementation - return empty embedding
	return []float64{}, nil
}

func (s *stubService) Close() error {
	// Stub implementation - no-op
	return nil
}
