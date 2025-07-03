//go:build cgo

package llmservice

import (
	"os"
	"strconv"

	llama "github.com/go-skynet/go-llama.cpp"
)

type llamaService struct{ model *llama.LLama }

// NewLLama loads a local llama.cpp model via CGO.
func NewLLama(path string) (Service, error) {
	if os.Getenv("LLAMA_SKIP_LOAD") == "1" {
		return &llamaService{}, nil
	}
	opts := []llama.ModelOption{}
	if v := os.Getenv("LLAMA_GPU_LAYERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			opts = append(opts, llama.SetGPULayers(n))
		}
	}
	m, err := llama.New(path, opts...)
	if err != nil {
		return nil, err
	}
	return &llamaService{model: m}, nil
}

// Generate streams tokens from the loaded llama.cpp model.
func (l *llamaService) Generate(prompt string, threads int, cb func(string) bool) error {
	_, err := l.model.Predict(prompt,
		llama.SetThreads(threads),
		llama.SetTokenCallback(cb))
	return err
}

// Embed returns the embedding vector for the given input.
func (l *llamaService) Embed(input string) ([]float64, error) {
	vec32, err := l.model.Embeddings(input)
	if err != nil {
		return nil, err
	}
	vec := make([]float64, len(vec32))
	for i, v := range vec32 {
		vec[i] = float64(v)
	}
	return vec, nil
}

// Close frees resources associated with the llama model.
func (l *llamaService) Close() error {
	if l.model != nil {
		l.model.Free()
	}
	return nil
}
