// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package localaimiddleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

// Mock backend for testing
type mockBackend struct {
	generateFunc       func(ctx context.Context, req orchestrator.GenerateRequest) (orchestrator.GenerateResponse, error)
	generateStreamFunc func(ctx context.Context, req orchestrator.GenerateRequest, callback func(string) bool) error
	healthFunc         func(ctx context.Context) error
	capabilities       orchestrator.BackendCapabilities
}

func (m *mockBackend) Generate(ctx context.Context, req orchestrator.GenerateRequest) (orchestrator.GenerateResponse, error) {
	if m.generateFunc != nil {
		return m.generateFunc(ctx, req)
	}
	return orchestrator.GenerateResponse{
		Text:            "Mock response",
		TokensGenerated: 10,
		TokensPrompt:    5,
		Duration:        100 * time.Millisecond,
		Model:           "mock-model",
		FinishReason:    "stop",
	}, nil
}

func (m *mockBackend) GenerateStream(ctx context.Context, req orchestrator.GenerateRequest, callback func(string) bool) error {
	if m.generateStreamFunc != nil {
		return m.generateStreamFunc(ctx, req, callback)
	}
	tokens := []string{"Mock", " streaming", " response"}
	for _, token := range tokens {
		if !callback(token) {
			break
		}
	}
	return nil
}

func (m *mockBackend) Embed(ctx context.Context, text string) ([]float64, error) {
	return []float64{0.1, 0.2, 0.3}, nil
}

func (m *mockBackend) Health(ctx context.Context) error {
	if m.healthFunc != nil {
		return m.healthFunc(ctx)
	}
	return nil
}

func (m *mockBackend) Capabilities() orchestrator.BackendCapabilities {
	return m.capabilities
}

