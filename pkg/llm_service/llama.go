//go:build cgo

package llm_service

import (
	"errors"
)

// LlamaService wraps the native llama.cpp bindings.
type LlamaService struct{ state *nativeLlama }

// New loads a GGUF model using the native library.
// Example:
//
//	svc, _ := llm_service.New("models/mistral.gguf")
func New(path string, opts ...any) (*LlamaService, error) {
	ll, err := newNative(path, 512)
	if err != nil {
		return nil, err
	}
	return &LlamaService{state: ll}, nil
}

// Generate erzeugt Text.  Zusätzliche Sampling-Parameter via PredictOption.
func (s *LlamaService) Generate(prompt string, _ ...any) (string, error) {
	if s.state == nil {
		return "", errors.New("llama service not initialised")
	}
	return "", errors.New("generate not implemented")
}

// Embeddings liefert Vektoren (nur wenn EnableEmbeddings() gesetzt war).
func (s *LlamaService) Embeddings(text string) ([]float32, error) {
	if s.state == nil {
		return nil, errors.New("llama service not initialised")
	}
	return nil, errors.New("embeddings not implemented")
}

// Close räumt die C-Ressourcen auf.
func (s *LlamaService) Close() {
	if s.state != nil {
		s.state.free()
	}
}
