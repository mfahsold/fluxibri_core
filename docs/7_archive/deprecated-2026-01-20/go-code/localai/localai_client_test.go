// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestNewLocalAIClient validates constructor parameter validation.
func TestNewLocalAIClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		baseURL string
		model   string
		timeout time.Duration
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid config",
			baseURL: "http://localhost:8080",
			model:   "gpt-3.5-turbo",
			timeout: 10 * time.Second,
			wantErr: false,
		},
		{
			name:    "valid config with zero timeout (defaults to 30s)",
			baseURL: "http://localhost:8080",
			model:   "qwen3-0.6b",
			timeout: 0,
			wantErr: false,
		},
		{
			name:    "empty baseURL",
			baseURL: "",
			model:   "gpt-3.5-turbo",
			timeout: 10 * time.Second,
			wantErr: true,
			errMsg:  "baseURL cannot be empty",
		},
		{
			name:    "empty model",
			baseURL: "http://localhost:8080",
			model:   "",
			timeout: 10 * time.Second,
			wantErr: true,
			errMsg:  "model cannot be empty",
		},
		{
			name:    "negative timeout",
			baseURL: "http://localhost:8080",
			model:   "gpt-3.5-turbo",
			timeout: -5 * time.Second,
			wantErr: true,
			errMsg:  "timeout cannot be negative",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := NewLocalAIClient(tt.baseURL, tt.model, tt.timeout)

			if tt.wantErr {
				if err == nil {
					t.Errorf("NewLocalAIClient() expected error, got nil")
				} else if !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("NewLocalAIClient() error = %v, want error containing %q", err, tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("NewLocalAIClient() unexpected error: %v", err)
				}
				if client == nil {
					t.Errorf("NewLocalAIClient() returned nil client")
				}
			}
		})
	}
}

// TestLocalAIClient_Generate tests synchronous text generation.
func TestLocalAIClient_Generate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		prompt         string
		mockStatusCode int
		mockResponse   ChatCompletionResponse
		wantErr        bool
		wantText       string
	}{
		{
			name:           "successful generation",
			prompt:         "What is 2+2?",
			mockStatusCode: http.StatusOK,
			mockResponse: ChatCompletionResponse{
				ID:      "chatcmpl-123",
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   "gpt-3.5-turbo",
				Choices: []ChatCompletionChoice{
					{
						Index: 0,
						Message: ChatMessage{
							Role:    "assistant",
							Content: "2+2 equals 4.",
						},
						FinishReason: "stop",
					},
				},
				Usage: ChatCompletionUsage{
					PromptTokens:     10,
					CompletionTokens: 5,
					TotalTokens:      15,
				},
			},
			wantErr:  false,
			wantText: "2+2 equals 4.",
		},
		{
			name:           "empty prompt (valid but unusual)",
			prompt:         "",
			mockStatusCode: http.StatusOK,
			mockResponse: ChatCompletionResponse{
				ID:      "chatcmpl-456",
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   "gpt-3.5-turbo",
				Choices: []ChatCompletionChoice{
					{
						Index: 0,
						Message: ChatMessage{
							Role:    "assistant",
							Content: "I'm here to help!",
						},
						FinishReason: "stop",
					},
				},
				Usage: ChatCompletionUsage{
					PromptTokens:     2,
					CompletionTokens: 5,
					TotalTokens:      7,
				},
			},
			wantErr:  false,
			wantText: "I'm here to help!",
		},
		{
			name:           "server error 500",
			prompt:         "test",
			mockStatusCode: http.StatusInternalServerError,
			wantErr:        true,
		},
		{
			name:           "service unavailable 503 (should retry 3 times)",
			prompt:         "test",
			mockStatusCode: http.StatusServiceUnavailable,
			wantErr:        true,
		},
		{
			name:           "no choices in response",
			prompt:         "test",
			mockStatusCode: http.StatusOK,
			mockResponse: ChatCompletionResponse{
				ID:      "chatcmpl-789",
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   "gpt-3.5-turbo",
				Choices: []ChatCompletionChoice{}, // Empty choices
				Usage: ChatCompletionUsage{
					PromptTokens:     5,
					CompletionTokens: 0,
					TotalTokens:      5,
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create mock HTTP server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify request format
				if r.Method != http.MethodPost {
					t.Errorf("Expected POST request, got %s", r.Method)
				}
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("Expected /v1/chat/completions path, got %s", r.URL.Path)
				}

				// Return mock response
				w.WriteHeader(tt.mockStatusCode)
				if tt.mockStatusCode == http.StatusOK {
					json.NewEncoder(w).Encode(tt.mockResponse)
				} else {
					w.Write([]byte(`{"error": "server error"}`))
				}
			}))
			defer server.Close()

			// Create client
			client, err := NewLocalAIClient(server.URL, "gpt-3.5-turbo", 5*time.Second)
			if err != nil {
				t.Fatalf("NewLocalAIClient() error: %v", err)
			}

			// Execute Generate
			ctx := context.Background()
			req := GenerateRequest{
				Prompt:      tt.prompt,
				MaxTokens:   100,
				Temperature: 0.7,
			}

			resp, err := client.Generate(ctx, req)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Generate() expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Generate() unexpected error: %v", err)
				}
				if resp.Text != tt.wantText {
					t.Errorf("Generate() text = %q, want %q", resp.Text, tt.wantText)
				}
				if resp.TokensGenerated != tt.mockResponse.Usage.CompletionTokens {
					t.Errorf("Generate() tokens_generated = %d, want %d", resp.TokensGenerated, tt.mockResponse.Usage.CompletionTokens)
				}
			}
		})
	}
}

