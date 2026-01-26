// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides inference client implementations for external LLM services.
//
// This file implements the OllamaClient for interfacing with Ollama's REST API,
// enabling the orchestrator to use Ollama as an inference backend with proper
// error handling, context cancellation, and retry logic.

package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// OllamaClient provides a client interface to the Ollama inference service.
// It implements HTTP-based communication with Ollama's /api/generate endpoint
// with proper error handling, timeout management, and context cancellation support.
type OllamaClient struct {
	baseURL    string        // Base URL for Ollama service (e.g., http://ollama:11434)
	modelName  string        // Model to use for inference (e.g., [Model]:0.5b)
	timeout    time.Duration // Request timeout
	httpClient *http.Client  // Reusable HTTP client with connection pooling
}

// OllamaGenerateRequest represents the request payload for Ollama's /api/generate endpoint.
type OllamaGenerateRequest struct {
	Model   string                 `json:"model"`             // Model name
	Prompt  string                 `json:"prompt"`            // Input prompt
	Stream  bool                   `json:"stream"`            // Streaming mode (false for synchronous)
	Options map[string]interface{} `json:"options,omitempty"` // Optional generation parameters
}

// OllamaGenerateResponse represents the response from Ollama's /api/generate endpoint.
type OllamaGenerateResponse struct {
	Model              string    `json:"model"`                // Model used
	CreatedAt          time.Time `json:"created_at"`           // Response timestamp
	Response           string    `json:"response"`             // Generated text
	Done               bool      `json:"done"`                 // Completion status
	Context            []int     `json:"context,omitempty"`    // Context tokens (for context reuse)
	TotalDuration      int64     `json:"total_duration"`       // Total time in nanoseconds
	LoadDuration       int64     `json:"load_duration"`        // Model load time
	PromptEvalDuration int64     `json:"prompt_eval_duration"` // Prompt evaluation time
	EvalDuration       int64     `json:"eval_duration"`        // Generation time
	EvalCount          int       `json:"eval_count"`           // Number of tokens generated
}

// NewOllamaClient creates a new Ollama client with the specified configuration.
// It initializes connection pooling and timeout management for efficient HTTP communication.
//
// Parameters:
//   - baseURL: Ollama service URL (e.g., "http://ollama:11434")
//   - modelName: Model to use (e.g., "[Model]:0.5b")
//   - timeout: Request timeout (recommended: 10s for CPU inference)
//
// Returns:
//   - *OllamaClient: Configured client instance
//   - error: Configuration validation errors
func NewOllamaClient(baseURL, modelName string, timeout time.Duration) (*OllamaClient, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("ollama base URL is required")
	}
	if modelName == "" {
		return nil, fmt.Errorf("ollama model name is required")
	}
	if timeout <= 0 {
		timeout = config.OllamaDefaultTimeout() // Default timeout
	}

	return &OllamaClient{
		baseURL:   baseURL,
		modelName: modelName,
		timeout:   timeout,
		httpClient: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				MaxIdleConns:        10,
				MaxIdleConnsPerHost: 5,
				IdleConnTimeout:     config.HTTPIdleConnTimeout(),
			},
		},
	}, nil
}

// Generate implements InferenceBackend interface for Ollama's /api/generate endpoint.
// It sends a request to Ollama and returns the generated response with metadata.
//
// Parameters:
//   - ctx: Context for cancellation and timeout control
//   - req: Generation request with prompt and parameters
//
// Returns:
//   - GenerateResponse: Generated text with token counts and timing
//   - error: Network errors, timeout, or API errors (wrapped with context per EH-001)
func (c *OllamaClient) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if req.Prompt == "" {
		return GenerateResponse{}, fmt.Errorf("generate: prompt cannot be empty")
	}

	// Construct request payload with defaults
	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 100 // Default for CPU-optimized inference
	}
	temperature := req.Temperature
	if temperature == 0.0 {
		temperature = 0.7 // Balanced creativity
	}
	topK := req.TopK
	if topK == 0 {
		topK = 40 // Default sampling
	}
	topP := req.TopP
	if topP == 0.0 {
		topP = 0.9 // Default nucleus sampling
	}

	// Determine which model to use (req.Model takes precedence for explicit overrides)
	modelName := c.modelName
	if req.Model != "" {
		modelName = req.Model
	}

	reqPayload := OllamaGenerateRequest{
		Model:  modelName,
		Prompt: req.Prompt,
		Stream: false, // Synchronous mode for predictable latency
		Options: map[string]interface{}{
			"num_predict":    maxTokens,
			"temperature":    temperature,
			"top_k":          topK,
			"top_p":          topP,
			"repeat_penalty": req.RepetitionPenalty,
			"stop":           req.Stop,
		},
	}

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return GenerateResponse{}, fmt.Errorf("generate: marshal request: %w", err)
	}

	// Create HTTP request with context
	url := fmt.Sprintf("%s/api/generate", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return GenerateResponse{}, fmt.Errorf("generate: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// Execute request
	logging.Logger.Sugar().Debugf("OllamaClient: sending request to %s (model=%s, prompt_len=%d)", url, c.modelName, len(req.Prompt))
	startTime := time.Now()

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		// Classify network error (connection refused, timeout, etc.)
		return GenerateResponse{}, ClassifyNetworkError(err)
	}
	defer resp.Body.Close()

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		err := fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
		// Classify HTTP error (4xx, 5xx) for retry logic
		return GenerateResponse{}, ClassifyHTTPError(resp.StatusCode, err)
	}

	// Parse response
	var ollamaResp OllamaGenerateResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		return GenerateResponse{}, fmt.Errorf("generate: decode response: %w", err)
	}

	duration := time.Since(startTime)
	tokensPerSec := float64(ollamaResp.EvalCount) / duration.Seconds()
	logging.Logger.Sugar().Infof("OllamaClient: generation complete (duration=%s, tokens=%d, tok/s=%.2f)",
		duration, ollamaResp.EvalCount, tokensPerSec)

	if !ollamaResp.Done {
		return GenerateResponse{}, fmt.Errorf("generate: response not marked as done")
	}

	// Map Ollama response to GenerateResponse
	finishReason := "stop"
	if !ollamaResp.Done {
		finishReason = "length" // Assume max_tokens hit if not done
	}

	return GenerateResponse{
		Text:            ollamaResp.Response,
		TokensGenerated: ollamaResp.EvalCount,
		TokensPrompt:    len(req.Prompt) / 4, // Rough estimate (4 chars per token)
		Duration:        duration,
		Model:           ollamaResp.Model,
		FinishReason:    finishReason,
	}, nil
}

