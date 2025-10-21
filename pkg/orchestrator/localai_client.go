// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides LocalAI client implementation.
//
// This file implements the InferenceBackend interface for LocalAI's OpenAI-compatible API.
// LocalAI supports multiple backends (llama.cpp, vLLM, transformers) via unified REST API.

package orchestrator

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

// LocalAIClient implements InferenceBackend for LocalAI's OpenAI-compatible API.
// Uses /v1/chat/completions endpoint with SSE streaming support.
type LocalAIClient struct {
	baseURL         string        // Base URL (e.g., "http://localai:8080")
	modelName       string        // Model name (e.g., "gpt-3.5-turbo", "qwen3-0.6b")
	timeout         time.Duration // Request timeout for non-streaming requests
	httpClient      *http.Client  // HTTP client with timeout for regular requests
	streamingClient *http.Client  // HTTP client without timeout for long-running streams
	logger          *zap.SugaredLogger
}

// NewLocalAIClient creates a LocalAI client with the OpenAI-compatible API.
//
// Parameters:
//   - baseURL: LocalAI service URL (e.g., "http://localhost:8080")
//   - model: Model name to use for generation
//   - timeout: Request timeout (0 = no timeout)
//
// Returns:
//   - *LocalAIClient: Configured client
//   - error: Validation errors (empty baseURL, invalid timeout)
func NewLocalAIClient(baseURL, model string, timeout time.Duration) (*LocalAIClient, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("NewLocalAIClient: baseURL cannot be empty")
	}
	if model == "" {
		return nil, fmt.Errorf("NewLocalAIClient: model cannot be empty")
	}
	if timeout < 0 {
		return nil, fmt.Errorf("NewLocalAIClient: timeout cannot be negative: %v", timeout)
	}

	// Default timeout if not specified
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	// Create HTTP client with connection pooling for regular requests
	httpClient := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        10,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	// Create separate HTTP client for streaming (no timeout, rely on context)
	streamingClient := &http.Client{
		Timeout: 0, // No timeout for long-running streams
		Transport: &http.Transport{
			MaxIdleConns:        10,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	logger := zap.L().Named("localai-client").Sugar()
	logger.Infow("LocalAI client initialized",
		"base_url", baseURL,
		"model", model,
		"timeout", timeout,
	)

	return &LocalAIClient{
		baseURL:         strings.TrimSuffix(baseURL, "/"),
		modelName:       model,
		timeout:         timeout,
		httpClient:      httpClient,
		streamingClient: streamingClient,
		logger:          logger,
	}, nil
}

// OpenAI-compatible request/response structures for /v1/chat/completions

// ChatCompletionRequest represents OpenAI's chat completions API format
type ChatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float32       `json:"temperature,omitempty"`
	TopP        float32       `json:"top_p,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Stream      bool          `json:"stream"`
	Stop        []string      `json:"stop,omitempty"`
}

// ChatMessage represents a single message in the conversation
type ChatMessage struct {
	Role    string `json:"role"`    // "system", "user", "assistant"
	Content string `json:"content"` // Message text
}

// ChatCompletionResponse is the complete response from OpenAI API
type ChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"` // "chat.completion"
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
	Usage   ChatCompletionUsage    `json:"usage"`
}

// ChatCompletionChoice represents one completion option
type ChatCompletionChoice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"` // "stop", "length", "function_call", "content_filter"
}

// ChatCompletionUsage tracks token consumption
type ChatCompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatCompletionStreamResponse is a single SSE chunk during streaming
type ChatCompletionStreamResponse struct {
	ID      string                       `json:"id"`
	Object  string                       `json:"object"` // "chat.completion.chunk"
	Created int64                        `json:"created"`
	Model   string                       `json:"model"`
	Choices []ChatCompletionStreamChoice `json:"choices"`
}

// ChatCompletionStreamChoice represents a streaming delta
type ChatCompletionStreamChoice struct {
	Index        int              `json:"index"`
	Delta        ChatMessageDelta `json:"delta"`
	FinishReason *string          `json:"finish_reason"` // null during stream, set at end
}