func TestNewMiddleware(t *testing.T) {
	backend := &mockBackend{}

	tests := []struct {
		name    string
		config  *Config
		wantErr bool
	}{
		{
			name: "valid configuration",
			config: &Config{
				Backend:        backend,
				MetricsEnabled: true,
			},
			wantErr: false,
		},
		{
			name:    "nil config",
			config:  nil,
			wantErr: true,
		},
		{
			name: "nil backend",
			config: &Config{
				Backend: nil,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewMiddleware(tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewMiddleware() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestChatCompletionNonStreaming(t *testing.T) {
	backend := &mockBackend{}
	middleware, err := NewMiddleware(&Config{
		Backend:        backend,
		MetricsEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewMiddleware() failed: %v", err)
	}

	// Create request
	reqBody := &OpenAIChatCompletionRequest{
		Model: "test-model",
		Messages: []OpenAIMessage{
			{Role: "user", Content: "Hello"},
		},
		MaxTokens:   100,
		Temperature: 0.7,
	}

	reqJSON, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(reqJSON))
	req.Header.Set("Content-Type", "application/json")

	// Record response
	w := httptest.NewRecorder()

	// Call middleware
	middleware.ServeHTTP(w, req)

	// Check response
	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d. Body: %s", w.Code, http.StatusOK, w.Body.String())
	}

	// Parse response
	var resp OpenAIChatCompletionResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	// Verify response structure
	if resp.Object != "chat.completion" {
		t.Errorf("Object = %s, want chat.completion", resp.Object)
	}
	if len(resp.Choices) != 1 {
		t.Errorf("Choices count = %d, want 1", len(resp.Choices))
	}
	if resp.Choices[0].Message.Role != "assistant" {
		t.Errorf("Role = %s, want assistant", resp.Choices[0].Message.Role)
	}
	if resp.Choices[0].Message.Content == "" {
		t.Error("Content is empty")
	}
}

func TestChatCompletionStreaming(t *testing.T) {
	backend := &mockBackend{}
	middleware, err := NewMiddleware(&Config{
		Backend:        backend,
		MetricsEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewMiddleware() failed: %v", err)
	}

	// Create streaming request
	reqBody := &OpenAIChatCompletionRequest{
		Model: "test-model",
		Messages: []OpenAIMessage{
			{Role: "user", Content: "Hello"},
		},
		Stream: true,
	}

	reqJSON, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(reqJSON))
	req.Header.Set("Content-Type", "application/json")

	// Record response
	w := httptest.NewRecorder()

	// Call middleware
	middleware.ServeHTTP(w, req)

	// Check response
	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d. Body: %s", w.Code, http.StatusOK, w.Body.String())
	}

	// Check streaming headers
	contentType := w.Header().Get("Content-Type")
	if contentType != "text/event-stream" {
		t.Errorf("Content-Type = %s, want text/event-stream", contentType)
	}

	// Check for SSE data
	body := w.Body.String()
	if !strings.Contains(body, "data: ") {
		t.Error("Response does not contain SSE data")
	}
	if !strings.Contains(body, "[DONE]") {
		t.Error("Response does not contain [DONE] marker")
	}
}

func TestHealthEndpoint(t *testing.T) {
	backend := &mockBackend{}
	middleware, err := NewMiddleware(&Config{
		Backend:        backend,
		MetricsEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewMiddleware() failed: %v", err)
	}

	tests := []struct {
		name       string
		healthFunc func(ctx context.Context) error
		wantStatus int
	}{
		{
			name:       "healthy",
			healthFunc: func(ctx context.Context) error { return nil },
			wantStatus: http.StatusOK,
		},
		{
			name: "unhealthy",
			healthFunc: func(ctx context.Context) error {
				return orchestrator.NewRetryableError(
					fmt.Errorf("service down"),
					2*time.Second,
				)
			},
			wantStatus: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend.healthFunc = tt.healthFunc

			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			w := httptest.NewRecorder()

			middleware.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("Status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestMetricsEndpoint(t *testing.T) {
	backend := &mockBackend{}
	middleware, err := NewMiddleware(&Config{
		Backend:        backend,
		MetricsEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewMiddleware() failed: %v", err)
	}

	// Make a successful request to generate metrics
	reqBody := &OpenAIChatCompletionRequest{
		Model:    "test-model",
		Messages: []OpenAIMessage{{Role: "user", Content: "Test"}},
	}
	reqJSON, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(reqJSON))
	w := httptest.NewRecorder()
	middleware.ServeHTTP(w, req)

	// Now check metrics
	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w = httptest.NewRecorder()

	middleware.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	body := w.Body.String()

	// Check for expected metrics
	expectedMetrics := []string{
		"fluxibri_requests_total",
		"fluxibri_requests_success",
		"fluxibri_latency_seconds",
		"fluxibri_tokens_total",
		"fluxibri_compute_time_seconds",
		"fluxibri_energy_consumption_wh",
	}

	for _, metric := range expectedMetrics {
		if !strings.Contains(body, metric) {
			t.Errorf("Metrics missing %s", metric)
		}
	}
}

func TestConvertOpenAIToChatRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     *OpenAIChatCompletionRequest
		wantErr bool
	}{
		{
			name: "valid request",
			req: &OpenAIChatCompletionRequest{
				Model: "test",
				Messages: []OpenAIMessage{
					{Role: "system", Content: "You are helpful"},
					{Role: "user", Content: "Hello"},
				},
				MaxTokens:   100,
				Temperature: 0.7,
			},
			wantErr: false,
		},
		{
			name: "empty messages",
			req: &OpenAIChatCompletionRequest{
				Model:    "test",
				Messages: []OpenAIMessage{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ConvertOpenAIToChatRequest(tt.req)
			if (err != nil) != tt.wantErr {
				t.Errorf("ConvertOpenAIToChatRequest() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestErrorHandling(t *testing.T) {
	backend := &mockBackend{
		generateFunc: func(ctx context.Context, req orchestrator.GenerateRequest) (orchestrator.GenerateResponse, error) {
			return orchestrator.GenerateResponse{}, orchestrator.NewFatalError(
				fmt.Errorf("bad request"),
			)
		},
	}

	middleware, err := NewMiddleware(&Config{
		Backend:        backend,
		MetricsEnabled: true,
	})
	if err != nil {
		t.Fatalf("NewMiddleware() failed: %v", err)
	}

	reqBody := &OpenAIChatCompletionRequest{
		Model:    "test-model",
		Messages: []OpenAIMessage{{Role: "user", Content: "Test"}},
	}

	reqJSON, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(reqJSON))
	w := httptest.NewRecorder()

	middleware.ServeHTTP(w, req)

	// Should return 400 (Bad Request) for fatal errors
	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}
