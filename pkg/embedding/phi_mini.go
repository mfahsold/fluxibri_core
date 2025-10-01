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
	"os"
	"strings"
	"time"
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
	url := os.Getenv("PHI_MINI_ENDPOINT")
	if url == "" {
		url = DefaultEndpoint
	}
	return NewPhiMini(url)
}

// EmbedderFromEnv returns a phi-mini Embed function when either
// WARP_EMBED_ENDPOINT or PHI_MINI_ENDPOINT is configured. The first non-empty
// endpoint wins and the helper returns nil when neither is set so callers can
// skip embedding gracefully.
func EmbedderFromEnv() (func(string) ([]float64, error), string) {
	endpoint := strings.TrimSpace(os.Getenv("WARP_EMBED_ENDPOINT"))
	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv("PHI_MINI_ENDPOINT"))
	}
	if endpoint == "" {
		return nil, ""
	}
	svc := NewPhiMini(endpoint)
	return svc.Embed, svc.endpoint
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
