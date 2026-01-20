// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e
// +build e2e

package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

// TestE2E_LocalAI_DirectGeneration tests direct LocalAI generation through the orchestrator.
//
// This test validates the full stack:
// 1. Config loading (LOCALAI_URL, LOCALAI_MODEL, LOCALAI_TIMEOUT)
// 2. LocalAI client initialization
// 3. Direct generation through InferenceBackend interface
// 4. Response parsing and validation
//
// Prerequisites:
// - LocalAI service running at LOCALAI_URL (default: http://localhost:8080)
// - Model loaded (default: gpt-3.5-turbo or LOCALAI_MODEL)
// - Network connectivity
//
// Run with: go test -tags=e2e ./pkg/orchestrator -run TestE2E_LocalAI -v
func TestE2E_LocalAI_DirectGeneration(t *testing.T) {
	// Load configuration
	config.Load()

	if !config.LocalAIEnabled() {
		t.Skip("LocalAI backend disabled (LOCALAI_ENABLED=false)")
	}

	// Initialize LocalAI client
	localaiURL := config.LocalAIURL()
	localaiModel := config.LocalAIModel()
	localaiTimeout := config.LocalAITimeout()

	t.Logf("Initializing LocalAI client: url=%s, model=%s, timeout=%v", localaiURL, localaiModel, localaiTimeout)

	client, err := NewLocalAIClient(localaiURL, localaiModel, localaiTimeout)
	if err != nil {
		t.Fatalf("Failed to initialize LocalAI client: %v", err)
	}

	// Test 1: Health check
	t.Run("health_check", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := client.Health(ctx); err != nil {
			t.Fatalf("Health check failed: %v", err)
		}

		t.Log("✅ LocalAI service is healthy")
	})

	// Test 2: Simple generation
	t.Run("simple_generation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		req := GenerateRequest{
			Prompt:      "What is 2+2? Answer in one short sentence.",
			MaxTokens:   50,
			Temperature: 0.3, // Low temperature for deterministic output
		}

		t.Logf("Sending request: %q", req.Prompt)
		startTime := time.Now()

		resp, err := client.Generate(ctx, req)
		if err != nil {
			t.Fatalf("Generate() failed: %v", err)
		}

		duration := time.Since(startTime)

		t.Logf("✅ Generation successful:")
		t.Logf("   Response: %q", resp.Text)
		t.Logf("   Tokens: %d generated, %d prompt", resp.TokensGenerated, resp.TokensPrompt)
		t.Logf("   Duration: %s", duration)
		t.Logf("   Finish reason: %s", resp.FinishReason)

		// Validate response
		if resp.Text == "" {
			t.Error("Response text is empty")
		}
		if resp.TokensGenerated == 0 {
			t.Error("No tokens generated")
		}
		if resp.FinishReason == "" {
			t.Error("Finish reason is empty")
		}
	})

	// Test 3: Streaming generation
	t.Run("streaming_generation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		req := GenerateRequest{
			Prompt:      "Count from 1 to 5, one number per line.",
			MaxTokens:   100,
			Temperature: 0.3,
		}

		t.Logf("Starting streaming request: %q", req.Prompt)

		tokenCount := 0
		var fullResponse string

		callback := func(token string) bool {
			tokenCount++
			fullResponse += token
			return true // Continue streaming
		}

		startTime := time.Now()
		err := client.GenerateStream(ctx, req, callback)
		duration := time.Since(startTime)

		if err != nil {
			t.Fatalf("GenerateStream() failed: %v", err)
		}

		t.Logf("✅ Streaming completed:")
		t.Logf("   Tokens received: %d", tokenCount)
		t.Logf("   Duration: %s", duration)
		t.Logf("   Full response: %q", fullResponse)

		// Validate streaming
		if tokenCount == 0 {
			t.Error("No tokens received via streaming")
		}
		if fullResponse == "" {
			t.Error("Full response is empty")
		}
	})

	// Test 4: Capabilities reporting
	t.Run("capabilities", func(t *testing.T) {
		caps := client.Capabilities()

		t.Logf("✅ LocalAI capabilities:")
		t.Logf("   GPU support: %v", caps.SupportsGPU)
		t.Logf("   Streaming: %v", caps.SupportsStreaming)
		t.Logf("   Functions: %v", caps.SupportsFunctions)
		t.Logf("   Embeddings: %v", caps.SupportsEmbeddings)
		t.Logf("   Energy profile: %s", caps.EnergyProfile)

		// Validate expected capabilities
		if !caps.SupportsStreaming {
			t.Error("LocalAI should support streaming")
		}
	})
}

