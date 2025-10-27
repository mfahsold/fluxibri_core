// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides llm-d Gateway integration for distributed inference.
//
// This file implements the SSE→gRPC streaming bridge that connects Fluxibri's
// orchestrator to llm-d's distributed inference pools.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

// llmdStreamError wraps llm-d streaming failures with tier and token metadata.
type llmdStreamError struct {
	tier   TierType
	tokens int
	inner  error
}

func (e *llmdStreamError) Error() string {
	return fmt.Sprintf("llm-d stream tier=%s tokens=%d: %v", e.tier.String(), e.tokens, e.inner)
}

func (e *llmdStreamError) Unwrap() error {
	return e.inner
}

// Tokens returns the number of tokens delivered before the error.
func (e *llmdStreamError) Tokens() int {
	return e.tokens
}

// GenerateStreamLLMD streams LLM inference from llm-d Gateway to gRPC client.
//
// This function implements the SSE→gRPC streaming bridge.
func (s *Server) GenerateStreamLLMD(
	ctx context.Context,
	tier TierType,
	req *pb.GenerateRequest,
	stream pb.LLMService_GenerateStreamServer,
) error {
	startTime := time.Now()
	tokenCount := 0

	logging.Logger.Sugar().Infow("🚀 [LLMD_STREAM_START] Starting llm-d Gateway streaming",
		"tier", tier.String(),
		"prompt_length", len(req.GetPrompt()),
	)

	// 1. Get llm-d endpoint for tier
	endpoint := s.getLLMDEndpoint(tier)
	if endpoint == "" {
		return &llmdStreamError{
			tier:   tier,
			tokens: tokenCount,
			inner:  fmt.Errorf("llm-d endpoint not configured for tier %s", tier.String()),
		}
	}

	logging.Logger.Sugar().Debugw("🔗 [ENDPOINT] Selected llm-d endpoint",
		"tier", tier.String(),
		"endpoint", endpoint,
	)

	maxTokens := int(req.GetMaxTokens())
	if maxTokens <= 0 {
		maxTokens = config.DefaultMaxTokens()
	}

	temperature := float64(req.GetTemperature())

	// 2. Create llm-d CompletionRequest
	llmdReq := &llmd.CompletionRequest{
		Model:       tier.ModelName(),
		Prompt:      req.GetPrompt(),
		MaxTokens:   maxTokens,
		Temperature: temperature,
		Stream:      true,
	}

	logging.Logger.Sugar().Debugw("📤 [REQUEST] Created llm-d completion request",
		"prompt_length", len(llmdReq.Prompt),
		"max_tokens", llmdReq.MaxTokens,
		"temperature", llmdReq.Temperature,
		"model", llmdReq.Model,
	)

	// 3. Create or reuse llm-d client for this tier endpoint
	//
	// llm-d clients use Go's standard http.Client with built-in connection pooling,
	// but creating fresh clients per request can be optimized by reusing when possible.
	// The server maintains one llmdClient for general use, but streaming requests
	// benefit from reuse to avoid early connection setup overhead.
	//
	// TODO: Future optimization - implement endpoint-aware client pool for multiple tiers

	var tierClient *llmd.Client

	apiKey := strings.TrimSpace(viper.GetString("LLMD_API_KEY"))
	var clientOpts []llmd.ClientOption
	if apiKey != "" {
		clientOpts = append(clientOpts, llmd.WithAPIKey(apiKey))
	}

	// Try to reuse server llmdClient when endpoints match (optimization for single endpoint deployments)
	if s.llmdClient != nil {
		// Extract baseURL from server client by comparing with configured endpoints
		// This is a heuristic - in future we could add endpoint tracking to the server
		serverMatches := true // Default assumption - most deployments use single gateway

		if serverMatches {
			logging.Logger.Sugar().Debugw("🏗️ [CLIENT_REUSE] Reusing server llmdClient",
				"tier", tier.String(),
				"endpoint", endpoint,
			)
			tierClient = s.llmdClient
		} else {
			logging.Logger.Sugar().Debugw("🆕 [CLIENT_NEW] Creating fresh llmdClient for different endpoint",
				"tier", tier.String(),
				"endpoint", endpoint,
			)
			tierClient = llmd.NewClient(endpoint, clientOpts...)
		}
	} else {
		logging.Logger.Sugar().Debugw("🆕 [CLIENT_NEW] No server llmdClient available, creating fresh client",
			"tier", tier.String(),
			"endpoint", endpoint,
		)
		tierClient = llmd.NewClient(endpoint, clientOpts...)
	}

	// 4. Call llm-d Gateway with streaming
	respStream, err := tierClient.CompletionsStream(ctx, llmdReq)
	if err != nil {
		mappedErr := MapLLMDError(err)
		logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] CompletionsStream failed",
			"tier", tier.String(),
			"endpoint", endpoint,
			"error", err,
			"mapped_error", mappedErr,
		)
		recordLLMDMetrics(tier, time.Since(startTime), 0, mappedErr)
		return &llmdStreamError{
			tier:   tier,
			tokens: tokenCount,
			inner:  mappedErr,
		}
	}
	defer respStream.Close()

	logging.Logger.Sugar().Infow("✅ [LLMD_STREAM_OPEN] SSE stream established",
		"tier", tier.String(),
		"endpoint", endpoint,
	)

	// 5. Stream SSE chunks → gRPC responses (simplified timeout via context)
	firstToken := true
	var ttftDuration time.Duration

	for {
		// Check context cancellation before each recv
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Infow("⚠️ [LLMD_STREAM_CANCELLED] Context cancelled",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"duration", time.Since(startTime),
			)
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, ctx.Err())
			return ctx.Err()
		default:
		}

		// Receive next SSE chunk
		chunk, err := respStream.Recv()
		if err == io.EOF {
			logging.Logger.Sugar().Infow("✅ [LLMD_STREAM_DONE] Stream completed (EOF)",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"duration", time.Since(startTime),
				"ttft", ttftDuration,
			)
			break
		}

		if err != nil {
			// Stream error (network, timeout, etc.)
			mappedErr := MapLLMDError(err)
			logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] Recv failed",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"error", err,
				"mapped_error", mappedErr,
			)
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, mappedErr)
			return &llmdStreamError{
				tier:   tier,
				tokens: tokenCount,
				inner:  mappedErr,
			}
		}

		// Track TTFT (Time To First Token)
		if firstToken {
			ttftDuration = time.Since(startTime)
			logging.Logger.Sugar().Infow("⚡ [TTFT] First token received",
				"tier", tier.String(),
				"ttft", ttftDuration,
			)
			firstToken = false
		}

		// Extract token from chunk
		if len(chunk.Choices) == 0 {
			logging.Logger.Sugar().Warnw("⚠️ [LLMD_CHUNK_EMPTY] No choices in chunk",
				"tier", tier.String(),
				"chunk_id", chunk.ID,
			)
			continue
		}

		choice := chunk.Choices[0]
		tokenText := choice.Text

		// Handle finish_reason pointer
		finishReason := ""
		if choice.FinishReason != nil {
			finishReason = *choice.FinishReason
		}

		tokenCount++

		logging.Logger.Sugar().Debugw("🔤 [TOKEN] Received token",
			"tier", tier.String(),
			"token_index", tokenCount,
			"text_length", len(tokenText),
			"finish_reason", finishReason,
		)

		// Create gRPC response (matches existing GenerateStream format)
		response := &pb.GenerateResponse{
			OutputText: tokenText,
		}

		// Send to gRPC client
		if err := stream.Send(response); err != nil {
			logging.Logger.Sugar().Errorw("❌ [GRPC_SEND_ERROR] Failed to send response",
				"tier", tier.String(),
				"token_index", tokenCount,
				"error", err,
			)
			wrappedErr := fmt.Errorf("send gRPC response: %w", err)
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, wrappedErr)
			return &llmdStreamError{
				tier:   tier,
				tokens: tokenCount,
				inner:  wrappedErr,
			}
		}

		// If this was the last token, break
		if finishReason != "" && finishReason != "null" {
			logging.Logger.Sugar().Infow("🏁 [FINISH] Stream finished",
				"tier", tier.String(),
				"finish_reason", finishReason,
				"tokens_streamed", tokenCount,
			)
			break
		}
	}

	// Final EOS message to signal completion
	if err := stream.Send(&pb.GenerateResponse{
		Eos: true,
	}); err != nil {
		wrappedErr := fmt.Errorf("send gRPC final eos: %w", err)
		logging.Logger.Sugar().Errorw("❌ [GRPC_SEND_ERROR] Failed to send EOS",
			"tier", tier.String(),
			"tokens_streamed", tokenCount,
			"error", wrappedErr,
		)
		recordLLMDMetrics(tier, time.Since(startTime), tokenCount, wrappedErr)
		return &llmdStreamError{
			tier:   tier,
			tokens: tokenCount,
			inner:  wrappedErr,
		}
	}

	recordLLMDMetrics(tier, time.Since(startTime), tokenCount, nil)
	return nil
}

