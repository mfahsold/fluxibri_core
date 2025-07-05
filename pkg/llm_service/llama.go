//go:build cgo

package llm_service

import (
	"errors"

	llama "github.com/go-skynet/go-llama.cpp"
)

// LlamaService bietet eine minimale, versionsfeste Hülle um go-llama.cpp ≥ v0.6.
type LlamaService struct{ model *llama.LLama }

// New lädt ein GGUF-Modell.  Beispiel:
//
//	svc, _ := llm_service.New("models/mistral.gguf",
//	                          llama.EnableEmbeddings(),
//	                          llama.SetContext(4096))
func New(path string, opts ...llama.ModelOption) (*LlamaService, error) {
	m, err := llama.New(path, opts...) // neue, variadische Signatur :contentReference[oaicite:0]{index=0}
	if err != nil {
		return nil, err
	}
	return &LlamaService{model: m}, nil
}

// Generate erzeugt Text.  Zusätzliche Sampling-Parameter via PredictOption.
func (s *LlamaService) Generate(prompt string, pOpts ...llama.PredictOption) (string, error) {
	if s.model == nil {
		return "", errors.New("llama service not initialised")
	}
	return s.model.Predict(prompt, pOpts...)
}

// Embeddings liefert Vektoren (nur wenn EnableEmbeddings() gesetzt war).
func (s *LlamaService) Embeddings(text string) ([]float32, error) {
	if s.model == nil {
		return nil, errors.New("llama service not initialised")
	}
	return s.model.Embeddings(text)
}

// Close räumt die C-Ressourcen auf.
func (s *LlamaService) Close() {
	if s.model != nil {
		s.model.Free()
	}
}
