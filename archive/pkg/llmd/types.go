// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package llmd provides an HTTP client for llm-d Gateway API (OpenAI-compatible completions endpoint).
//
// The client supports both blocking (Completions) and streaming (CompletionsStream) modes,
// with generic type-safe SSE parsing via StreamReader[T].
//
// Example (Blocking):
//
//	client := llmd.NewClient("http://gateway:8000")
//	resp, err := client.Completions(ctx, &llmd.CompletionRequest{
//	    Model:  "meta-llama/Llama-3.2-1B-Instruct",
//	    Prompt: "Hello world",
//	})
//	fmt.Println(resp.Choices[0].Text)
//
// Example (Streaming):
//
//	stream, err := client.CompletionsStream(ctx, &llmd.CompletionRequest{
//	    Model:  "meta-llama/Llama-3.2-1B-Instruct",
//	    Prompt: "Hello world",
//	    Stream: true,
//	})
//	defer stream.Close()
//	for {
//	    chunk, err := stream.Recv()
//	    if err == io.EOF { break }
//	    fmt.Print(chunk.Choices[0].Text)
//	}
package llmd

import (
	"errors"
	"fmt"
	"strings"
)

// Request validation errors
var (
	ErrEmptyModel           = errors.New("model is required")
	ErrEmptyPrompt          = errors.New("prompt is required")
	ErrInvalidTemperature   = errors.New("temperature must be 0.0-2.0")
	ErrInvalidTopP          = errors.New("top_p must be 0.0-1.0")
	ErrInvalidMaxTokens     = errors.New("max_tokens must be positive")
	ErrTooManyStopSequences = errors.New("stop sequences limited to 4")
	ErrEmptyEmbeddingInput  = errors.New("embedding input is required")
)

// Stream errors
var (
	ErrTooManyEmptyStreamMessages = errors.New("too many empty stream messages (>300)")
	ErrStreamNotInitialized       = errors.New("stream not initialized")
)

// CompletionRequest represents a request to /v1/completions
type CompletionRequest struct {
	// Model is the model ID (e.g., "meta-llama/Llama-3.2-1B-Instruct")
	Model string `json:"model"`

	// Prompt is the input text
	Prompt string `json:"prompt"`

	// MaxTokens is the maximum number of tokens to generate (default: 100)
	MaxTokens int `json:"max_tokens,omitempty"`

	// Temperature controls randomness (0.0 = deterministic, 2.0 = creative, default: 1.0)
	Temperature float64 `json:"temperature,omitempty"`

	// TopP controls nucleus sampling (0.0-1.0, default: 1.0)
	TopP float64 `json:"top_p,omitempty"`

	// Stop sequences (up to 4)
	Stop []string `json:"stop,omitempty"`

	// Stream enables server-sent events (default: false)
	Stream bool `json:"stream,omitempty"`

	// User identifier for abuse monitoring (optional)
	User string `json:"user,omitempty"`
}

// Validate checks if the request is valid
//
// Returns:
//   - ErrEmptyModel: Model is required
//   - ErrEmptyPrompt: Prompt is required
//   - ErrInvalidTemperature: Temperature must be 0.0-2.0
//   - ErrInvalidTopP: TopP must be 0.0-1.0
//   - ErrInvalidMaxTokens: MaxTokens must be positive if set
//   - ErrTooManyStopSequences: Stop sequences limited to 4
func (r *CompletionRequest) Validate() error {
	if r.Model == "" {
		return ErrEmptyModel
	}
	if r.Prompt == "" {
		return ErrEmptyPrompt
	}
	if r.Temperature < 0.0 || r.Temperature > 2.0 {
		return ErrInvalidTemperature
	}
	if r.TopP < 0.0 || r.TopP > 1.0 {
		return ErrInvalidTopP
	}
	if r.MaxTokens < 0 {
		return ErrInvalidMaxTokens
	}
	if len(r.Stop) > 4 {
		return ErrTooManyStopSequences
	}
	return nil
}