// GenerateStream implements token-by-token streaming for Ollama.
// Ollama supports streaming via /api/generate with stream=true, returning NDJSON.
//
// Parameters:
//   - ctx: Context for cancellation
//   - req: Generation request
//   - callback: Called for each token; return false to abort
//
// Returns:
//   - error: Stream errors or network issues
func (c *OllamaClient) GenerateStream(ctx context.Context, req GenerateRequest, callback func(token string) bool) error {
	if req.Prompt == "" {
		return fmt.Errorf("generate_stream: prompt cannot be empty")
	}

	// Construct request payload (same as Generate but with stream=true)
	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 100
	}
	temperature := req.Temperature
	if temperature == 0.0 {
		temperature = 0.7
	}

	reqPayload := OllamaGenerateRequest{
		Model:  c.modelName,
		Prompt: req.Prompt,
		Stream: true, // Enable streaming
		Options: map[string]interface{}{
			"num_predict": maxTokens,
			"temperature": temperature,
			"top_k":       req.TopK,
			"top_p":       req.TopP,
			"stop":        req.Stop,
		},
	}

	reqBody, err := json.Marshal(reqPayload)
	if err != nil {
		return fmt.Errorf("generate_stream: marshal request: %w", err)
	}

	// Create HTTP request with context
	url := fmt.Sprintf("%s/api/generate", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return fmt.Errorf("generate_stream: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// Execute request
	logging.Logger.Sugar().Debugf("OllamaClient: streaming request to %s (model=%s)", url, c.modelName)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		// Classify network error for retry/circuit breaker logic
		return ClassifyNetworkError(err)
	}
	defer resp.Body.Close()

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		err := fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
		// Classify HTTP error for retry/circuit breaker logic
		return ClassifyHTTPError(resp.StatusCode, err)
	}

	// Parse NDJSON stream (Ollama returns one JSON object per line)
	err = ParseNDJSONStream(ctx, resp.Body, func(token string) bool {
		// Ollama returns full response each time, extract just the new token
		// For now, just pass through (optimization can come later)
		return callback(token)
	})

	if err != nil {
		return fmt.Errorf("generate_stream: stream parsing failed: %w", err)
	}

	logging.Logger.Sugar().Debug("OllamaClient: streaming complete")
	return nil
}

// Embed is not supported by Ollama's API (no dedicated embedding endpoint).
// Use LocalAI or llama.cpp for embedding computation.
func (c *OllamaClient) Embed(ctx context.Context, text string) ([]float64, error) {
	return nil, fmt.Errorf("OllamaClient.Embed: embeddings not supported by Ollama API")
}

// Capabilities reports Ollama's backend features and hardware requirements.
func (c *OllamaClient) Capabilities() BackendCapabilities {
	return BackendCapabilities{
		SupportsGPU:        false, // Ollama uses CPU by default
		SupportsStreaming:  true,  // Supported but not yet implemented
		SupportsVision:     false, // LLaVA support requires separate model configuration
		SupportsFunctions:  false, // No function calling support
		SupportsEmbeddings: false, // No dedicated embedding endpoint
		MaxModelSize:       16,    // Assume 16GB RAM limit for CPU inference
		EnergyProfile:      "low", // CPU-optimized, <10W typical
		RecommendedTiers:   []string{"pico", "micro"},
		BackendType:        "ollama",
		APIVersion:         "ollama-v1",
	}
}

// Health checks if the Ollama service is reachable and healthy.
// It calls the /api/tags endpoint to verify service availability.
//
// Returns:
//   - error: nil if healthy, error with details if unhealthy
func (c *OllamaClient) Health(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/tags", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health: create request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Classify network error (connection refused = service down, retryable)
		return ClassifyNetworkError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("service unhealthy: status %d", resp.StatusCode)
		// Classify HTTP error (distinguish permanent vs temporary failures)
		return ClassifyHTTPError(resp.StatusCode, err)
	}

	return nil
}
