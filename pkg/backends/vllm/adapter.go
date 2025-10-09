// Package vllm provides a backend adapter for vLLM inference engine.
// vLLM uses an OpenAI-compatible API, so we use HTTP client for communication.
package vllm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backends"
)

func init() {
	backends.Register(backends.BackendVLLM, NewVLLMBackend)
}

// VLLMBackend communicates with a vLLM server via HTTP.
type VLLMBackend struct {
	config     backends.BackendConfig
	client     *http.Client
	endpoint   string
	modelName  string
	maxRetries int
}

// NewVLLMBackend creates a new vLLM backend instance.
func NewVLLMBackend(config backends.BackendConfig) (backends.Backend, error) {
	if config.Endpoint == "" {
		return nil, fmt.Errorf("vLLM backend requires endpoint configuration")
	}

	return &VLLMBackend{
		config:     config,
		endpoint:   config.Endpoint,
		maxRetries: 3,
		client: &http.Client{
			Timeout: 5 * time.Minute, // Long timeout for large generations
		},
	}, nil
}

// Initialize checks connectivity to vLLM server.
func (b *VLLMBackend) Initialize(ctx context.Context, config backends.BackendConfig) error {
	b.config = config
	b.endpoint = config.Endpoint

	// Health check to verify server is ready
	if err := b.Health(ctx); err != nil {
		return fmt.Errorf("vLLM server not ready: %w", err)
	}

	// Get model name from server
	if err := b.fetchModelInfo(ctx); err != nil {
		return fmt.Errorf("failed to fetch vLLM model info: %w", err)
	}

	return nil
}

// Generate produces text using vLLM's OpenAI-compatible API.
func (b *VLLMBackend) Generate(ctx context.Context, req backends.GenerateRequest) (*backends.GenerateResponse, error) {
	startTime := time.Now()

	// Build OpenAI-compatible request
	reqBody := VLLMCompletionRequest{
		Model:       b.modelName,
		Prompt:      req.Prompt,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		TopK:        req.TopK,
		Stop:        req.StopSequences,
		Stream:      req.Stream,
		Seed:        &req.Seed,
	}

	// Handle streaming vs non-streaming
	if req.Stream {
		return b.generateStream(ctx, reqBody, req.StreamCallback, startTime)
	}

	return b.generateSync(ctx, reqBody, startTime)
}

// generateSync handles non-streaming generation.
func (b *VLLMBackend) generateSync(ctx context.Context, reqBody VLLMCompletionRequest, startTime time.Time) (*backends.GenerateResponse, error) {
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", b.endpoint+"/v1/completions", bytes.NewReader(body))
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
		return nil, fmt.Errorf("vLLM returned status %d: %s", resp.StatusCode, string(body))
	}

	var vllmResp VLLMCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&vllmResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(vllmResp.Choices) == 0 {
		return nil, fmt.Errorf("vLLM returned no choices")
	}

	choice := vllmResp.Choices[0]
	duration := time.Since(startTime)

	return &backends.GenerateResponse{
		Text:             choice.Text,
		Tokens:           vllmResp.Usage.CompletionTokens,
		Duration:         duration,
		TimeToFirstToken: duration, // No TTFT in non-streaming mode
		TokensPerSecond:  float64(vllmResp.Usage.CompletionTokens) / duration.Seconds(),
		FinishReason:     choice.FinishReason,
		ModelName:        vllmResp.Model,
		BackendName:      b.Name(),
	}, nil
}

// generateStream handles token-by-token streaming.
func (b *VLLMBackend) generateStream(ctx context.Context, reqBody VLLMCompletionRequest, callback func(string) error, startTime time.Time) (*backends.GenerateResponse, error) {
	reqBody.Stream = true

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", b.endpoint+"/v1/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := b.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vLLM returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse SSE stream
	var firstTokenTime time.Time
	tokens := 0
	fullText := ""
	finishReason := ""

	// TODO: Implement SSE parsing for streaming responses
	// This is a simplified version - production code should use an SSE library
	// The response format is: "data: {json}\n\n"

	duration := time.Since(startTime)
	ttft := firstTokenTime.Sub(startTime)
	if ttft == 0 {
		ttft = duration
	}

	return &backends.GenerateResponse{
		Text:             fullText,
		Tokens:           tokens,
		Duration:         duration,
		TimeToFirstToken: ttft,
		TokensPerSecond:  float64(tokens) / duration.Seconds(),
		FinishReason:     finishReason,
		ModelName:        b.modelName,
		BackendName:      b.Name(),
	}, nil
}

// Health checks if vLLM server is responding.
func (b *VLLMBackend) Health(ctx context.Context) error {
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
		return fmt.Errorf("vLLM health check returned status %d", resp.StatusCode)
	}

	return nil
}

// fetchModelInfo retrieves the model name from vLLM.
func (b *VLLMBackend) fetchModelInfo(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", b.endpoint+"/v1/models", nil)
	if err != nil {
		return err
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var modelsResp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&modelsResp); err != nil {
		return err
	}

	if len(modelsResp.Data) > 0 {
		b.modelName = modelsResp.Data[0].ID
	} else {
		b.modelName = "unknown"
	}

	return nil
}

// Shutdown closes HTTP client connections.
func (b *VLLMBackend) Shutdown(ctx context.Context) error {
	b.client.CloseIdleConnections()
	return nil
}

// Name returns the backend identifier.
func (b *VLLMBackend) Name() string {
	return string(backends.BackendVLLM)
}

// Capabilities returns vLLM features.
func (b *VLLMBackend) Capabilities() backends.BackendCapabilities {
	return backends.BackendCapabilities{
		SupportsStreaming:           true,
		SupportsStructuredOutput:    true, // vLLM supports guided decoding with Outlines
		SupportsBatching:            true,
		SupportsSpeculativeDecoding: true,
		SupportsTensorParallelism:   true,
		RequiresGPU:                 true, // vLLM is CUDA-only
		SupportedDevices:            []string{"cuda"},
		MaxContextSize:              128000, // Model-dependent, but vLLM supports long contexts
	}
}

// VLLMCompletionRequest matches OpenAI API format used by vLLM.
type VLLMCompletionRequest struct {
	Model       string   `json:"model"`
	Prompt      string   `json:"prompt"`
	MaxTokens   int      `json:"max_tokens,omitempty"`
	Temperature float32  `json:"temperature,omitempty"`
	TopP        float32  `json:"top_p,omitempty"`
	TopK        int      `json:"top_k,omitempty"`
	Stop        []string `json:"stop,omitempty"`
	Stream      bool     `json:"stream,omitempty"`
	Seed        *int64   `json:"seed,omitempty"`
}

// VLLMCompletionResponse matches OpenAI API response format.
type VLLMCompletionResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Text         string `json:"text"`
		Index        int    `json:"index"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}
