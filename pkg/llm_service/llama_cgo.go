//go:build cgo

package llmservice

import (
	llama "github.com/go-skynet/go-llama.cpp"
)

type llamaService struct{ model *llama.LLama }

func NewLLama(path string) (Service, error) {
	m, err := llama.New(path)
	if err != nil {
		return nil, err
	}
	return &llamaService{model: m}, nil
}

func (l *llamaService) Generate(prompt string, threads int, cb func(string) bool) error {
	_, err := l.model.Predict(prompt,
		llama.SetThreads(threads),
		llama.SetTokenCallback(cb))
	return err
}
