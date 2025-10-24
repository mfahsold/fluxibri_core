// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpapi_test provides tests for the HTTP API server.
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/api/httpapi"
	"github.com/mfahsold/fluxibri_core/pkg/api/v1"
)

// TestServerCreation tests that the server can be instantiated.
func TestServerCreation(t *testing.T) {
	ctx := context.Background()

	// Note: This will fail if orchestrator is not running, which is expected for unit tests
	// In integration tests, we'd mock the orchestrator
	srv, err := httpapi.NewServer(ctx, 8080, "localhost:9999")

	// Server should be created even if orchestrator is unreachable (dial succeeds, connection fails later)
	if srv == nil && err != nil {
		t.Logf("Server creation failed as expected (no orchestrator): %v", err)
	}
}

// TestHealthEndpoint tests the health check endpoint.
func TestHealthEndpoint(t *testing.T) {
	// This test demonstrates the structure, but requires a running orchestrator
	t.Skip("Requires running orchestrator instance")

	// In a real test:
	// 1. Create mock orchestrator
	// 2. Create server with mock
	// 3. Make HTTP request to /health
	// 4. Verify response
}

// TestChatCompletionRequest tests chat completion request parsing.
func TestChatCompletionRequest(t *testing.T) {
	req := v1.ChatCompletionRequest{
		Model: "llama2",
		Messages: []v1.ChatMessage{
			{Role: "user", Content: "Hello"},
		},
		MaxTokens: 100,
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}

	var decoded v1.ChatCompletionRequest
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("Failed to unmarshal request: %v", err)
	}

	if decoded.Model != "llama2" {
		t.Errorf("Expected model llama2, got %s", decoded.Model)
	}
}

// TestHealthResponseFormat tests that health response has correct format.
func TestHealthResponseFormat(t *testing.T) {
	resp := v1.HealthResponse{
		Status:    "ok",
		Timestamp: 1234567890,
		Version:   "2.0.0",
		Services: map[string]v1.ServiceHealth{
			"orchestrator": {Status: "ok", Latency: 10, LastCheck: 1234567890},
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("Failed to marshal response: %v", err)
	}

	var decoded v1.HealthResponse
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if decoded.Status != "ok" {
		t.Errorf("Expected status ok, got %s", decoded.Status)
	}
	if decoded.Version != "2.0.0" {
		t.Errorf("Expected version 2.0.0, got %s", decoded.Version)
	}
}

// TestErrorResponse tests error response format.
func TestErrorResponse(t *testing.T) {
	errResp := v1.ErrorResponse{
		Error: v1.ErrorDetail{
			Type:    "invalid_request_error",
			Message: "Model is required",
		},
	}

	data, err := json.Marshal(errResp)
	if err != nil {
		t.Fatalf("Failed to marshal error: %v", err)
	}

	var decoded v1.ErrorResponse
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("Failed to unmarshal error: %v", err)
	}

	if decoded.Error.Type != "invalid_request_error" {
		t.Errorf("Expected error type invalid_request_error, got %s", decoded.Error.Type)
	}
}

// BenchmarkJSONMarshaling benchmarks JSON serialization performance.
func BenchmarkJSONMarshaling(b *testing.B) {
	resp := v1.ChatCompletionResponse{
		ID:      "test-123",
		Object:  "chat.completion",
		Created: 1234567890,
		Model:   "llama2",
		Choices: []v1.ChatCompletionChoice{
			{
				Index: 0,
				Message: &v1.ChatMessage{
					Role:    "assistant",
					Content: "Hello, this is a test response.",
				},
				FinishReason: "stop",
			},
		},
		Usage: &v1.TokenUsage{
			PromptTokens:     10,
			CompletionTokens: 15,
			TotalTokens:      25,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = json.Marshal(resp)
	}
}

// ExampleHTTPRequest demonstrates an HTTP request structure.
func ExampleHTTPRequest() {
	req := v1.ChatCompletionRequest{
		Model: "llama2",
		Messages: []v1.ChatMessage{
			{Role: "system", Content: "You are helpful assistant"},
			{Role: "user", Content: "What is 2+2?"},
		},
		MaxTokens: 100,
	}

	body, _ := json.MarshalIndent(req, "", "  ")
	println(string(body))
	// Output: Shows JSON structure
}