// TestLocalAIClient_Generate_ContextCancellation tests timeout handling.
func TestLocalAIClient_Generate_ContextCancellation(t *testing.T) {
	t.Parallel()

	// Create mock server that delays response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second) // Delay longer than context timeout
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(ChatCompletionResponse{
			ID:      "chatcmpl-timeout",
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   "gpt-3.5-turbo",
			Choices: []ChatCompletionChoice{
				{
					Index: 0,
					Message: ChatMessage{
						Role:    "assistant",
						Content: "Too late!",
					},
					FinishReason: "stop",
				},
			},
		})
	}))
	defer server.Close()

	client, err := NewLocalAIClient(server.URL, "gpt-3.5-turbo", 5*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() error: %v", err)
	}

	// Create context with short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	req := GenerateRequest{
		Prompt:    "test",
		MaxTokens: 100,
	}

	_, err = client.Generate(ctx, req)
	if err == nil {
		t.Errorf("Generate() expected timeout error, got nil")
	}
	if !strings.Contains(err.Error(), "context") && !strings.Contains(err.Error(), "timeout") {
		t.Errorf("Generate() error should mention context/timeout, got: %v", err)
	}
}

// TestLocalAIClient_GenerateStream tests SSE streaming.
func TestLocalAIClient_GenerateStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		mockChunks     []string // SSE data chunks
		mockStatusCode int
		wantErr        bool
		wantTokens     []string // Expected tokens from callback
	}{
		{
			name: "successful streaming",
			mockChunks: []string{
				`data: {"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello"},"finish_reason":null}]}`,
				`data: {"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":null}]}`,
				`data: {"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":"!"},"finish_reason":"stop"}]}`,
				`data: [DONE]`,
			},
			mockStatusCode: http.StatusOK,
			wantErr:        false,
			wantTokens:     []string{"Hello", " world", "!"},
		},
		{
			name:           "stream error 503",
			mockChunks:     nil,
			mockStatusCode: http.StatusServiceUnavailable,
			wantErr:        true,
			wantTokens:     nil,
		},
		{
			name: "empty delta (skip)",
			mockChunks: []string{
				`data: {"id":"chatcmpl-empty","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{},"finish_reason":null}]}`,
				`data: {"id":"chatcmpl-empty","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":"OK"},"finish_reason":"stop"}]}`,
				`data: [DONE]`,
			},
			mockStatusCode: http.StatusOK,
			wantErr:        false,
			wantTokens:     []string{"OK"}, // Empty delta should be skipped
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create mock SSE server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("Expected POST request, got %s", r.Method)
				}
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("Expected /v1/chat/completions path, got %s", r.URL.Path)
				}

				w.WriteHeader(tt.mockStatusCode)
				if tt.mockStatusCode == http.StatusOK {
					w.Header().Set("Content-Type", "text/event-stream")
					flusher, ok := w.(http.Flusher)
					if !ok {
						t.Fatalf("Expected http.Flusher")
					}

					for _, chunk := range tt.mockChunks {
						fmt.Fprintf(w, "%s\n", chunk)
						flusher.Flush()
					}
				} else {
					w.Write([]byte(`{"error": "service unavailable"}`))
				}
			}))
			defer server.Close()

			client, err := NewLocalAIClient(server.URL, "gpt-3.5-turbo", 5*time.Second)
			if err != nil {
				t.Fatalf("NewLocalAIClient() error: %v", err)
			}

			// Collect tokens via callback
			var receivedTokens []string
			callback := func(token string) bool {
				receivedTokens = append(receivedTokens, token)
				return true // Continue streaming
			}

			ctx := context.Background()
			req := GenerateRequest{
				Prompt:    "test",
				MaxTokens: 100,
			}

			err = client.GenerateStream(ctx, req, callback)

			if tt.wantErr {
				if err == nil {
					t.Errorf("GenerateStream() expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("GenerateStream() unexpected error: %v", err)
				}
				if len(receivedTokens) != len(tt.wantTokens) {
					t.Errorf("GenerateStream() received %d tokens, want %d", len(receivedTokens), len(tt.wantTokens))
				}
				for i, token := range receivedTokens {
					if i < len(tt.wantTokens) && token != tt.wantTokens[i] {
						t.Errorf("GenerateStream() token[%d] = %q, want %q", i, token, tt.wantTokens[i])
					}
				}
			}
		})
	}
}

