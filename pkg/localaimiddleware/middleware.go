// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package localaimiddleware provides an HTTP reverse proxy that intercepts LocalAI requests
// and routes them through Fluxibri's orchestration layer.
//
// This middleware enables:
//   - Energy-aware worker tier selection (micro/small/big)
//   - Metrics collection (compute time, tokens, model usage)
//   - Circuit breaker protection
//   - Retry logic with error classification
//   - OpenAI-compatible API (no breaking changes)
//
// Architecture:
//
//	User/Client → LocalAI Middleware (port 8081) → Orchestrator → Backend Selector → Worker
//	                    ↓                              ↓
//	              Metrics Collection          Energy-Aware Routing
//
// Usage:
//
//	middleware := NewMiddleware(config)
//	http.ListenAndServe(":8081", middleware)
//
// OpenAI clients can point to http://localhost:8081 instead of http://localhost:8080

package localaimiddleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	"go.uber.org/zap"
)

// Middleware is an HTTP reverse proxy that routes LocalAI requests through Fluxibri orchestrator
type Middleware struct {
	config          *Config
	orchestrator    orchestrator.InferenceBackend // Backend to route requests to
	metrics         *MetricsCollector
	logger          *zap.SugaredLogger
	healthyBackends map[string]bool // Track which backends are healthy
	backendMutex    sync.RWMutex
}

// Config holds middleware configuration
type Config struct {
	// Orchestrator backend to use (LocalAI, Ollama, or custom)
	Backend orchestrator.InferenceBackend

	// Enable detailed metrics collection
	MetricsEnabled bool

	// Enable debug logging
	Debug bool

	// Timeout for requests
	RequestTimeout time.Duration
}

// NewMiddleware creates a new LocalAI middleware instance
func NewMiddleware(cfg *Config) (*Middleware, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}
	if cfg.Backend == nil {
		return nil, fmt.Errorf("backend cannot be nil")
	}

	// Default timeout
	if cfg.RequestTimeout == 0 {
		cfg.RequestTimeout = 5 * time.Minute
	}

	logger := zap.L().Named("localai-middleware").Sugar()
	if cfg.Debug {
		logger = logger.With("debug", true)
	}

	m := &Middleware{
		config:          cfg,
		orchestrator:    cfg.Backend,
		metrics:         NewMetricsCollector(cfg.MetricsEnabled),
		logger:          logger,
		healthyBackends: make(map[string]bool),
	}

	logger.Infow("LocalAI middleware initialized",
		"metrics_enabled", cfg.MetricsEnabled,
		"timeout", cfg.RequestTimeout,
	)

	return m, nil
}

// ServeHTTP implements http.Handler interface
// Routes:
//   - POST /v1/chat/completions → Chat completion (OpenAI compatible)
//   - POST /v1/completions → Text completion (OpenAI compatible)
//   - GET /v1/models → List available models
//   - GET /health → Middleware health check
//   - GET /metrics → Prometheus-style metrics
func (m *Middleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now()

	// Log incoming request
	m.logger.Debugw("Incoming request",
		"method", r.Method,
		"path", r.URL.Path,
		"remote_addr", r.RemoteAddr,
	)

	// Route to appropriate handler
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
		m.handleChatCompletion(w, r, startTime)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/completions":
		m.handleCompletion(w, r, startTime)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		m.handleListModels(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/health":
		m.handleHealth(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/metrics":
		m.handleMetrics(w, r)
	default:
		m.logger.Warnw("Unknown route",
			"method", r.Method,
			"path", r.URL.Path,
		)
		http.Error(w, fmt.Sprintf("Unknown route: %s %s", r.Method, r.URL.Path), http.StatusNotFound)
	}
}

// handleChatCompletion processes OpenAI chat completion requests
func (m *Middleware) handleChatCompletion(w http.ResponseWriter, r *http.Request, startTime time.Time) {
	ctx, cancel := context.WithTimeout(r.Context(), m.config.RequestTimeout)
	defer cancel()

	// Parse OpenAI request
	var openAIReq OpenAIChatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&openAIReq); err != nil {
		m.logger.Errorw("Failed to parse chat completion request", "error", err)
		http.Error(w, fmt.Sprintf("Invalid request: %v", err), http.StatusBadRequest)
		return
	}

	m.logger.Infow("Chat completion request",
		"model", openAIReq.Model,
		"messages", len(openAIReq.Messages),
		"stream", openAIReq.Stream,
	)

	// Convert to Fluxibri format
	fluxReq, err := ConvertOpenAIToChatRequest(&openAIReq)
	if err != nil {
		m.logger.Errorw("Failed to convert request", "error", err)
		http.Error(w, fmt.Sprintf("Invalid request format: %v", err), http.StatusBadRequest)
		return
	}

	// Record request metrics
	m.metrics.RecordRequest(openAIReq.Model, "chat_completion")

	// Handle streaming vs non-streaming
	if openAIReq.Stream {
		m.handleStreamingChatCompletion(w, r, ctx, &openAIReq, fluxReq, startTime)
	} else {
		m.handleNonStreamingChatCompletion(w, r, ctx, &openAIReq, fluxReq, startTime)
	}
}

