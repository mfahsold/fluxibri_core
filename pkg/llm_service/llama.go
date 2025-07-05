package llm_service

import llama "github.com/go-skynet/go-llama.cpp"

type LlamaService struct {
	model *llama.LLama
}

func New(path string) (*LlamaService, error) {
	m, err := llama.New(path, &llama.Options{Embedding: embed.E5})
	if err != nil {
		return nil, err
	}
	return &LlamaService{model: m}, nil
}

func (s *LlamaService) Generate(prompt string) (string, error) {
	return s.model.Predict(prompt, nil)
}
