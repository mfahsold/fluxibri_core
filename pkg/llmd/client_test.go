// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompletions(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/completions" {
			t.Errorf("expected /v1/completions, got %s", r.URL.Path)
		}

		// Parse request body
		var req CompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		// Verify request fields
		if req.Model != "test-model" {
			t.Errorf("expected model=test-model, got %s", req.Model)
		}
		if req.Prompt != "test prompt" {
			t.Errorf("expected prompt='test prompt', got %s", req.Prompt)
		}
		if req.Stream {
			t.Error("expected stream=false for blocking request")
		}

		// Send response
		resp := CompletionResponse{
			ID:      "test-id",
			Object:  "text_completion",
			Created: time.Now().Unix(),
			Model:   "test-model",
			Choices: []CompletionChoice{
				{
					Text:         "test response",
					Index:        0,
					FinishReason: "stop",
				},
			},
			Usage: &CompletionUsage{
				PromptTokens:     10,
				CompletionTokens: 20,
				TotalTokens:      30,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	// Create client
	client := NewClient(server.URL)

	// Test completion
	ctx := context.Background()
	resp, err := client.Completions(ctx, &CompletionRequest{
		Model:  "test-model",
		Prompt: "test prompt",
	})
	if err != nil {
		t.Fatalf("Completions() error: %v", err)
	}

	// Verify response
	if resp.ID != "test-id" {
		t.Errorf("expected id=test-id, got %s", resp.ID)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(resp.Choices))
	}
	if resp.Choices[0].Text != "test response" {
		t.Errorf("expected text='test response', got %s", resp.Choices[0].Text)
	}
	if resp.Usage.TotalTokens != 30 {
		t.Errorf("expected total_tokens=30, got %d", resp.Usage.TotalTokens)
	}
}

func TestCompletionsValidation(t *testing.T) {
	client := NewClient("http://localhost:8000")
	ctx := context.Background()

	tests := []struct {
		name    string
		req     *CompletionRequest
		wantErr error
	}{
		{
			name: "empty model",
			req: &CompletionRequest{
				Prompt: "test",
			},
			wantErr: ErrEmptyModel,
		},
		{
			name: "empty prompt",
			req: &CompletionRequest{
				Model: "test",
			},
			wantErr: ErrEmptyPrompt,
		},
		{
			name: "invalid temperature (negative)",
			req: &CompletionRequest{
				Model:       "test",
				Prompt:      "test",
				Temperature: -0.5,
			},
			wantErr: ErrInvalidTemperature,
		},
		{
			name: "invalid temperature (too high)",
			req: &CompletionRequest{
				Model:       "test",
				Prompt:      "test",
				Temperature: 2.5,
			},
			wantErr: ErrInvalidTemperature,
		},
		{
			name: "invalid top_p (negative)",
			req: &CompletionRequest{
				Model:  "test",
				Prompt: "test",
				TopP:   -0.1,
			},
			wantErr: ErrInvalidTopP,
		},
		{
			name: "invalid top_p (too high)",
			req: &CompletionRequest{
				Model:  "test",
				Prompt: "test",
				TopP:   1.5,
			},
			wantErr: ErrInvalidTopP,
		},
		{
			name: "too many stop sequences",
			req: &CompletionRequest{
				Model:  "test",
				Prompt: "test",
				Stop:   []string{"a", "b", "c", "d", "e"},
			},
			wantErr: ErrTooManyStopSequences,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.Completions(ctx, tt.req)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr.Error()) {
				t.Errorf("expected error containing %q, got %q", tt.wantErr, err)
			}
		})
	}
}

func TestCompletionsHTTPError(t *testing.T) {
	// Create mock server that returns 500
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	_, err := client.Completions(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	httpErr, ok := err.(*HTTPError)
	if !ok {
		t.Fatalf("expected HTTPError, got %T", err)
	}

	if httpErr.StatusCode != 500 {
		t.Errorf("expected status 500, got %d", httpErr.StatusCode)
	}
	if !strings.Contains(httpErr.Body, "internal server error") {
		t.Errorf("expected body containing 'internal server error', got %q", httpErr.Body)
	}
}

func TestEmbeddings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("expected /v1/embeddings, got %s", r.URL.Path)
		}

		var req EmbeddingRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Model != "embedding-model" {
			t.Fatalf("expected model embedding-model, got %s", req.Model)
		}
		if len(req.Input) != 1 || req.Input[0] != "hello world" {
			t.Fatalf("unexpected input payload: %v", req.Input)
		}

		resp := EmbeddingResponse{
			Object: "list",
			Model:  req.Model,
			Data: []EmbeddingVector{
				{Object: "embedding", Index: 0, Embedding: []float64{0.1, 0.2, 0.3}},
			},
			Usage: &EmbeddingUsage{PromptTokens: 5, TotalTokens: 5},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	resp, err := client.Embeddings(ctx, &EmbeddingRequest{
		Model: "embedding-model",
		Input: []string{"hello world"},
	})
	if err != nil {
		t.Fatalf("Embeddings() error: %v", err)
	}

	if resp.Model != "embedding-model" {
		t.Fatalf("expected model embedding-model, got %s", resp.Model)
	}
	if len(resp.Data) != 1 {
		t.Fatalf("expected 1 embedding vector, got %d", len(resp.Data))
	}
	if got := resp.Data[0].Embedding; len(got) != 3 || got[0] != 0.1 || got[1] != 0.2 || got[2] != 0.3 {
		t.Fatalf("unexpected embedding vector: %v", got)
	}
}

