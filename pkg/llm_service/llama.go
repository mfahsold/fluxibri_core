package llm_service

import (
	"errors"

	llama "github.com/go-skynet/go-llama.cpp"
)

// LlamaService kapselt ein *llama.LLama‑Handle und stellt eine schlanke API bereit.
type LlamaService struct{ model *llama.LLama }

// New lädt ein GGUF/llama.cpp‑Modell.
// Beispiel:  New("models/mistral.gguf", llama.SetContext(4096), llama.EnableEmbeddings())
func New(path string, opts ...llama.ModelOption) (*LlamaService, error) {
	m, err := llama.New(path, opts...) // neue API: variadische ModelOption
	if err != nil {
		return nil, err
	}
	return &LlamaService{model: m}, nil
}

// Generate ruft das Llama-Predict‑Binding auf.
func (s *LlamaService) Generate(prompt string, pOpts ...llama.PredictOption) (string, error) {
	if s.model == nil {
		return "", errors.New("llama service not initialised")
	}
	return s.model.Predict(prompt, pOpts...)
}

// Embeddings liefert Vektoren – nur verfügbar, wenn EnableEmbeddings() beim Laden gesetzt war.
func (s *LlamaService) Embeddings(text string) ([]float32, error) {
	if s.model == nil {
		return nil, errors.New("llama service not initialised")
	}
	return s.model.Embeddings(text)
}

// Close gibt alle C‑Ressourcen frei.
func (s *LlamaService) Close() {
	if s.model != nil {
		s.model.Free()
	}
}
