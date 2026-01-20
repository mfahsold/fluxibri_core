// Package vllm provides HTTP adapter for vLLM inference servers.package vllm

// The adapter implements the BackendAdapter interface and supports:
//   - OpenAI-compatible /v1/chat/completions endpoint
//   - Streaming and non-streaming responses
//   - Health checks via /v1/models endpoint
//   - GPU-accelerated inference with vLLM
//
// Configuration via environment variables:
//   - VLLM_ENDPOINT: vLLM server URL (default: http://localhost:8000)
//   - VLLM_TIMEOUT: Request timeout in seconds (default: 300)
//   - VLLM_MAX_RETRIES: Max retry attempts (default: 3)
package vllm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
)

// Adapter implements BackendAdapter for vLLM servers.
type Adapter struct {
	endpoint   string
	httpClient *http.Client
	timeout    time.Duration
}

// NewAdapter creates a new vLLM backend adapter.
//
// Parameters:
//   - endpoint: vLLM server URL (e.g., http://localhost:8000)
//
// Returns configured adapter with HTTP client.
func NewAdapter(endpoint string) *Adapter {
	timeout := viper.GetDuration("VLLM_TIMEOUT")
	if timeout == 0 {
		timeout = config.VLLMDefaultTimeout() // 5 minutes default
	}

	return &Adapter{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		timeout: timeout,
	}
}

// ChatCompletionRequest matches OpenAI API format.
type ChatCompletionRequest struct {
	Model       string                  `json:"model"`
	Messages    []ChatCompletionMessage `json:"messages"`
	Stream      bool                    `json:"stream,omitempty"`
	Temperature float32                 `json:"temperature,omitempty"`
	MaxTokens   int                     `json:"max_tokens,omitempty"`
	TopP        float32                 `json:"top_p,omitempty"`
}

// ChatCompletionMessage represents a single message in the conversation.
type ChatCompletionMessage struct {
	Role    string `json:"role"` // system, user, assistant
	Content string `json:"content"`
}

// ChatCompletionResponse matches OpenAI API format.
type ChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
	Usage   ChatCompletionUsage    `json:"usage,omitempty"`
}

// ChatCompletionChoice represents a completion choice.
type ChatCompletionChoice struct {
	Index        int                   `json:"index"`
	Message      ChatCompletionMessage `json:"message,omitempty"`
	Delta        ChatCompletionMessage `json:"delta,omitempty"`
	FinishReason string                `json:"finish_reason,omitempty"`
}

// ChatCompletionUsage tracks token usage.
type ChatCompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatCompletion sends a non-streaming chat completion request.
//
// Parameters:
//   - ctx: Request context for cancellation
//   - req: Chat completion request
//
// Returns response or error.
func (a *Adapter) ChatCompletion(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	req.Stream = false // Force non-streaming

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.endpoint+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vllm error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var result ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

// ChatCompletionStream sends a streaming chat completion request.
//
// Parameters:
//   - ctx: Request context for cancellation
//   - req: Chat completion request
//   - callback: Function called for each token chunk
//
// Returns error if request fails.
func (a *Adapter) ChatCompletionStream(ctx context.Context, req *ChatCompletionRequest, callback func(chunk *ChatCompletionResponse) error) error {
	req.Stream = true // Force streaming

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.endpoint+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vllm error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	// Parse SSE stream
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		// Skip empty lines and comments
		if len(line) == 0 || line[0] == ':' {
			continue
		}

		// Check for "data: " prefix
		if len(line) < 6 || line[:6] != "data: " {
			continue
		}

		data := line[6:] // Remove "data: " prefix

		// Check for [DONE] marker
		if data == "[DONE]" {
			return nil
		}

		// Parse JSON chunk
		var chunk ChatCompletionResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return fmt.Errorf("decode chunk: %w (data: %s)", err, data)
		}

		// Call callback
		if err := callback(&chunk); err != nil {
			return fmt.Errorf("callback error: %w", err)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stream: %w", err)
	}

	return nil
}

// ModelsResponse matches OpenAI /v1/models format.
type ModelsResponse struct {
	Object string       `json:"object"`
	Data   []ModelEntry `json:"data"`
}

// ModelEntry represents a single model.
type ModelEntry struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// ListModels retrieves available models from vLLM server.
//
// Used for health checks and model discovery.
func (a *Adapter) ListModels(ctx context.Context) (*ModelsResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, "GET", a.endpoint+"/v1/models", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vllm error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var result ModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

// HealthCheck verifies vLLM server is reachable and has models loaded.
//
// Returns nil if healthy, error otherwise.
func (a *Adapter) HealthCheck(ctx context.Context) error {
	models, err := a.ListModels(ctx)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	if len(models.Data) == 0 {
		return fmt.Errorf("no models loaded in vLLM server")
	}

	return nil
}
