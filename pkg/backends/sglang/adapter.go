// Package sglang provides a backend adapter for SGLang inference engine.
// SGLang excels at structured outputs and high-throughput batching.
package sglang

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backends"
	fluxconfig "github.com/mfahsold/fluxibri_core/pkg/config"
)

func init() {
	backends.Register(backends.BackendSGLang, NewSGLangBackend)
}

// SGLangBackend communicates with an SGLang server via HTTP.
type SGLangBackend struct {
	config   backends.BackendConfig
	client   *http.Client
	endpoint string
}

// NewSGLangBackend creates a new SGLang backend instance.
func NewSGLangBackend(config backends.BackendConfig) (backends.Backend, error) {
	if config.Endpoint == "" {
		return nil, fmt.Errorf("SGLang backend requires endpoint configuration")
	}

	return &SGLangBackend{
		config:   config,
		endpoint: config.Endpoint,
		client: &http.Client{
			Timeout: fluxconfig.SGLangDefaultTimeout(),
		},
	}, nil
}

// Initialize checks connectivity to SGLang server.
func (b *SGLangBackend) Initialize(ctx context.Context, config backends.BackendConfig) error {
	b.config = config
	b.endpoint = config.Endpoint

	// Health check
	if err := b.Health(ctx); err != nil {
		return fmt.Errorf("SGLang server not ready: %w", err)
	}

	return nil
}

// Generate produces text using SGLang's API.
func (b *SGLangBackend) Generate(ctx context.Context, req backends.GenerateRequest) (*backends.GenerateResponse, error) {
	startTime := time.Now()

	// Build SGLang request
	reqBody := SGLangGenerateRequest{
		Text:        req.Prompt,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		TopK:        req.TopK,
		Stop:        req.StopSequences,
		Stream:      req.Stream,
	}

	// Add structured output schema if provided
	if req.Schema != "" {
		reqBody.Schema = req.Schema
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", b.endpoint+"/generate", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := b.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("SGLang returned status %d: %s", resp.StatusCode, string(body))
	}

	var sglResp SGLangGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&sglResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	duration := time.Since(startTime)

	return &backends.GenerateResponse{
		Text:             sglResp.Text,
		Tokens:           sglResp.NumTokens,
		Duration:         duration,
		TimeToFirstToken: time.Duration(sglResp.TimeToFirstToken * float64(time.Second)),
		TokensPerSecond:  sglResp.TokensPerSecond,
		FinishReason:     sglResp.FinishReason,
		ModelName:        sglResp.ModelName,
		BackendName:      b.Name(),
	}, nil
}

// Health checks if SGLang server is responding.
func (b *SGLangBackend) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", b.endpoint+"/health", nil)
	if err != nil {
		return err
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("SGLang health check returned status %d", resp.StatusCode)
	}

	return nil
}

// Shutdown closes HTTP client connections.
func (b *SGLangBackend) Shutdown(ctx context.Context) error {
	b.client.CloseIdleConnections()
	return nil
}

// Name returns the backend identifier.
func (b *SGLangBackend) Name() string {
	return string(backends.BackendSGLang)
}

// Capabilities returns SGLang features.
func (b *SGLangBackend) Capabilities() backends.BackendCapabilities {
	return backends.BackendCapabilities{
		SupportsStreaming:           true,
		SupportsStructuredOutput:    true, // SGLang's key strength
		SupportsBatching:            true,
		SupportsSpeculativeDecoding: false,
		SupportsTensorParallelism:   true,
		RequiresGPU:                 true, // Primarily CUDA
		SupportedDevices:            []string{"cuda"},
		MaxContextSize:              128000,
	}
}

// SGLangGenerateRequest matches SGLang's API format.
type SGLangGenerateRequest struct {
	Text        string   `json:"text"`
	MaxTokens   int      `json:"max_new_tokens,omitempty"`
	Temperature float32  `json:"temperature,omitempty"`
	TopP        float32  `json:"top_p,omitempty"`
	TopK        int      `json:"top_k,omitempty"`
	Stop        []string `json:"stop,omitempty"`
	Stream      bool     `json:"stream,omitempty"`
	Schema      string   `json:"regex,omitempty"` // SGLang uses regex for structured output
}

// SGLangGenerateResponse matches SGLang's response format.
type SGLangGenerateResponse struct {
	Text             string  `json:"text"`
	NumTokens        int     `json:"meta_info.completion_tokens"`
	TimeToFirstToken float64 `json:"meta_info.time_to_first_token_seconds"`
	TokensPerSecond  float64 `json:"meta_info.tokens_per_second"`
	FinishReason     string  `json:"meta_info.finish_reason"`
	ModelName        string  `json:"meta_info.model_name"`
}