// handleNonStreamingChatCompletion handles synchronous chat completion
func (m *Middleware) handleNonStreamingChatCompletion(
	w http.ResponseWriter,
	r *http.Request,
	ctx context.Context,
	openAIReq *OpenAIChatCompletionRequest,
	fluxReq orchestrator.GenerateRequest,
	startTime time.Time,
) {
	// Call orchestrator
	resp, err := m.orchestrator.Generate(ctx, fluxReq)
	if err != nil {
		// Classify error
		errorType := orchestrator.GetErrorType(err)
		statusCode := http.StatusInternalServerError

		// Map error type to HTTP status
		switch errorType {
		case orchestrator.ErrorTypeFatal:
			statusCode = http.StatusBadRequest
		case orchestrator.ErrorTypeCancelled:
			statusCode = http.StatusRequestTimeout
		case orchestrator.ErrorTypeRateLimited:
			statusCode = http.StatusTooManyRequests
		}

		m.logger.Errorw("Generation failed",
			"error", err,
			"error_type", errorType,
		)

		// Record error metrics
		m.metrics.RecordError(openAIReq.Model, errorType.String())

		http.Error(w, fmt.Sprintf("Generation failed: %v", err), statusCode)
		return
	}

	// Convert to OpenAI response format
	openAIResp := ConvertToOpenAIChatResponse(&resp, openAIReq.Model)

	// Record success metrics
	duration := time.Since(startTime)
	m.metrics.RecordSuccess(openAIReq.Model, duration, resp.TokensGenerated, resp.TokensPrompt)

	m.logger.Infow("Chat completion successful",
		"model", openAIReq.Model,
		"duration", duration,
		"tokens_generated", resp.TokensGenerated,
		"tokens_prompt", resp.TokensPrompt,
	)

	// Write response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(openAIResp); err != nil {
		m.logger.Errorw("Failed to encode response", "error", err)
	}
}

// handleStreamingChatCompletion handles streaming chat completion (SSE)
func (m *Middleware) handleStreamingChatCompletion(
	w http.ResponseWriter,
	r *http.Request,
	ctx context.Context,
	openAIReq *OpenAIChatCompletionRequest,
	fluxReq orchestrator.GenerateRequest,
	startTime time.Time,
) {
	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		m.logger.Error("Streaming not supported")
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	// Track metrics
	var tokenCount int
	var lastFlush time.Time

	// Stream callback
	callback := func(token string) bool {
		tokenCount++

		// Create OpenAI streaming chunk
		chunk := &OpenAIChatCompletionStreamChunk{
			ID:      fmt.Sprintf("chatcmpl-%d", time.Now().Unix()),
			Object:  "chat.completion.chunk",
			Created: time.Now().Unix(),
			Model:   openAIReq.Model,
			Choices: []OpenAIStreamChoice{
				{
					Index: 0,
					Delta: OpenAIDelta{
						Content: token,
					},
					FinishReason: nil,
				},
			},
		}

		// Marshal to JSON
		chunkJSON, err := json.Marshal(chunk)
		if err != nil {
			m.logger.Errorw("Failed to marshal streaming chunk", "error", err)
			return false // Abort stream
		}

		// Write SSE format
		fmt.Fprintf(w, "data: %s\n\n", chunkJSON)

		// Flush every 100ms or every 10 tokens (whichever comes first)
		now := time.Now()
		if now.Sub(lastFlush) > 100*time.Millisecond || tokenCount%10 == 0 {
			flusher.Flush()
			lastFlush = now
		}

		// Check for context cancellation
		select {
		case <-ctx.Done():
			return false // Abort stream
		default:
			return true // Continue
		}
	}

	// Call orchestrator with streaming
	err := m.orchestrator.GenerateStream(ctx, fluxReq, callback)

	// Send final [DONE] message
	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()

	// Record metrics
	duration := time.Since(startTime)
	if err != nil {
		errorType := orchestrator.GetErrorType(err)
		m.logger.Errorw("Streaming failed",
			"error", err,
			"error_type", errorType,
			"tokens_streamed", tokenCount,
		)
		m.metrics.RecordError(openAIReq.Model, errorType.String())
	} else {
		m.metrics.RecordSuccess(openAIReq.Model, duration, tokenCount, 0)
		m.logger.Infow("Streaming completed",
			"model", openAIReq.Model,
			"duration", duration,
			"tokens_streamed", tokenCount,
		)
	}
}