// TestE2E_Ollama_DirectGeneration tests direct Ollama generation through the orchestrator.
//
// Run with: go test -tags=e2e ./pkg/orchestrator -run TestE2E_Ollama -v
func TestE2E_Ollama_DirectGeneration(t *testing.T) {
	// Load configuration
	config.Load()

	if !config.OllamaEnabled() {
		t.Skip("Ollama backend disabled (OLLAMA_ENABLED=false)")
	}

	// Initialize Ollama client
	ollamaURL := config.OllamaURL()
	ollamaModel := config.OllamaModel()
	ollamaTimeout := config.OllamaTimeout()

	t.Logf("Initializing Ollama client: url=%s, model=%s, timeout=%v", ollamaURL, ollamaModel, ollamaTimeout)

	client, err := NewOllamaClient(ollamaURL, ollamaModel, ollamaTimeout)
	if err != nil {
		t.Fatalf("Failed to initialize Ollama client: %v", err)
	}

	// Test 1: Health check
	t.Run("health_check", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := client.Health(ctx); err != nil {
			t.Fatalf("Health check failed: %v", err)
		}

		t.Log("✅ Ollama service is healthy")
	})

	// Test 2: Simple generation
	t.Run("simple_generation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		req := GenerateRequest{
			Prompt:      "What is 2+2? Answer in one short sentence.",
			MaxTokens:   50,
			Temperature: 0.3,
		}

		t.Logf("Sending request: %q", req.Prompt)
		startTime := time.Now()

		resp, err := client.Generate(ctx, req)
		if err != nil {
			t.Fatalf("Generate() failed: %v", err)
		}

		duration := time.Since(startTime)

		t.Logf("✅ Generation successful:")
		t.Logf("   Response: %q", resp.Text)
		t.Logf("   Tokens: %d generated", resp.TokensGenerated)
		t.Logf("   Duration: %s", duration)

		// Validate response
		if resp.Text == "" {
			t.Error("Response text is empty")
		}
	})

	// Test 3: Capabilities reporting
	t.Run("capabilities", func(t *testing.T) {
		caps := client.Capabilities()

		t.Logf("✅ Ollama capabilities:")
		t.Logf("   GPU support: %v", caps.SupportsGPU)
		t.Logf("   Streaming: %v", caps.SupportsStreaming)
		t.Logf("   Energy profile: %s", caps.EnergyProfile)
	})
}

// TestE2E_BackendComparison compares LocalAI and Ollama performance.
//
// This test runs the same prompt on both backends and compares:
// - Latency (time to first token, total duration)
// - Token throughput (tokens/second)
// - Response quality (length, coherence)
//
// Run with: go test -tags=e2e ./pkg/orchestrator -run TestE2E_BackendComparison -v
func TestE2E_BackendComparison(t *testing.T) {
	config.Load()

	if !config.LocalAIEnabled() || !config.OllamaEnabled() {
		t.Skip("Both LocalAI and Ollama must be enabled for comparison")
	}

	prompt := "Explain quantum computing in 2 sentences."

	// Test LocalAI
	localaiClient, err := NewLocalAIClient(config.LocalAIURL(), config.LocalAIModel(), config.LocalAITimeout())
	if err != nil {
		t.Fatalf("Failed to initialize LocalAI: %v", err)
	}

	// Test Ollama
	ollamaClient, err := NewOllamaClient(config.OllamaURL(), config.OllamaModel(), config.OllamaTimeout())
	if err != nil {
		t.Fatalf("Failed to initialize Ollama: %v", err)
	}

	ctx := context.Background()

	t.Run("localai_performance", func(t *testing.T) {
		req := GenerateRequest{
			Prompt:      prompt,
			MaxTokens:   100,
			Temperature: 0.5,
		}

		startTime := time.Now()
		resp, err := localaiClient.Generate(ctx, req)
		duration := time.Since(startTime)

		if err != nil {
			t.Fatalf("LocalAI generation failed: %v", err)
		}

		tokensPerSec := float64(resp.TokensGenerated) / duration.Seconds()

		t.Logf("📊 LocalAI Performance:")
		t.Logf("   Duration: %s", duration)
		t.Logf("   Tokens: %d", resp.TokensGenerated)
		t.Logf("   Throughput: %.2f tok/s", tokensPerSec)

		// Truncate response for logging
		maxLen := 100
		if len(resp.Text) > maxLen {
			t.Logf("   Response: %q...", resp.Text[:maxLen])
		} else {
			t.Logf("   Response: %q", resp.Text)
		}
	})

	t.Run("ollama_performance", func(t *testing.T) {
		req := GenerateRequest{
			Prompt:      prompt,
			MaxTokens:   100,
			Temperature: 0.5,
		}

		startTime := time.Now()
		resp, err := ollamaClient.Generate(ctx, req)
		duration := time.Since(startTime)

		if err != nil {
			t.Fatalf("Ollama generation failed: %v", err)
		}

		tokensPerSec := float64(resp.TokensGenerated) / duration.Seconds()

		t.Logf("📊 Ollama Performance:")
		t.Logf("   Duration: %s", duration)
		t.Logf("   Tokens: %d", resp.TokensGenerated)
		t.Logf("   Throughput: %.2f tok/s", tokensPerSec)

		// Truncate response for logging
		maxLen := 100
		if len(resp.Text) > maxLen {
			t.Logf("   Response: %q...", resp.Text[:maxLen])
		} else {
			t.Logf("   Response: %q", resp.Text)
		}
	})
}
