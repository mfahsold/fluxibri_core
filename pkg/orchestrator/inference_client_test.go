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

// TestNewOllamaClient tests the OllamaClient constructor with various configurations.
func TestNewOllamaClient(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		baseURL   string
		modelName string
		timeout   time.Duration
		wantErr   bool
		errMsg    string
	}{
		{
			name:      "valid configuration",
			baseURL:   "http://ollama:11434",
			modelName: "qwen2.5:0.5b",
			timeout:   10 * time.Second,
			wantErr:   false,
		},
		{
			name:      "valid with default timeout",
			baseURL:   "http://ollama:11434",
			modelName: "qwen2.5:0.5b",
			timeout:   0, // Should default to 10s
			wantErr:   false,
		},
		{
			name:      "missing base URL",
			baseURL:   "",
			modelName: "qwen2.5:0.5b",
			timeout:   10 * time.Second,
			wantErr:   true,
			errMsg:    "base URL is required",
		},
		{
			name:      "missing model name",
			baseURL:   "http://ollama:11434",
			modelName: "",
			timeout:   10 * time.Second,
			wantErr:   true,
			errMsg:    "model name is required",
		},
	}

	for _, tt := range tests {
		tt := tt // Capture range variable
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := NewOllamaClient(tt.baseURL, tt.modelName, tt.timeout)

			if tt.wantErr {
				if err == nil {
					t.Errorf("NewOllamaClient() expected error containing %q, got nil", tt.errMsg)
				} else if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("NewOllamaClient() error = %v, want error containing %q", err, tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Errorf("NewOllamaClient() unexpected error: %v", err)
				return
			}

			if client == nil {
				t.Fatal("NewOllamaClient() returned nil client")
			}

			if client.baseURL != tt.baseURL {
				t.Errorf("NewOllamaClient() baseURL = %q, want %q", client.baseURL, tt.baseURL)
			}

			if client.modelName != tt.modelName {
				t.Errorf("NewOllamaClient() modelName = %q, want %q", client.modelName, tt.modelName)
			}

			if tt.timeout == 0 && client.timeout != 10*time.Second {
				t.Errorf("NewOllamaClient() timeout = %v, want default 10s", client.timeout)
			}
		})
	}
}

// TestOllamaClient_Generate tests the Generate method with InferenceBackend interface.
func TestOllamaClient_Generate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		req            GenerateRequest
		mockStatusCode int
		mockResponse   OllamaGenerateResponse
		mockError      bool
		wantErr        bool
		errMsg         string
		wantText       string
	}{
		{
			name: "successful generation",
			req: GenerateRequest{
				Prompt:      "What is 2+2?",
				MaxTokens:   100,
				Temperature: 0.7,
			},
			mockStatusCode: http.StatusOK,
			mockResponse: OllamaGenerateResponse{
				Model:     "qwen2.5:0.5b",
				Response:  "2+2 equals 4",
				Done:      true,
				EvalCount: 10,
				CreatedAt: time.Now(),
			},
			wantErr:  false,
			wantText: "2+2 equals 4",
		},
		{
			name: "empty prompt",
			req: GenerateRequest{
				Prompt: "",
			},
			mockStatusCode: http.StatusOK,
			wantErr:        true,
			errMsg:         "prompt cannot be empty",
		},
		{
			name: "server error 500",
			req: GenerateRequest{
				Prompt: "test",
			},
			mockStatusCode: http.StatusInternalServerError,
			wantErr:        true,
			errMsg:         "500", // ClassifiedError includes status code
		},
		{
			name: "server error 503",
			req: GenerateRequest{
				Prompt: "test",
			},
			mockStatusCode: http.StatusServiceUnavailable,
			wantErr:        true,
			errMsg:         "503", // ClassifiedError includes status code
		},
		{
			name: "incomplete response (done=false)",
			req: GenerateRequest{
				Prompt: "test",
			},
			mockStatusCode: http.StatusOK,
			mockResponse: OllamaGenerateResponse{
				Model:    "qwen2.5:0.5b",
				Response: "Partial response",
				Done:     false, // Not completed
			},
			wantErr: true,
			errMsg:  "not marked as done",
		},
		{
			name: "malformed JSON response",
			req: GenerateRequest{
				Prompt: "test",
			},
			mockStatusCode: http.StatusOK,
			mockError:      true,
			wantErr:        true,
			errMsg:         "decode response",
		},
	}

	for _, tt := range tests {
		tt := tt // Capture range variable
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create mock HTTP server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify request method and path
				if r.Method != http.MethodPost {
					t.Errorf("Expected POST request, got %s", r.Method)
				}
				if r.URL.Path != "/api/generate" {
					t.Errorf("Expected /api/generate path, got %s", r.URL.Path)
				}

				// Verify Content-Type
				if ct := r.Header.Get("Content-Type"); ct != "application/json" {
					t.Errorf("Expected Content-Type application/json, got %s", ct)
				}

				// Set response status
				w.WriteHeader(tt.mockStatusCode)

				// Return malformed JSON if requested
				if tt.mockError {
					w.Write([]byte("{invalid json"))
					return
				}

				// Return proper JSON response
				if tt.mockStatusCode == http.StatusOK {
					json.NewEncoder(w).Encode(tt.mockResponse)
				} else {
					w.Write([]byte(fmt.Sprintf("Error: status %d", tt.mockStatusCode)))
				}
			}))
			defer server.Close()

			// Create client pointing to mock server
			client, err := NewOllamaClient(server.URL, "qwen2.5:0.5b", 5*time.Second)
			if err != nil {
				t.Fatalf("NewOllamaClient() failed: %v", err)
			}

			// Execute Generate with GenerateRequest
			ctx := context.Background()
			genResp, err := client.Generate(ctx, tt.req)

			// Verify error expectations
			if tt.wantErr {
				if err == nil {
					t.Errorf("Generate() expected error containing %q, got nil", tt.errMsg)
				} else if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Generate() error = %v, want error containing %q", err, tt.errMsg)
				}
				return
			}

			// Verify success case
			if err != nil {
				t.Errorf("Generate() unexpected error: %v", err)
				return
			}

			if genResp.Text != tt.wantText {
				t.Errorf("Generate() response.Text = %q, want %q", genResp.Text, tt.wantText)
			}
			if genResp.TokensGenerated != tt.mockResponse.EvalCount {
				t.Errorf("Generate() tokens_generated = %d, want %d", genResp.TokensGenerated, tt.mockResponse.EvalCount)
			}
		})
	}
}

