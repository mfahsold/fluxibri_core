// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage backend

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
)

// InferenceRequest represents a request to an inference backend.
type InferenceRequest struct {
	ModelName   string
	Prompt      string
	Temperature float32
	TopP        float32
	MaxTokens   int
	// Future additions: Stop sequences, stream mode, etc.
}

// InferenceResponse contains the output from an inference backend.
type InferenceResponse struct {
	Completion  string
	TokenCounts struct {
		PromptTokens     int
		CompletionTokens int
		TotalTokens      int
	}
}

// BackendTelemetry contains performance and resource usage metrics.
type BackendTelemetry struct {
	LatencyMillis int64
	EnergyMilliJ  float64
	GPUMemoryUsed int64 // In bytes
	IsAvailable   bool
}

// BackendAdapter defines the standard interface for an inference backend.
// It abstracts away the specific communication protocols and capabilities of
// different model serving systems (like vLLM, llama.cpp server, etc.).
type BackendAdapter interface {
	// ID returns the unique identifier for this backend instance (e.g., "vllm-cuda-0").
	ID() string

	// Provider returns the type of backend (e.g., "vllm", "llama.cpp").
	Provider() string

	// Generate performs inference using the backend.
	Generate(ctx context.Context, req *InferenceRequest) (*InferenceResponse, error)

	// GetTelemetry returns the latest telemetry data for the backend.
	GetTelemetry() (*BackendTelemetry, error)

	// IsAvailable checks if the backend is healthy and ready to serve requests.
	IsAvailable() bool

	// LoadModel instructs the backend to load a model into memory.
	// This can be a no-op if the backend loads models on-demand.
	LoadModel(ctx context.Context, modelName string) error

	// UnloadModel instructs the backend to unload a model.
	UnloadModel(ctx context.Context, modelName string) error
}