// handleCompletion processes OpenAI text completion requests
func (m *Middleware) handleCompletion(w http.ResponseWriter, r *http.Request, startTime time.Time) {
	// Similar to handleChatCompletion but for text completions
	// For now, return not implemented
	http.Error(w, "Text completions not yet implemented (use /v1/chat/completions)", http.StatusNotImplemented)
}

// handleListModels returns list of available models
func (m *Middleware) handleListModels(w http.ResponseWriter, r *http.Request) {
	// Get capabilities from backend
	caps := m.orchestrator.Capabilities()

	// Return simple model list
	response := map[string]interface{}{
		"object": "list",
		"data": []map[string]interface{}{
			{
				"id":       "fluxibri-default",
				"object":   "model",
				"created":  time.Now().Unix(),
				"owned_by": "fluxibri",
				"capabilities": map[string]interface{}{
					"streaming":  caps.SupportsStreaming,
					"gpu":        caps.SupportsGPU,
					"vision":     caps.SupportsVision,
					"functions":  caps.SupportsFunctions,
					"embeddings": caps.SupportsEmbeddings,
				},
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleHealth returns middleware health status
func (m *Middleware) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Check orchestrator health
	err := m.orchestrator.Health(ctx)

	if err != nil {
		errorType := orchestrator.GetErrorType(err)
		response := map[string]interface{}{
			"status":     "unhealthy",
			"error":      err.Error(),
			"error_type": errorType.String(),
			"retryable":  orchestrator.IsRetryable(err),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Healthy
	response := map[string]interface{}{
		"status": "healthy",
		"uptime": time.Since(time.Now()).String(),
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleMetrics returns Prometheus-style metrics
func (m *Middleware) handleMetrics(w http.ResponseWriter, r *http.Request) {
	metrics := m.metrics.Export()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	io.WriteString(w, metrics)
}

// ConvertOpenAIToChatRequest converts OpenAI chat completion request to Fluxibri format
func ConvertOpenAIToChatRequest(req *OpenAIChatCompletionRequest) (orchestrator.GenerateRequest, error) {
	if len(req.Messages) == 0 {
		return orchestrator.GenerateRequest{}, fmt.Errorf("messages cannot be empty")
	}

	// Extract system prompt and user messages
	var systemPrompt string
	var userMessages []string

	for _, msg := range req.Messages {
		switch msg.Role {
		case "system":
			systemPrompt = msg.Content
		case "user":
			userMessages = append(userMessages, msg.Content)
		case "assistant":
			// Include assistant messages in context (for multi-turn conversations)
			userMessages = append(userMessages, fmt.Sprintf("[Assistant said: %s]", msg.Content))
		}
	}

	// Combine user messages
	prompt := strings.Join(userMessages, "\n")

	return orchestrator.GenerateRequest{
		Prompt:       prompt,
		SystemPrompt: systemPrompt,
		MaxTokens:    req.MaxTokens,
		Temperature:  req.Temperature,
		TopP:         req.TopP,
		Stop:         req.Stop,
	}, nil
}

// ConvertToOpenAIChatResponse converts Fluxibri response to OpenAI format
func ConvertToOpenAIChatResponse(resp *orchestrator.GenerateResponse, model string) *OpenAIChatCompletionResponse {
	return &OpenAIChatCompletionResponse{
		ID:      fmt.Sprintf("chatcmpl-%d", time.Now().Unix()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
		Choices: []OpenAIChatChoice{
			{
				Index: 0,
				Message: OpenAIMessage{
					Role:    "assistant",
					Content: resp.Text,
				},
				FinishReason: resp.FinishReason,
			},
		},
		Usage: OpenAIUsage{
			PromptTokens:     resp.TokensPrompt,
			CompletionTokens: resp.TokensGenerated,
			TotalTokens:      resp.TokensPrompt + resp.TokensGenerated,
		},
	}
}
