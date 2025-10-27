package vllm
package vllm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewAdapter(t *testing.T) {
	adapter := NewAdapter("http://localhost:8000")

	if adapter == nil {
		t.Fatal("NewAdapter returned nil")
	}
	if adapter.endpoint != "http://localhost:8000" {
		t.Errorf("Expected endpoint http://localhost:8000, got %s", adapter.endpoint)
	}
	if adapter.httpClient == nil {
		t.Error("HTTP client is nil")
	}
}

func TestChatCompletion_Success(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("Expected path /v1/chat/completions, got %s", r.URL.Path)
		}
		if r.Method != "POST" {
			t.Errorf("Expected POST, got %s", r.Method)
		}

		// Return mock response
		resp := ChatCompletionResponse{
			ID:      "chatcmpl-test123",
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   "test-model",
			Choices: []ChatCompletionChoice{
				{
					Index: 0,
					Message: ChatCompletionMessage{
						Role:    "assistant",
						Content: "Hello! How can I help you?",
					},
					FinishReason: "stop",
				},
			},
			Usage: ChatCompletionUsage{
				PromptTokens:     10,
				CompletionTokens: 8,
				TotalTokens:      18,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	// Create adapter pointing to mock server
	adapter := NewAdapter(server.URL)

	// Test request
	req := &ChatCompletionRequest{
		Model: "test-model",
		Messages: []ChatCompletionMessage{
			{Role: "user", Content: "Hello"},
		},
	}

	ctx := context.Background()
	resp, err := adapter.ChatCompletion(ctx, req)

	if err != nil {
		t.Fatalf("ChatCompletion failed: %v", err)
	}
	if resp.ID != "chatcmpl-test123" {
		t.Errorf("Expected ID chatcmpl-test123, got %s", resp.ID)
	}
	if len(resp.Choices) == 0 {
		t.Fatal("No choices returned")
	}
	if resp.Choices[0].Message.Content != "Hello! How can I help you?" {
		t.Errorf("Unexpected content: %s", resp.Choices[0].Message.Content)
	}
}

func TestChatCompletionStream_Success(t *testing.T) {
	// Create mock server with SSE stream
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("Expected http.ResponseWriter to be http.Flusher")
		}

		// Send chunks
		chunks := []string{
			`data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1234567890,"model":"test-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1234567890,"model":"test-model","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":null}]}`,
			`data: {"id":"chatcmpl-test","object":"chat.completion.chunk","created":1234567890,"model":"test-model","choices":[{"index":0,"delta":{"content":"!"},"finish_reason":"stop"}]}`,
			`data: [DONE]`,
		}

		for _, chunk := range chunks {
			w.Write([]byte(chunk + "\n\n"))
			flusher.Flush()
		}
	}))
	defer server.Close()

	// Create adapter
	adapter := NewAdapter(server.URL)

	// Test streaming
	req := &ChatCompletionRequest{
		Model: "test-model",
		Messages: []ChatCompletionMessage{
			{Role: "user", Content: "Say hello"},
		},
	}

	ctx := context.Background()
	receivedChunks := 0
	fullContent := ""

	err := adapter.ChatCompletionStream(ctx, req, func(chunk *ChatCompletionResponse) error {
		receivedChunks++
		if len(chunk.Choices) > 0 {
			fullContent += chunk.Choices[0].Delta.Content
		}
		return nil
	})

	if err != nil {
		t.Fatalf("ChatCompletionStream failed: %v", err)
	}
	if receivedChunks != 3 {
		t.Errorf("Expected 3 chunks, got %d", receivedChunks)
	}
	if fullContent != "Hello world!" {
		t.Errorf("Expected 'Hello world!', got '%s'", fullContent)
	}
}

func TestListModels_Success(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("Expected path /v1/models, got %s", r.URL.Path)
		}

		resp := ModelsResponse{
			Object: "list",
			Data: []ModelEntry{
				{
					ID:      "meta-llama/Llama-3.1-8B-Instruct",
					Object:  "model",
					Created: time.Now().Unix(),
					OwnedBy: "vllm",
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	adapter := NewAdapter(server.URL)

	ctx := context.Background()
	models, err := adapter.ListModels(ctx)

	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	if len(models.Data) == 0 {
		t.Fatal("No models returned")
	}
	if models.Data[0].ID != "meta-llama/Llama-3.1-8B-Instruct" {
		t.Errorf("Unexpected model ID: %s", models.Data[0].ID)
	}
}

func TestHealthCheck_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ModelsResponse{
			Object: "list",
			Data: []ModelEntry{
				{ID: "test-model", Object: "model", Created: time.Now().Unix(), OwnedBy: "vllm"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	adapter := NewAdapter(server.URL)

	ctx := context.Background()
	err := adapter.HealthCheck(ctx)

	if err != nil {
		t.Errorf("HealthCheck failed: %v", err)
	}
}

func TestHealthCheck_NoModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ModelsResponse{
			Object: "list",
			Data:   []ModelEntry{}, // No models
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	adapter := NewAdapter(server.URL)

	ctx := context.Background()
	err := adapter.HealthCheck(ctx)

	if err == nil {
		t.Error("HealthCheck should fail when no models are loaded")
	}
}

func TestChatCompletion_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Internal server error"}`))
	}))
	defer server.Close()

	adapter := NewAdapter(server.URL)

	req := &ChatCompletionRequest{
		Model:    "test-model",
		Messages: []ChatCompletionMessage{{Role: "user", Content: "Test"}},
	}

	ctx := context.Background()
	_, err := adapter.ChatCompletion(ctx, req)

	if err == nil {
		t.Error("Expected error for 500 status")
	}
}
