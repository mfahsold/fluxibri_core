// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// OllamaService calls an Ollama embedding endpoint.
type OllamaService struct {
	endpoint string
	Model    string // Exported for logging
	client   *http.Client
}

// NewOllama creates an OllamaService pointing at the given URL with the specified model.
func NewOllama(url, model string) *OllamaService {
	if model == "" {
		model = "nomic-embed-text" // Default embedding model
	}
	return &OllamaService{
		endpoint: strings.TrimRight(url, "/"),
		Model:    model,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

// NewOllamaFromEnv returns an OllamaService configured via environment variables.
// Uses OLLAMA_EMBED_URL (or OLLAMA_URL) and OLLAMA_EMBED_MODEL.
func NewOllamaFromEnv() *OllamaService {
	url := viper.GetString("OLLAMA_EMBED_URL")
	if url == "" {
		url = viper.GetString("OLLAMA_URL")
	}
	if url == "" {
		url = "http://localhost:11434"
	}

	model := viper.GetString("OLLAMA_EMBED_MODEL")
	if model == "" {
		model = "nomic-embed-text"
	}

	return NewOllama(url, model)
}

// Embed returns the embedding vector for text using Ollama's API.
func (s *OllamaService) Embed(text string) ([]float64, error) {
	return s.EmbedCtx(context.Background(), text)
}

// EmbedCtx requests an embedding with context for timeout control.
func (s *OllamaService) EmbedCtx(ctx context.Context, text string) ([]float64, error) {
	// Ollama expects: POST /api/embeddings
	// Body: {"model": "nomic-embed-text", "prompt": "text"}
	// Response: {"embedding": [0.1, 0.2, ...]}

	reqBody, err := json.Marshal(map[string]string{
		"model":  s.Model,
		"prompt": text,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+"/api/embeddings", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama embedding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama embedding: HTTP %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Embedding []float64 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("ollama embedding: decode failed: %w", err)
	}

	if len(result.Embedding) == 0 {
		return nil, fmt.Errorf("ollama embedding: empty vector returned")
	}

	return result.Embedding, nil
}
