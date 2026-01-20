// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration
// +build integration

// Integration tests for LocalAI client against live LocalAI service.
// Run with: go test -tags=integration ./pkg/orchestrator -run TestLocalAIIntegration -v

package orchestrator

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLocalAIIntegration_Generate tests live LocalAI API with real model.
func TestLocalAIIntegration_Generate(t *testing.T) {
	// Skip if LOCALAI_URL not set (CI environments)
	localaiURL := os.Getenv("LOCALAI_URL")
	if localaiURL == "" {
		localaiURL = "http://localhost:8080"
	}

	// Create client
	client, err := NewLocalAIClient(localaiURL, "qwen3-0.6b", 30*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() failed: %v", err)
	}

	// Test health first
	t.Run("health_check", func(t *testing.T) {
		ctx := context.Background()
		err := client.Health(ctx)
		if err != nil {
			t.Fatalf("Health() failed: %v", err)
		}
		t.Log("✅ LocalAI health check passed")
	})

	// Test simple generation
	t.Run("simple_generation", func(t *testing.T) {
		ctx := context.Background()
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
		tokensPerSec := float64(resp.TokensGenerated) / duration.Seconds()

		t.Logf("✅ Generation successful:")
		t.Logf("   Response: %q", resp.Text)
		t.Logf("   Tokens: %d generated, %d prompt", resp.TokensGenerated, resp.TokensPrompt)
		t.Logf("   Duration: %s (%.2f tok/s)", duration, tokensPerSec)
		t.Logf("   Model: %s", resp.Model)
		t.Logf("   Finish reason: %s", resp.FinishReason)

		// Validate response
		if resp.Text == "" {
			t.Error("Generate() returned empty text")
		}
		if resp.TokensGenerated == 0 {
			t.Error("Generate() returned 0 tokens")
		}
		if resp.Duration == 0 {
			t.Error("Generate() duration is 0")
		}

		// Validate answer contains number 4
		if !strings.Contains(strings.ToLower(resp.Text), "4") {
			t.Logf("⚠️  Warning: Expected answer to contain '4', got: %q", resp.Text)
		}
	})

	// Test longer generation
	t.Run("longer_generation", func(t *testing.T) {
		ctx := context.Background()
		req := GenerateRequest{
			Prompt:      "Explain the concept of recursion in programming in 2-3 sentences.",
			MaxTokens:   100,
			Temperature: 0.7,
		}

		t.Logf("Sending request: %q", req.Prompt)
		startTime := time.Now()

		resp, err := client.Generate(ctx, req)
		if err != nil {
			t.Fatalf("Generate() failed: %v", err)
		}

		duration := time.Since(startTime)
		tokensPerSec := float64(resp.TokensGenerated) / duration.Seconds()

		t.Logf("✅ Generation successful:")
		t.Logf("   Response: %q", resp.Text)
		t.Logf("   Tokens: %d generated", resp.TokensGenerated)
		t.Logf("   Duration: %s (%.2f tok/s)", duration, tokensPerSec)

		// Validate response length
		if len(resp.Text) < 50 {
			t.Errorf("Generate() response too short: %d chars", len(resp.Text))
		}
	})

	// Test with system prompt
	t.Run("system_prompt", func(t *testing.T) {
		ctx := context.Background()
		req := GenerateRequest{
			SystemPrompt: "You are a helpful assistant that speaks like a pirate.",
			Prompt:       "What is the capital of France?",
			MaxTokens:    50,
			Temperature:  0.8,
		}

		t.Logf("Sending request with system prompt")
		resp, err := client.Generate(ctx, req)
		if err != nil {
			t.Fatalf("Generate() failed: %v", err)
		}

		t.Logf("✅ Response: %q", resp.Text)

		// Should mention Paris
		if !strings.Contains(strings.ToLower(resp.Text), "paris") {
			t.Logf("⚠️  Warning: Expected answer to mention Paris, got: %q", resp.Text)
		}
	})

	// Test timeout handling
	t.Run("timeout_handling", func(t *testing.T) {
		// Create context with very short timeout
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		req := GenerateRequest{
			Prompt:    "Write a long essay about the history of the universe.",
			MaxTokens: 1000, // Large request that should timeout
		}

		t.Log("Sending request with 100ms timeout (should fail)")
		_, err := client.Generate(ctx, req)
		if err == nil {
			t.Error("Generate() expected timeout error, got nil")
		} else {
			t.Logf("✅ Timeout handled correctly: %v", err)
		}
	})
}