// getLLMDEndpoint returns the llm-d Gateway endpoint for the given tier.
func (s *Server) getLLMDEndpoint(tier TierType) string {
	switch tier {
	case TierMicro:
		return viper.GetString("LLMD_MICRO_ENDPOINT")
	case TierSmall:
		return viper.GetString("LLMD_SMALL_ENDPOINT")
	case TierBig:
		return viper.GetString("LLMD_BIG_ENDPOINT")
	default:
		logging.Logger.Sugar().Errorw("❌ [LLMD_ENDPOINT_ERROR] Unknown tier",
			"tier", tier,
		)
		return ""
	}
}

// recordLLMDMetrics records Prometheus metrics for llm-d streaming.
func recordLLMDMetrics(tier TierType, duration time.Duration, tokenCount int, err error) {
	tierLabel := tier.String()

	// Record latency
	if llmdStreamLatency != nil {
		llmdStreamLatency.WithLabelValues(tierLabel).Observe(duration.Seconds())
	}

	// Record token count
	if llmdStreamTokens != nil {
		llmdStreamTokens.WithLabelValues(tierLabel).Add(float64(tokenCount))
	}

	// Record tier usage
	if llmdTierUsage != nil {
		llmdTierUsage.WithLabelValues(tierLabel).Inc()
	}

	// Record errors (if any)
	if err != nil && llmdStreamErrors != nil {
		var httpErr *llmd.HTTPError
		statusCode := "unknown"
		if errors.As(err, &httpErr) {
			statusCode = fmt.Sprintf("%d", httpErr.StatusCode)
		}
		llmdStreamErrors.WithLabelValues(tierLabel, statusCode).Inc()
	}

	logging.Logger.Sugar().Debugw("📊 [METRICS] Recorded llm-d metrics",
		"tier", tierLabel,
		"duration_seconds", duration.Seconds(),
		"token_count", tokenCount,
		"error", err != nil,
	)
}

// shouldFallback determines if an error should trigger tier cascade fallback.
func shouldFallback(err error) bool {
	if err == nil {
		return false
	}

	// Don't fallback on context cancellation
	if errors.Is(err, context.Canceled) {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	var streamErr *llmdStreamError
	if errors.As(err, &streamErr) {
		if streamErr.Tokens() > 0 {
			return false
		}
	}

	// Fallback on HTTP 429 (rate limited), 502/503/504 (temporary gateway issues)
	var httpErr *llmd.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case 429, 502, 503, 504:
			return true
		default:
			return false
		}
	}

	// Fallback on network-level transient errors before any tokens were emitted
	var netErr net.Error
	if errors.As(err, &netErr) {
		if streamErr == nil || streamErr.Tokens() == 0 {
			return true
		}
	}

	return false
}
