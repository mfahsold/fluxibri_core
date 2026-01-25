// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Service calls a phi-mini embedding endpoint.
type Service struct {
	endpoint string
	client   *http.Client
}

const DefaultEndpoint = "http://localhost:8123"

// NewPhiMini creates a Service pointing at the given URL.
// The URL is trimmed of trailing slashes.
func NewPhiMini(url string) *Service {
	return &Service{
		endpoint: strings.TrimRight(url, "/"),
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

// NewFromEnv returns a Service configured via the PHI_MINI_ENDPOINT
// variable. The default is http://localhost:8123 when the variable
// is empty.
func NewFromEnv() *Service {
	url := viper.GetString("PHI_MINI_ENDPOINT")
	if url == "" {
		url = DefaultEndpoint
	}
	return NewPhiMini(url)
}

// ErrEnvEmbedderUnavailable indicates that no environment-driven embedding
// endpoint is configured.
var ErrEnvEmbedderUnavailable = errors.New("embedding service unavailable; set WARP_EMBED_ENDPOINT or PHI_MINI_ENDPOINT")

// EnvEmbedder represents an embedding provider that originates from
// environment configuration.
type EnvEmbedder struct {
	// Embed performs the embedding request.
	Embed func(string) ([]float64, error)
	// Endpoint is the resolved HTTP endpoint.
	Endpoint string
	// Source records which environment variable produced the endpoint.
	Source string
}

// SelectEnvEmbedder returns an embedding provider when either
// WARP_EMBED_ENDPOINT or PHI_MINI_ENDPOINT is configured. The first non-empty
// endpoint wins. When neither variable is set the function returns
// ErrEnvEmbedderUnavailable so callers can propagate a consistent diagnostic.
func SelectEnvEmbedder() (*EnvEmbedder, error) {
	endpoint := strings.TrimSpace(viper.GetString("WARP_EMBED_ENDPOINT"))
	source := "WARP_EMBED_ENDPOINT"
	if endpoint == "" {
		endpoint = strings.TrimSpace(viper.GetString("PHI_MINI_ENDPOINT"))
		source = "PHI_MINI_ENDPOINT"
	}
	if endpoint == "" {
		return nil, ErrEnvEmbedderUnavailable
	}

	svc := NewPhiMini(endpoint)
	return &EnvEmbedder{
		Embed:    svc.Embed,
		Endpoint: svc.endpoint,
		Source:   source,
	}, nil
}

// EmbedderFromEnv is retained for compatibility; prefer SelectEnvEmbedder for
// richer diagnostics. The helper returns a nil function when no endpoint is
// configured.
func EmbedderFromEnv() (func(string) ([]float64, error), string) {
	embedder, err := SelectEnvEmbedder()
	if err != nil {
		return nil, ""
	}
	if embedder == nil {
		return nil, ""
	}
	return embedder.Embed, embedder.Endpoint
}

// Encode returns the embedding vector for text.
func (s *Service) Encode(text string) ([]float32, error) {
	return s.EncodeCtx(context.Background(), text)
}

// EncodeCtx requests an embedding with context for timeout control.
const embedPath = "/embed"

func (s *Service) EncodeCtx(ctx context.Context, text string) ([]float32, error) {
	reqBody, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+embedPath, bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("phi-mini: %s", strings.TrimSpace(string(b)))
	}
	var out struct {
		Vector []float32 `json:"vector"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Vector, nil
}

// Embed returns a float64 slice for compatibility with other backends.
func (s *Service) Embed(text string) ([]float64, error) {
	vec32, err := s.EncodeCtx(context.Background(), text)
	if err != nil {
		return nil, err
	}
	vec := make([]float64, len(vec32))
	for i, v := range vec32 {
		vec[i] = float64(v)
	}
	return vec, nil
}
