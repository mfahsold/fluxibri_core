// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package v1 provides OpenAI-compatible API types.
package v1

// ChatCompletionRequest represents a chat completions API request.
type ChatCompletionRequest struct {
	Model           string           `json:"model"`
	Messages        []ChatMessage    `json:"messages"`
	Temperature     float32          `json:"temperature,omitempty"`
	MaxTokens       int              `json:"max_tokens,omitempty"`
	Stream          bool             `json:"stream,omitempty"`
	FluxibriOptions *FluxibriOptions `json:"fluxibri_options,omitempty"`
}

// FluxibriOptions contains Fluxibri-specific request options.
type FluxibriOptions struct {
	EnergyPreference string `json:"energy_preference,omitempty"` // "renewable_only", "cost_optimized", "balanced"
	MaxWaitTime      int    `json:"max_wait_time,omitempty"`     // seconds
	Priority         string `json:"priority,omitempty"`          // "low", "normal", "high"
}

// ChatMessage represents a message in the conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatCompletionResponse represents a chat completions API response.
type ChatCompletionResponse struct {
	ID               string                 `json:"id"`
	Object           string                 `json:"object"`
	Created          int64                  `json:"created"`
	Model            string                 `json:"model"`
	Choices          []ChatCompletionChoice `json:"choices"`
	Usage            *TokenUsage            `json:"usage"`
	FluxibriMetadata *FluxibriMetadata      `json:"fluxibri_metadata,omitempty"`
}

// FluxibriMetadata contains energy and orchestration metadata for the response.
type FluxibriMetadata struct {
	EnergyUsed       float64 `json:"energy_used_wh,omitempty"` // Wh
	WorkerID         string  `json:"worker_id,omitempty"`
	BatteryLevelPre  float64 `json:"battery_level_pre,omitempty"`  // %
	BatteryLevelPost float64 `json:"battery_level_post,omitempty"` // %
	SolarProduction  float64 `json:"solar_production_w,omitempty"` // W
	ProcessingTime   int64   `json:"processing_time_ms,omitempty"`
	RenewablePercent float64 `json:"renewable_percent,omitempty"` // 0-100
}

// ChatCompletionChoice represents a generated choice.
type ChatCompletionChoice struct {
	Index        int          `json:"index"`
	Message      *ChatMessage `json:"message"`
	FinishReason string       `json:"finish_reason"`
}

// TokenUsage represents token consumption.
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ModelListResponse represents GET /v1/models response.
type ModelListResponse struct {
	Object string      `json:"object"`
	Data   []ModelInfo `json:"data"`
}

// ModelInfo represents a single model.
type ModelInfo struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// HealthResponse represents GET /health response.
type HealthResponse struct {
	Status    string                   `json:"status"`
	Timestamp int64                    `json:"timestamp"`
	Version   string                   `json:"version"`
	Services  map[string]ServiceHealth `json:"services"`
}

// ServiceHealth represents a service health status.
type ServiceHealth struct {
	Status    string `json:"status"`
	Latency   int64  `json:"latency_ms"`
	LastCheck int64  `json:"last_check"`
}

// ErrorResponse represents an API error.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail contains error information.
type ErrorDetail struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
}

// EmbeddingRequest represents an embeddings request.
type EmbeddingRequest struct {
	Input string `json:"input"`
	Model string `json:"model"`
}

// EmbeddingResponse represents an embeddings response.
type EmbeddingResponse struct {
	Object string          `json:"object"`
	Data   []EmbeddingData `json:"data"`
	Model  string          `json:"model"`
}

// EmbeddingData represents a single embedding.
type EmbeddingData struct {
	Object    string    `json:"object"`
	Embedding []float32 `json:"embedding"`
	Index     int       `json:"index"`
}