func TestEmbeddingsValidation(t *testing.T) {
	client := NewClient("http://localhost:8000")
	ctx := context.Background()

	_, err := client.Embeddings(ctx, &EmbeddingRequest{
		Input: []string{"test"},
	})
	if err == nil || !strings.Contains(err.Error(), ErrEmptyModel.Error()) {
		t.Fatalf("expected ErrEmptyModel, got %v", err)
	}

	_, err = client.Embeddings(ctx, &EmbeddingRequest{
		Model: "test",
	})
	if err == nil || !strings.Contains(err.Error(), ErrEmptyEmbeddingInput.Error()) {
		t.Fatalf("expected ErrEmptyEmbeddingInput, got %v", err)
	}
}

func TestEmbeddingsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte("upstream error"))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	_, err := client.Embeddings(ctx, &EmbeddingRequest{
		Model: "test",
		Input: []string{"hello"},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestModels(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/models" {
			t.Errorf("expected /v1/models, got %s", r.URL.Path)
		}

		resp := ModelsResponse{
			Object: "list",
			Data: []Model{
				{
					ID:      "model-1",
					Object:  "model",
					Created: time.Now().Unix(),
					OwnedBy: "test",
				},
				{
					ID:      "model-2",
					Object:  "model",
					Created: time.Now().Unix(),
					OwnedBy: "test",
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	resp, err := client.Models(ctx)
	if err != nil {
		t.Fatalf("Models() error: %v", err)
	}

	if resp.Object != "list" {
		t.Errorf("expected object=list, got %s", resp.Object)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 models, got %d", len(resp.Data))
	}
	if resp.Data[0].ID != "model-1" {
		t.Errorf("expected model id=model-1, got %s", resp.Data[0].ID)
	}
}

func TestNewClientDefaults(t *testing.T) {
	client := NewClient("http://localhost:8000")
	if client.httpClient == nil {
		t.Fatal("expected default blocking client")
	}
	if client.streamClient == nil {
		t.Fatal("expected default streaming client")
	}
	if client.streamClient.Timeout != 0 {
		t.Errorf("expected streaming timeout=0, got %v", client.streamClient.Timeout)
	}
}

func TestClientOptions(t *testing.T) {
	// Test WithAPIKey
	client := NewClient("http://localhost:8000", WithAPIKey("test-key"))
	if client.apiKey != "test-key" {
		t.Errorf("expected apiKey=test-key, got %s", client.apiKey)
	}

	// Test WithHTTPClient
	customTransport := &http.Transport{}
	customClient := &http.Client{
		Timeout:   5 * time.Second,
		Transport: customTransport,
	}
	client = NewClient("http://localhost:8000", WithHTTPClient(customClient))
	if client.httpClient != customClient {
		t.Error("expected custom HTTP client")
	}
	if client.streamClient == nil {
		t.Fatal("expected streaming client to be initialized")
	}
	if client.streamClient.Transport != customTransport {
		t.Error("expected streaming client to reuse provided transport")
	}
	if client.streamClient.Timeout != 0 {
		t.Errorf("expected streaming client timeout=0, got %v", client.streamClient.Timeout)
	}

	// Test WithStreamingHTTPClient override
	customStreamTransport := &http.Transport{}
	streamClient := &http.Client{
		Timeout:   0,
		Transport: customStreamTransport,
	}
	client = NewClient("http://localhost:8000",
		WithHTTPClient(customClient),
		WithStreamingHTTPClient(streamClient),
	)
	if client.streamClient != streamClient {
		t.Error("expected streaming client override to be applied")
	}
	if client.streamClient.Transport != customStreamTransport {
		t.Error("expected streaming client to use custom transport override")
	}
}

func TestAPIKeyAuth(t *testing.T) {
	// Create mock server that verifies Authorization header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader != "Bearer test-api-key" {
			t.Errorf("expected Authorization: Bearer test-api-key, got %s", authHeader)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		resp := CompletionResponse{
			ID:      "test-id",
			Object:  "text_completion",
			Created: time.Now().Unix(),
			Model:   "test",
			Choices: []CompletionChoice{
				{Text: "response", Index: 0, FinishReason: "stop"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, WithAPIKey("test-api-key"))
	ctx := context.Background()

	_, err := client.Completions(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("Completions() with API key error: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	// Create slow server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Delay to trigger context cancellation
		time.Sleep(100 * time.Millisecond)
		io.WriteString(w, `{"id":"test"}`)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	_, err := client.Completions(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})

	if err == nil {
		t.Fatal("expected context deadline exceeded error, got nil")
	}
	if !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("expected context deadline error, got: %v", err)
	}
}