// TestLocalAIClient_GenerateStream_EarlyTermination tests callback returning false.
func TestLocalAIClient_GenerateStream_EarlyTermination(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		chunks := []string{
			`data: {"id":"chatcmpl-stop","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":"First"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-stop","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":"Second"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-stop","object":"chat.completion.chunk","created":1234567890,"model":"gpt-3.5-turbo","choices":[{"index":0,"delta":{"content":"Third"},"finish_reason":"stop"}]}`,
		}

		for _, chunk := range chunks {
			fmt.Fprintf(w, "%s\n", chunk)
			flusher.Flush()
		}
	}))
	defer server.Close()

	client, err := NewLocalAIClient(server.URL, "gpt-3.5-turbo", 5*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() error: %v", err)
	}

	var receivedTokens []string
	callback := func(token string) bool {
		receivedTokens = append(receivedTokens, token)
		// Stop after first token
		return len(receivedTokens) < 1
	}

	ctx := context.Background()
	req := GenerateRequest{
		Prompt: "test",
	}

	err = client.GenerateStream(ctx, req, callback)
	if err != nil {
		t.Errorf("GenerateStream() unexpected error: %v", err)
	}

	// Should have received only 1 token (First) before callback stopped
	if len(receivedTokens) != 1 {
		t.Errorf("GenerateStream() received %d tokens, want 1 (early termination)", len(receivedTokens))
	}
	if receivedTokens[0] != "First" {
		t.Errorf("GenerateStream() first token = %q, want %q", receivedTokens[0], "First")
	}
}