// TestLocalAIIntegration_Streaming tests SSE streaming functionality.
func TestLocalAIIntegration_Streaming(t *testing.T) {
	localaiURL := os.Getenv("LOCALAI_URL")
	if localaiURL == "" {
		localaiURL = "http://localhost:8080"
	}

	client, err := NewLocalAIClient(localaiURL, "qwen3-0.6b", 30*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() failed: %v", err)
	}

	t.Run("basic_streaming", func(t *testing.T) {
		ctx := context.Background()
		req := GenerateRequest{
			Prompt:      "Count from 1 to 5, one number per line.",
			MaxTokens:   50,
			Temperature: 0.3,
		}

		var tokens []string
		callback := func(token string) bool {
			tokens = append(tokens, token)
			t.Logf("   Token %d: %q", len(tokens), token)
			return true // Continue streaming
		}

		t.Log("Starting streaming request...")
		startTime := time.Now()
		err := client.GenerateStream(ctx, req, callback)
		duration := time.Since(startTime)

		if err != nil {
			t.Fatalf("GenerateStream() failed: %v", err)
		}

		t.Logf("✅ Streaming completed:")
		t.Logf("   Tokens received: %d", len(tokens))
		t.Logf("   Duration: %s", duration)
		t.Logf("   Full response: %q", strings.Join(tokens, ""))

		if len(tokens) == 0 {
			t.Error("GenerateStream() received 0 tokens")
		}
	})

	t.Run("early_termination", func(t *testing.T) {
		ctx := context.Background()
		req := GenerateRequest{
			Prompt:    "Write a long story.",
			MaxTokens: 200,
		}

		var tokens []string
		callback := func(token string) bool {
			tokens = append(tokens, token)
			// Stop after 5 tokens
			return len(tokens) < 5
		}

		t.Log("Starting streaming with early termination (5 tokens)...")
		err := client.GenerateStream(ctx, req, callback)
		if err != nil {
			t.Fatalf("GenerateStream() failed: %v", err)
		}

		t.Logf("✅ Early termination worked:")
		t.Logf("   Tokens received: %d (expected 5)", len(tokens))
		t.Logf("   Response: %q", strings.Join(tokens, ""))

		if len(tokens) != 5 {
			t.Errorf("GenerateStream() received %d tokens, want 5", len(tokens))
		}
	})
}

// TestLocalAIIntegration_Capabilities tests capability reporting.
func TestLocalAIIntegration_Capabilities(t *testing.T) {
	localaiURL := os.Getenv("LOCALAI_URL")
	if localaiURL == "" {
		localaiURL = "http://localhost:8080"
	}

	client, err := NewLocalAIClient(localaiURL, "qwen3-0.6b", 30*time.Second)
	if err != nil {
		t.Fatalf("NewLocalAIClient() failed: %v", err)
	}

	caps := client.Capabilities()

	t.Logf("LocalAI Capabilities:")
	t.Logf("   Backend Type: %s", caps.BackendType)
	t.Logf("   API Version: %s", caps.APIVersion)
	t.Logf("   Supports GPU: %v", caps.SupportsGPU)
	t.Logf("   Supports Streaming: %v", caps.SupportsStreaming)
	t.Logf("   Supports Functions: %v", caps.SupportsFunctions)
	t.Logf("   Supports Embeddings: %v", caps.SupportsEmbeddings)
	t.Logf("   Energy Profile: %s", caps.EnergyProfile)
	t.Logf("   Recommended Tiers: %v", caps.RecommendedTiers)

	// Validate capabilities
	if caps.BackendType != "localai" {
		t.Errorf("Capabilities() BackendType = %q, want %q", caps.BackendType, "localai")
	}
	if !caps.SupportsStreaming {
		t.Error("Capabilities() SupportsStreaming = false, want true")
	}
}
