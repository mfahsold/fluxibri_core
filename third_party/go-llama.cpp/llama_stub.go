//go:build !cgo

package llama

import "fmt"

// LLama provides a minimal stub when CGO is disabled.
type LLama struct{}

// New always returns an error when CGO is disabled.
func New(string, ...ModelOption) (*LLama, error) {
	return &LLama{}, fmt.Errorf("llama backend requires cgo")
}

// Free is a no-op for the stub.
func (l *LLama) Free() {}

// Predict reports that CGO is required.
func (l *LLama) Predict(string, ...PredictOption) (string, error) {
	return "", fmt.Errorf("llama backend requires cgo")
}

// Embeddings reports that CGO is required.
func (l *LLama) Embeddings(string, ...PredictOption) ([]float32, error) {
	return nil, fmt.Errorf("llama backend requires cgo")
}

// LoadState reports that CGO is required.
func (l *LLama) LoadState(string) error { return fmt.Errorf("llama backend requires cgo") }

// SaveState reports that CGO is required.
func (l *LLama) SaveState(string) error { return fmt.Errorf("llama backend requires cgo") }

// TokenEmbeddings reports that CGO is required.
func (l *LLama) TokenEmbeddings([]int, ...PredictOption) ([]float32, error) {
	return nil, fmt.Errorf("llama backend requires cgo")
}

// TokenizeString reports that CGO is required.
func (l *LLama) TokenizeString(string, ...PredictOption) (int32, []int32, error) {
	return 0, nil, fmt.Errorf("llama backend requires cgo")
}

// Eval reports that CGO is required.
func (l *LLama) Eval(string, ...PredictOption) error { return fmt.Errorf("llama backend requires cgo") }

// SpeculativeSampling reports that CGO is required.
func (l *LLama) SpeculativeSampling(*LLama, string, ...PredictOption) (string, error) {
	return "", fmt.Errorf("llama backend requires cgo")
}