// TestOllamaClient_Generate_ContextCancellation tests that Generate respects context cancellation.
func TestOllamaClient_Generate_ContextCancellation(t *testing.T) {
	t.Parallel()

	// Create mock server with artificial delay
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second) // Simulate slow response
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(OllamaGenerateResponse{
			Model:    "qwen2.5:0.5b",
			Response: "Delayed response",
			Done:     true,
		})
	}))
	defer server.Close()

	client, err := NewOllamaClient(server.URL, "qwen2.5:0.5b", 10*time.Second)
	if err != nil {
		t.Fatalf("NewOllamaClient() failed: %v", err)
	}

	// Create context with short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// Execute Generate - should fail due to context timeout
	req := GenerateRequest{Prompt: "test prompt"}
	_, err = client.Generate(ctx, req)
	if err == nil {
		t.Error("Generate() expected context deadline exceeded error, got nil")
	}

	// Verify error is context-related
	if !strings.Contains(err.Error(), "context") && !strings.Contains(err.Error(), "deadline") {
		t.Errorf("Generate() error = %v, want context/deadline error", err)
	}
}

// TestOllamaClient_Health tests the Health method.
func TestOllamaClient_Health(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		mockStatusCode int
		wantErr        bool
		errMsg         string
	}{
		{
			name:           "healthy service",
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "service unavailable",
			mockStatusCode: http.StatusServiceUnavailable,
			wantErr:        true,
			errMsg:         "503", // ClassifiedError includes status code
		},
		{
			name:           "not found",
			mockStatusCode: http.StatusNotFound,
			wantErr:        true,
			errMsg:         "404", // ClassifiedError includes status code
		},
	}

	for _, tt := range tests {
		tt := tt // Capture range variable
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create mock HTTP server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/tags" {
					t.Errorf("Expected /api/tags path, got %s", r.URL.Path)
				}
				w.WriteHeader(tt.mockStatusCode)
			}))
			defer server.Close()

			client, err := NewOllamaClient(server.URL, "qwen2.5:0.5b", 5*time.Second)
			if err != nil {
				t.Fatalf("NewOllamaClient() failed: %v", err)
			}

			ctx := context.Background()
			err = client.Health(ctx)

			if tt.wantErr {
				if err == nil {
					t.Errorf("Health() expected error containing %q, got nil", tt.errMsg)
				} else if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Health() error = %v, want error containing %q", err, tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Errorf("Health() unexpected error: %v", err)
			}
		})
	}
}

// TestOllamaClient_Capabilities tests the Capabilities method.
func TestOllamaClient_Capabilities(t *testing.T) {
	t.Parallel()

	client, err := NewOllamaClient("http://localhost:11434", "qwen2.5:0.5b", 10*time.Second)
	if err != nil {
		t.Fatalf("NewOllamaClient() failed: %v", err)
	}

	caps := client.Capabilities()

	// Verify expected capabilities for Ollama
	if caps.SupportsGPU {
		t.Errorf("Capabilities() SupportsGPU = true, want false (Ollama uses CPU)")
	}
	if !caps.SupportsStreaming {
		t.Errorf("Capabilities() SupportsStreaming = false, want true")
	}
	if caps.SupportsFunctions {
		t.Errorf("Capabilities() SupportsFunctions = true, want false")
	}
	if caps.SupportsEmbeddings {
		t.Errorf("Capabilities() SupportsEmbeddings = true, want false")
	}
	if caps.BackendType != "ollama" {
		t.Errorf("Capabilities() BackendType = %q, want %q", caps.BackendType, "ollama")
	}
	if caps.EnergyProfile != "low" {
		t.Errorf("Capabilities() EnergyProfile = %q, want %q", caps.EnergyProfile, "low")
	}
	if len(caps.RecommendedTiers) < 1 {
		t.Errorf("Capabilities() RecommendedTiers is empty, want at least one tier")
	}
}