// TestLocalAIClient_Embed tests vector embedding computation.
func TestLocalAIClient_Embed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		text           string
		mockStatusCode int
		mockEmbedding  []float64
		wantErr        bool
	}{
		{
			name:           "successful embedding",
			text:           "Hello world",
			mockStatusCode: http.StatusOK,
			mockEmbedding:  []float64{0.1, 0.2, 0.3, 0.4, 0.5},
			wantErr:        false,
		},
		{
			name:           "empty text (valid)",
			text:           "",
			mockStatusCode: http.StatusOK,
			mockEmbedding:  []float64{0.0, 0.0},
			wantErr:        false,
		},
		{
			name:           "server error",
			text:           "test",
			mockStatusCode: http.StatusInternalServerError,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("Expected POST request, got %s", r.Method)
				}
				if r.URL.Path != "/v1/embeddings" {
					t.Errorf("Expected /v1/embeddings path, got %s", r.URL.Path)
				}

				w.WriteHeader(tt.mockStatusCode)
				if tt.mockStatusCode == http.StatusOK {
					resp := struct {
						Object string `json:"object"`
						Data   []struct {
							Object    string    `json:"object"`
							Embedding []float64 `json:"embedding"`
							Index     int       `json:"index"`
						} `json:"data"`
						Model string `json:"model"`
						Usage struct {
							PromptTokens int `json:"prompt_tokens"`
							TotalTokens  int `json:"total_tokens"`
						} `json:"usage"`
					}{
						Object: "list",
						Data: []struct {
							Object    string    `json:"object"`
							Embedding []float64 `json:"embedding"`
							Index     int       `json:"index"`
						}{
							{
								Object:    "embedding",
								Embedding: tt.mockEmbedding,
								Index:     0,
							},
						},
						Model: "text-embedding-ada-002",
					}
					json.NewEncoder(w).Encode(resp)
				} else {
					w.Write([]byte(`{"error": "server error"}`))
				}
			}))
			defer server.Close()

			client, err := NewLocalAIClient(server.URL, "text-embedding-ada-002", 5*time.Second)
			if err != nil {
				t.Fatalf("NewLocalAIClient() error: %v", err)
			}

			ctx := context.Background()
			embedding, err := client.Embed(ctx, tt.text)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Embed() expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Embed() unexpected error: %v", err)
				}
				if len(embedding) != len(tt.mockEmbedding) {
					t.Errorf("Embed() embedding length = %d, want %d", len(embedding), len(tt.mockEmbedding))
				}
				for i, val := range embedding {
					if i < len(tt.mockEmbedding) && val != tt.mockEmbedding[i] {
						t.Errorf("Embed() embedding[%d] = %f, want %f", i, val, tt.mockEmbedding[i])
					}
				}
			}
		})
	}
}

// TestLocalAIClient_Health tests health check endpoint.
func TestLocalAIClient_Health(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		mockStatusCode int
		wantErr        bool
	}{
		{
			name:           "healthy service",
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "unhealthy service 503",
			mockStatusCode: http.StatusServiceUnavailable,
			wantErr:        true,
		},
		{
			name:           "not found 404",
			mockStatusCode: http.StatusNotFound,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("Expected GET request, got %s", r.Method)
				}
				if r.URL.Path != "/v1/models" {
					t.Errorf("Expected /v1/models path, got %s", r.URL.Path)
				}

				w.WriteHeader(tt.mockStatusCode)
				if tt.mockStatusCode == http.StatusOK {
					w.Write([]byte(`{"object":"list","data":[]}`))
				}
			}))
			defer server.Close()

			client, err := NewLocalAIClient(server.URL, "gpt-3.5-turbo", 5*time.Second)
			if err != nil {
				t.Fatalf("NewLocalAIClient() error: %v", err)
			}

			ctx := context.Background()
			err = client.Health(ctx)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Health() expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Health() unexpected error: %v", err)
				}
			}
		})
	}
}

// TestLocalAIClient_Capabilities tests capability reporting.
func TestLocalAIClient_Capabilities(t *testing.T) {
	t.Parallel()

	client, err := NewLocalAIClient("http://localhost:8080", "gpt-3.5-turbo", 10*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() error: %v", err)
	}

	caps := client.Capabilities()

	// Verify expected capabilities
	if !caps.SupportsGPU {
		t.Errorf("Capabilities() SupportsGPU = false, want true")
	}
	if !caps.SupportsStreaming {
		t.Errorf("Capabilities() SupportsStreaming = false, want true")
	}
	if !caps.SupportsFunctions {
		t.Errorf("Capabilities() SupportsFunctions = false, want true")
	}
	if !caps.SupportsEmbeddings {
		t.Errorf("Capabilities() SupportsEmbeddings = false, want true")
	}
	if caps.BackendType != "localai" {
		t.Errorf("Capabilities() BackendType = %q, want %q", caps.BackendType, "localai")
	}
	if caps.APIVersion != "openai-v1" {
		t.Errorf("Capabilities() APIVersion = %q, want %q", caps.APIVersion, "openai-v1")
	}
	if len(caps.RecommendedTiers) < 1 {
		t.Errorf("Capabilities() RecommendedTiers is empty, want at least one tier")
	}
}