// ChatMessageDelta contains incremental content
type ChatMessageDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// Generate produces text synchronously using OpenAI's /v1/chat/completions endpoint.
func (c *LocalAIClient) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	startTime := time.Now()

	// Build OpenAI-compatible request
	messages := []ChatMessage{}
	if req.SystemPrompt != "" {
		messages = append(messages, ChatMessage{
			Role:    "system",
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, ChatMessage{
		Role:    "user",
		Content: req.Prompt,
	})

	chatReq := ChatCompletionRequest{
		Model:       c.modelName,
		Messages:    messages,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		MaxTokens:   req.MaxTokens,
		Stream:      false,
		Stop:        req.Stop,
	}

	// Marshal request
	reqBody, err := json.Marshal(chatReq)
	if err != nil {
		return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: failed to marshal request: %w", err)
	}

	c.logger.Debugw("Sending chat completion request",
		"model", c.modelName,
		"prompt_length", len(req.Prompt),
		"max_tokens", req.MaxTokens,
	)

	// Retry logic: 3 attempts with exponential backoff
	var lastErr error
	backoff := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second}

	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			c.logger.Warnw("Retrying request",
				"attempt", attempt+1,
				"backoff", backoff[attempt-1],
				"error", lastErr,
			)
			select {
			case <-ctx.Done():
				return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: context cancelled during backoff: %w", ctx.Err())
			case <-time.After(backoff[attempt-1]):
				// Continue to retry
			}
		}

		// Create HTTP request
		url := fmt.Sprintf("%s/v1/chat/completions", c.baseURL)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
		if err != nil {
			return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: failed to create request: %w", err)
		}

		httpReq.Header.Set("Content-Type", "application/json")

		// Execute request
		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("LocalAIClient.Generate: request failed: %w", err)
			continue // Retry on network errors
		}
		defer resp.Body.Close()

		// Check HTTP status
		if resp.StatusCode != http.StatusOK {
			bodyBytes, _ := io.ReadAll(resp.Body)
			if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests {
				lastErr = fmt.Errorf("LocalAIClient.Generate: service unavailable (status %d): %s", resp.StatusCode, string(bodyBytes))
				continue // Retry on 503/429
			}
			return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: API error (status %d): %s", resp.StatusCode, string(bodyBytes))
		}

		// Parse response
		var chatResp ChatCompletionResponse
		if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
			return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: failed to decode response: %w", err)
		}

		// Extract generated text
		if len(chatResp.Choices) == 0 {
			return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: no choices in response")
		}

		duration := time.Since(startTime)
		generatedText := chatResp.Choices[0].Message.Content

		c.logger.Infow("Generation completed",
			"duration", duration,
			"prompt_tokens", chatResp.Usage.PromptTokens,
			"completion_tokens", chatResp.Usage.CompletionTokens,
			"finish_reason", chatResp.Choices[0].FinishReason,
		)

		return GenerateResponse{
			Text:            generatedText,
			TokensGenerated: chatResp.Usage.CompletionTokens,
			TokensPrompt:    chatResp.Usage.PromptTokens,
			Duration:        duration,
			Model:           chatResp.Model,
			FinishReason:    chatResp.Choices[0].FinishReason,
		}, nil
	}

	// All retries failed
	return GenerateResponse{}, fmt.Errorf("LocalAIClient.Generate: all retries exhausted: %w", lastErr)
}