// CompletionResponse is a response from /v1/completions (blocking mode)
type CompletionResponse struct {
	// ID is a unique identifier for this completion
	ID string `json:"id"`

	// Object is always "text_completion"
	Object string `json:"object"`

	// Created is the Unix timestamp
	Created int64 `json:"created"`

	// Model is the model that generated the response
	Model string `json:"model"`

	// Choices contains the generated text
	Choices []CompletionChoice `json:"choices"`

	// Usage contains token counts
	Usage *CompletionUsage `json:"usage,omitempty"`
}

// CompletionChoice is a single completion choice
type CompletionChoice struct {
	// Text is the generated text
	Text string `json:"text"`

	// Index is the choice index (0-based)
	Index int `json:"index"`

	// FinishReason is why generation stopped
	// Values: "stop", "length", "content_filter", null
	FinishReason string `json:"finish_reason"`

	// LogProbs contains token probabilities (if requested)
	LogProbs *CompletionLogProbs `json:"logprobs,omitempty"`
}

// CompletionUsage contains token counts
type CompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// CompletionLogProbs contains token probabilities
type CompletionLogProbs struct {
	Tokens        []string             `json:"tokens"`
	TokenLogProbs []float64            `json:"token_logprobs"`
	TopLogProbs   []map[string]float64 `json:"top_logprobs"`
	TextOffset    []int                `json:"text_offset"`
}

// CompletionStreamChunk is a single chunk from SSE streaming
type CompletionStreamChunk struct {
	// ID is a unique identifier for this completion
	ID string `json:"id"`

	// Object is always "text_completion"
	Object string `json:"object"`

	// Created is the Unix timestamp
	Created int64 `json:"created"`

	// Model is the model that generated the response
	Model string `json:"model"`

	// Choices contains the incremental text delta
	Choices []CompletionStreamChoice `json:"choices"`
}

// CompletionStreamChoice is a single streaming choice
type CompletionStreamChoice struct {
	// Text is the incremental text delta
	Text string `json:"text"`

	// Index is the choice index (0-based)
	Index int `json:"index"`

	// FinishReason is why generation stopped (null until final chunk)
	// Values: "stop", "length", "content_filter", null
	FinishReason *string `json:"finish_reason"`

	// LogProbs contains token probabilities (if requested)
	LogProbs *CompletionLogProbs `json:"logprobs,omitempty"`
}

// EmbeddingRequest represents a request to /v1/embeddings.
type EmbeddingRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
	User  string   `json:"user,omitempty"`
}

// Validate checks if the embedding request is valid.
func (r *EmbeddingRequest) Validate() error {
	if strings.TrimSpace(r.Model) == "" {
		return ErrEmptyModel
	}
	if len(r.Input) == 0 {
		return ErrEmptyEmbeddingInput
	}
	return nil
}

// EmbeddingResponse is a response from /v1/embeddings.
type EmbeddingResponse struct {
	Object string            `json:"object"`
	Data   []EmbeddingVector `json:"data"`
	Model  string            `json:"model"`
	Usage  *EmbeddingUsage   `json:"usage,omitempty"`
}

// EmbeddingVector represents a single embedding result entry.
type EmbeddingVector struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

// EmbeddingUsage records token usage for embedding operations.
type EmbeddingUsage struct {
	PromptTokens int `json:"prompt_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// ModelsResponse is a response from /v1/models
type ModelsResponse struct {
	// Object is always "list"
	Object string `json:"object"`

	// Data contains the list of models
	Data []Model `json:"data"`
}

// Model represents a single model
type Model struct {
	// ID is the model identifier
	ID string `json:"id"`

	// Object is always "model"
	Object string `json:"object"`

	// Created is the Unix timestamp
	Created int64 `json:"created"`

	// OwnedBy is the organization that owns the model
	OwnedBy string `json:"owned_by"`
}

// HTTPError represents an HTTP error response
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
	Err        error
}

// Error implements error interface
func (e *HTTPError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("HTTP %d %s: %v (body: %s)", e.StatusCode, e.Status, e.Err, e.Body)
	}
	return fmt.Sprintf("HTTP %d %s: %s", e.StatusCode, e.Status, e.Body)
}

// Unwrap returns the underlying error
func (e *HTTPError) Unwrap() error {
	return e.Err
}
