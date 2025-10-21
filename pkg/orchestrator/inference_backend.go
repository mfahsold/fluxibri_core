// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides backend abstraction for LLM inference services.
//
// This file defines the unified interface for all inference backends (LocalAI, Ollama, llama.cpp)
// enabling the orchestrator to route requests to appropriate backends based on worker capabilities,
// energy profiles, and query requirements.

package orchestrator

import (
	"context"
	"time"
)

// InferenceBackend provides a unified interface for all LLM inference backends.
// Implementations include LocalAI (OpenAI-compatible), Ollama (custom API), and legacy llama.cpp (CGO).
//
// Design Philosophy:
//   - OpenAI-first: Primary API surface matches OpenAI's chat completions
//   - Streaming support: All backends must support token-by-token streaming
//   - Capability reporting: Backends declare their features (GPU, vision, functions)
//   - Context-aware: All operations respect context cancellation and timeouts
//
// Example Usage:
//
//	backend := NewLocalAIClient(url, model, timeout)
//	req := GenerateRequest{
//	    Prompt: "What is 2+2?",
//	    MaxTokens: 100,
//	}
//	resp, err := backend.Generate(ctx, req)
type InferenceBackend interface {
	// Generate produces text from a prompt in synchronous mode.
	// Returns complete response after generation finishes.
	//
	// Parameters:
	//   - ctx: Context for cancellation and timeout control
	//   - req: Generation request with prompt, model, parameters
	//
	// Returns:
	//   - GenerateResponse: Complete generated text with metadata
	//   - error: Network errors, API errors, or timeout (wrapped per AGENTS.md EH-001)
	Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)

	// GenerateStream produces text with token-by-token streaming.
	// Callback receives each token as generated; return false to stop early.
	//
	// Parameters:
	//   - ctx: Context for cancellation
	//   - req: Generation request (Stream field is ignored, always streams)
	//   - callback: Function called for each token; return false to abort
	//
	// Returns:
	//   - error: Stream errors, network issues, or callback abort
	GenerateStream(ctx context.Context, req GenerateRequest, callback func(token string) bool) error

	// Embed computes vector embeddings for the input text.
	// Returns high-dimensional vector representation suitable for similarity search.
	//
	// Parameters:
	//   - ctx: Context for timeout control
	//   - text: Input text to embed
	//
	// Returns:
	//   - []float64: Embedding vector (dimension depends on model)
	//   - error: Unsupported operation or API error
	Embed(ctx context.Context, text string) ([]float64, error)

	// Health checks if the backend service is reachable and operational.
	// Used by orchestrator health checks and circuit breaker logic.
	//
	// Returns:
	//   - error: nil if healthy, error with details if unhealthy
	Health(ctx context.Context) error

	// Capabilities reports backend features and hardware requirements.
	// Used by scheduler for intelligent worker selection.
	//
	// Returns:
	//   - BackendCapabilities: Feature flags and resource requirements
	Capabilities() BackendCapabilities
}

// GenerateRequest encapsulates all parameters for text generation.
// Designed to be backend-agnostic while supporting common features.
type GenerateRequest struct {
	// Prompt is the input text for generation
	Prompt string

	// Model specifies which model to use (backend-specific naming)
	// Examples: "gpt-3.5-turbo" (LocalAI), "qwen2.5:0.5b" (Ollama)
	Model string

	// MaxTokens limits the output length (0 = backend default)
	MaxTokens int

	// Temperature controls randomness (0.0 = deterministic, 1.0+ = creative)
	Temperature float32

	// Stream enables token-by-token streaming (only used by Generate, ignored by GenerateStream)
	Stream bool

	// Stop sequences that should halt generation
	Stop []string

	// SystemPrompt sets the system instruction (OpenAI-style)
	SystemPrompt string

	// TopP nucleus sampling parameter (0.0-1.0, 0 = disabled)
	TopP float32

	// TopK top-k sampling parameter (0 = disabled)
	TopK int

	// RepetitionPenalty discourages token repetition (1.0 = no penalty)
	RepetitionPenalty float32
}

// GenerateResponse contains the complete generation result with metadata.
type GenerateResponse struct {
	// Text is the generated output
	Text string

	// TokensGenerated counts output tokens (excludes prompt)
	TokensGenerated int

	// TokensPrompt counts input tokens
	TokensPrompt int

	// Duration is total generation time (including network overhead)
	Duration time.Duration

	// Model is the actual model used (may differ from request if aliased)
	Model string

	// FinishReason explains why generation stopped
	// Values: "stop" (natural end), "length" (max_tokens), "error", "cancelled"
	FinishReason string
}

// BackendCapabilities describes what a backend implementation supports.
// Used by orchestrator scheduler to match workers to queries.
type BackendCapabilities struct {
	// SupportsGPU indicates GPU acceleration availability
	SupportsGPU bool

	// SupportsStreaming indicates token-by-token streaming support
	SupportsStreaming bool

	// SupportsVision indicates multimodal image+text input
	SupportsVision bool

	// SupportsFunctions indicates OpenAI function calling support
	SupportsFunctions bool

	// SupportsEmbeddings indicates vector embedding computation
	SupportsEmbeddings bool

	// MaxModelSize is the largest model (in GB) this backend can handle
	// 0 = unlimited, >0 = hard limit
	MaxModelSize int64

	// EnergyProfile estimates power consumption
	// Values: "low" (<10W), "medium" (10-50W), "high" (>50W)
	EnergyProfile string

	// RecommendedTiers lists which worker tiers should use this backend
	// Examples: ["pico", "micro"], ["small", "big"]
	RecommendedTiers []string

	// BackendType identifies the implementation
	// Values: "localai", "ollama", "llama.cpp", "vllm", "transformers"
	BackendType string

	// APIVersion for compatibility tracking (e.g., "openai-v1", "ollama-v1")
	APIVersion string
}

// Common error types for consistent error handling across backends

// IsRetryableError returns true if the error is transient and should be retried.
// Examples: network timeouts, 503 Service Unavailable, connection refused
func IsRetryableError(err error) bool {
	if err == nil {
		return false
	}
	// TODO: Implement proper error classification
	// Check for: context.DeadlineExceeded, net.Error with Timeout(), HTTP 503/429
	return false
}

// IsClientError returns true if the error is due to invalid input (4xx HTTP status).
// These errors should NOT be retried.
func IsClientError(err error) bool {
	if err == nil {
		return false
	}
	// TODO: Implement HTTP status code checking
	// Check for: 400 Bad Request, 401 Unauthorized, 404 Not Found
	return false
}