// GenerateStream produces text with token-by-token streaming via Server-Sent Events (SSE).
func (c *LocalAIClient) GenerateStream(ctx context.Context, req GenerateRequest, callback func(token string) bool) error {
	// Build OpenAI-compatible request with stream=true
	messages := []ChatMessage{}
	if req.SystemPrompt != "" {
		messages = append(messages, ChatMessage{
			Role:    "system",
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, ChatMessage{
		Role:    "user",
		Content: req.Prompt,
	})

	chatReq := ChatCompletionRequest{
		Model:       c.modelName,
		Messages:    messages,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		MaxTokens:   req.MaxTokens,
		Stream:      true, // Enable SSE streaming
		Stop:        req.Stop,
	}

	reqBody, err := json.Marshal(chatReq)
	if err != nil {
		return fmt.Errorf("LocalAIClient.GenerateStream: failed to marshal request: %w", err)
	}

	c.logger.Debugw("Starting streaming request",
		"model", c.modelName,
		"prompt_length", len(req.Prompt),
	)

	// Create HTTP request
	url := fmt.Sprintf("%s/v1/chat/completions", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return fmt.Errorf("LocalAIClient.GenerateStream: failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	// Execute request with streaming client (no timeout, rely on context)
	resp, err := c.streamingClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("LocalAIClient.GenerateStream: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("LocalAIClient.GenerateStream: API error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	// Parse SSE stream
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		// SSE format: "data: {...}"
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		dataStr := strings.TrimPrefix(line, "data: ")
		if dataStr == "[DONE]" {
			c.logger.Debug("Stream completed")
			break
		}

		// Parse JSON chunk
		var chunk ChatCompletionStreamResponse
		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			c.logger.Warnw("Failed to parse SSE chunk", "error", err, "data", dataStr)
			continue
		}

		// Extract delta content
		if len(chunk.Choices) > 0 {
			delta := chunk.Choices[0].Delta.Content
			if delta != "" {
				// Invoke callback; if it returns false, stop streaming
				if !callback(delta) {
					c.logger.Debug("Callback requested early termination")
					return nil
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("LocalAIClient.GenerateStream: stream read error: %w", err)
	}

	return nil
}

// Embed computes vector embeddings using /v1/embeddings endpoint.
func (c *LocalAIClient) Embed(ctx context.Context, text string) ([]float64, error) {
	type EmbedRequest struct {
		Model string `json:"model"`
		Input string `json:"input"`
	}

	type EmbedResponse struct {
		Object string `json:"object"` // "list"
		Data   []struct {
			Object    string    `json:"object"` // "embedding"
			Embedding []float64 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
		Model string `json:"model"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
	}

	embedReq := EmbedRequest{
		Model: c.modelName,
		Input: text,
	}

	reqBody, err := json.Marshal(embedReq)
	if err != nil {
		return nil, fmt.Errorf("LocalAIClient.Embed: failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/v1/embeddings", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("LocalAIClient.Embed: failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("LocalAIClient.Embed: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("LocalAIClient.Embed: API error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var embedResp EmbedResponse
	if err := json.NewDecoder(resp.Body).Decode(&embedResp); err != nil {
		return nil, fmt.Errorf("LocalAIClient.Embed: failed to decode response: %w", err)
	}

	if len(embedResp.Data) == 0 {
		return nil, fmt.Errorf("LocalAIClient.Embed: no embeddings in response")
	}

	c.logger.Debugw("Embedding computed",
		"input_length", len(text),
		"embedding_dim", len(embedResp.Data[0].Embedding),
	)

	return embedResp.Data[0].Embedding, nil
}

// Health checks if LocalAI service is reachable via /v1/models endpoint.
func (c *LocalAIClient) Health(ctx context.Context) error {
	url := fmt.Sprintf("%s/v1/models", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("LocalAIClient.Health: failed to create request: %w", err)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("LocalAIClient.Health: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("LocalAIClient.Health: service unhealthy (status %d)", resp.StatusCode)
	}

	c.logger.Debug("Health check passed")
	return nil
}

// Capabilities reports LocalAI's features and resource requirements.
func (c *LocalAIClient) Capabilities() BackendCapabilities {
	return BackendCapabilities{
		SupportsGPU:        true, // LocalAI can use GPU backends (vLLM, llama.cpp CUDA)
		SupportsStreaming:  true,
		SupportsVision:     true, // Depends on model (LLaVA, Bakllava)
		SupportsFunctions:  true, // OpenAI function calling
		SupportsEmbeddings: true,
		MaxModelSize:       0,        // Unlimited (depends on available RAM/VRAM)
		EnergyProfile:      "medium", // Varies by backend (llama.cpp=low, vLLM=high)
		RecommendedTiers:   []string{"small", "big"},
		BackendType:        "localai",
		APIVersion:         "openai-v1",
	}
}
