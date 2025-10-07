// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package backend_adapter provides adapters for inference backends.
// This file implements the adapter for vLLM (OpenAI-compatible HTTP API).
package backend_adapter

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
)

// VLLMAdapter wraps the vLLM OpenAI-compatible HTTP API.
type VLLMAdapter struct {
	config     BackendConfig
	httpClient *http.Client
	baseURL    string
}

// NewVLLMAdapter creates an adapter for vLLM backends.
func NewVLLMAdapter(config BackendConfig) (BackendAdapter, error) {
	adapter := &VLLMAdapter{
		config:  config,
		baseURL: fmt.Sprintf("http://%s/v1", config.Endpoint),
		httpClient: &http.Client{
			Timeout: time.Duration(config.TimeoutSeconds) * time.Second,
		},
	}
	return adapter, nil
}

// Initialize validates the vLLM endpoint is reachable.
func (a *VLLMAdapter) Initialize(ctx context.Context, config BackendConfig) error {
	a.config = config
	a.baseURL = fmt.Sprintf("http://%s/v1", config.Endpoint)

	// Verify health
	if err := a.Health(ctx); err != nil {
		return fmt.Errorf("vLLM backend unhealthy: %w", err)
	}

	return nil
}

// GenerateStream performs streaming generation via OpenAI-compatible API.
func (a *VLLMAdapter) GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamToken, error) {
	// Convert to OpenAI ChatCompletion format
	requestBody := map[string]interface{}{
		"model":       a.config.Model,
		"messages":    a.buildMessages(req),
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
		"top_p":       req.TopP,
		"stream":      true,
	}

	if req.StopSequences != nil && len(req.StopSequences) > 0 {
		requestBody["stop"] = req.StopSequences
	}

	if req.Seed > 0 {
		requestBody["seed"] = req.Seed
	}

	// Marshal request
	body, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	// Execute request
	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("vLLM API error %d: %s", resp.StatusCode, string(body))
	}

	// Create output channel
	ch := make(chan StreamToken, 100)

	// Stream SSE events in background
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		isFirst := true

		for scanner.Scan() {
			line := scanner.Text()

			// Skip empty lines and comments
			if line == "" || !strings.HasPrefix(line, "data: ") {
				continue
			}

			// Extract data payload
			data := strings.TrimPrefix(line, "data: ")

			// Check for stream termination
			if data == "[DONE]" {
				ch <- StreamToken{
					IsLast:       true,
					FinishReason: FinishReasonStop,
				}
				return
			}

			// Parse JSON chunk
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
			}

			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				ch <- StreamToken{
					Error:        fmt.Errorf("failed to parse SSE chunk: %w", err),
					IsLast:       true,
					FinishReason: FinishReasonError,
				}
				return
			}

			// Extract token
			if len(chunk.Choices) > 0 {
				content := chunk.Choices[0].Delta.Content
				finishReason := chunk.Choices[0].FinishReason

				if content != "" {
					token := StreamToken{
						Token:   content,
						IsFirst: isFirst,
						IsLast:  false,
					}

					select {
					case ch <- token:
						isFirst = false
					case <-ctx.Done():
						ch <- StreamToken{
							Error:        ctx.Err(),
							IsLast:       true,
							FinishReason: FinishReasonCancelled,
						}
						return
					}
				}

				// Check finish reason
				if finishReason != "" {
					ch <- StreamToken{
						IsLast:       true,
						FinishReason: mapOpenAIFinishReason(finishReason),
					}
					return
				}
			}
		}

		if err := scanner.Err(); err != nil {
			ch <- StreamToken{
				Error:        err,
				IsLast:       true,
				FinishReason: FinishReasonError,
			}
		}
	}()

	return ch, nil
}

// Generate performs non-streaming generation.
func (a *VLLMAdapter) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	startTime := time.Now()

	// Convert to OpenAI ChatCompletion format
	requestBody := map[string]interface{}{
		"model":       a.config.Model,
		"messages":    a.buildMessages(req),
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
		"top_p":       req.TopP,
		"stream":      false,
	}

	if req.StopSequences != nil && len(req.StopSequences) > 0 {
		requestBody["stop"] = req.StopSequences
	}

	if req.Seed > 0 {
		requestBody["seed"] = req.Seed
	}

	// Marshal request
	body, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	// Execute request
	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vLLM API error %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var apiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	latency := time.Since(startTime).Milliseconds()

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("vLLM returned no completion choices")
	}

	text := apiResp.Choices[0].Message.Content
	finishReason := mapOpenAIFinishReason(apiResp.Choices[0].FinishReason)

	tokensPerSec := 0.0
	if latency > 0 {
		tokensPerSec = float64(apiResp.Usage.CompletionTokens) / (float64(latency) / 1000.0)
	}

	return &GenerateResponse{
		Text:            text,
		Tokens:          apiResp.Usage.TotalTokens,
		FinishReason:    finishReason,
		Latency:         float64(latency),
		TokensPerSec:    tokensPerSec,
		PromptTokens:    apiResp.Usage.PromptTokens,
		GeneratedTokens: apiResp.Usage.CompletionTokens,
		Backend:         a.config.Name,
		Model:           a.config.Model,
	}, nil
}

// Tokenize uses the backend's tokenizer (not available in vLLM OpenAI API).
func (a *VLLMAdapter) Tokenize(ctx context.Context, text string) ([]int, error) {
	// vLLM doesn't expose tokenization via OpenAI API
	// Return nil to indicate unsupported operation
	return nil, fmt.Errorf("tokenization not supported by vLLM OpenAI API")
}

// GetMetrics retrieves current backend metrics.
func (a *VLLMAdapter) GetMetrics(ctx context.Context) (*BackendMetrics, error) {
	// vLLM exposes metrics via Prometheus at /metrics
	// For now, return basic health status
	err := a.Health(ctx)
	return &BackendMetrics{
		Healthy:   err == nil,
		LastError: fmt.Sprintf("%v", err),
	}, nil
}

// Health checks backend availability.
func (a *VLLMAdapter) Health(ctx context.Context) error {
	// vLLM exposes /health endpoint
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://%s/health", a.config.Endpoint), nil)
	if err != nil {
		return fmt.Errorf("failed to create health check request: %w", err)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unhealthy status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// Close shuts down the HTTP client.
func (a *VLLMAdapter) Close() error {
	// HTTP client doesn't need explicit cleanup
	return nil
}

// Name returns the backend identifier.
func (a *VLLMAdapter) Name() string {
	return a.config.Name
}

// Type returns "vllm".
func (a *VLLMAdapter) Type() string {
	return "vllm"
}

// buildMessages converts GenerateRequest to OpenAI messages format.
func (a *VLLMAdapter) buildMessages(req GenerateRequest) []map[string]string {
	messages := []map[string]string{}

	if req.SystemPrompt != "" {
		messages = append(messages, map[string]string{
			"role":    "system",
			"content": req.SystemPrompt,
		})
	}

	messages = append(messages, map[string]string{
		"role":    "user",
		"content": req.Prompt,
	})

	return messages
}

// mapOpenAIFinishReason converts OpenAI finish reasons to adapter enum.
func mapOpenAIFinishReason(reason string) FinishReason {
	switch reason {
	case "stop":
		return FinishReasonStop
	case "length":
		return FinishReasonLength
	case "content_filter":
		return FinishReasonError
	default:
		return FinishReasonStop
	}
}
