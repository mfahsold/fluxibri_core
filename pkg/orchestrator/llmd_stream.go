// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides llm-d Gateway integration for distributed inference.
//
// This file implements the SSE→gRPC streaming bridge that connects Fluxibri's
// orchestrator to llm-d's distributed inference pools. It translates llm-d's
// Server-Sent Events (SSE) streaming format into Fluxibri's gRPC streaming protocol.
//
// # Architecture
//
// The streaming bridge performs the following transformations:
//
//  1. Query Complexity → Tier Selection (TierMicro/Small/Big)
//  2. Tier → llm-d Endpoint (LLMD_MICRO_ENDPOINT, etc.)
//  3. Fluxibri GenerateRequest → llm-d CompletionRequest
//  4. llm-d SSE Stream → Fluxibri gRPC GenerateStreamEvent
//  5. Progress Tracking (69s TTFT, 15s inter-token timeouts)
//  6. Error Mapping (HTTP status codes → Fluxibri errors)
//
// # Streaming Protocol
//
// llm-d Gateway uses OpenAI-compatible SSE streaming:
//
//	data: {"id":"...", "choices":[{"text":"Hello", "finish_reason":null}]}
//	data: {"id":"...", "choices":[{"text":" world", "finish_reason":null}]}
//	data: {"id":"...", "choices":[{"text":"!", "finish_reason":"stop"}]}
//	data: [DONE]
//
// This is translated to Fluxibri gRPC events:
//
//	event: "token", text: "Hello"
//	event: "token", text: " world"
//	event: "token", text: "!", finish_reason: "stop"
//	event: "done"
//
// # Timeout Strategy
//
// The bridge uses ARM64-friendly timeouts via ProgressTracker:
//
//   - TTFT (Time To First Token): 69 seconds (cold start tolerance)
//   - Inter-Token Timeout: 15 seconds (P95 latency)
//   - Total Timeout: Inherited from parent context
//
// Progress tracker extends timeouts on token events to accommodate
// variable-latency distributed inference pools.
//
// # Error Handling
//
// HTTP errors from llm-d Gateway are mapped to Fluxibri errors:
//
//   - 429 Too Many Requests → "rate limited (tier overloaded)" → triggers cascade fallback
//   - 503 Service Unavailable → "service unavailable (InferencePool down)" → retry
//   - 502 Bad Gateway → "gateway error (vLLM pod crash?)" → retry
//   - 404 Not Found → "model not found (check tier config)" → fatal
//   - 400 Bad Request → "invalid request (check prompt/parameters)" → fatal
//
// # Metrics
//
// The bridge records Prometheus metrics for observability:
//
//   - llmd_stream_latency_seconds{tier} - End-to-end streaming latency
//   - llmd_stream_tokens_total{tier} - Total tokens streamed
//   - llmd_stream_errors_total{tier,status_code} - HTTP errors by tier
//   - llmd_tier_usage_total{tier} - Tier selection frequency
//
// # Configuration
//
// Environment variables (Viper-backed):
//
//   - LLMD_GATEWAY_HOST - Gateway hostname (default: fluxibri-gateway.fluxibri.svc.cluster.local)
//   - LLMD_GATEWAY_PORT - Gateway port (default: 8000)
//   - LLMD_MICRO_ENDPOINT - Micro tier endpoint (TinyLlama 1.1B)
//   - LLMD_SMALL_ENDPOINT - Small tier endpoint (Phi-3.5-mini 8B)
//   - LLMD_BIG_ENDPOINT - Big tier endpoint (Mistral-7B)
//
// # Example Usage
//
//	// Called internally by GenerateStream() after tier selection
//	tier := TierMicro
//	err := s.generateStreamLLMD(ctx, tier, req, stream)
//	if shouldFallback(err) && tier != TierBig {
//	    // Cascade to next tier on rate limiting or overload
//	    err = s.generateStreamLLMD(ctx, tier.NextUp(), req, stream)
//	}

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

// generateStreamLLMD streams LLM inference from llm-d Gateway to gRPC client.
//
// This function implements the SSE→gRPC streaming bridge that translates
// llm-d's Server-Sent Events format into Fluxibri's gRPC protocol.
//
// Parameters:
//   - ctx: Request context with cancellation and deadline
//   - tier: Worker tier (TierMicro/Small/Big) for endpoint selection
//   - req: Fluxibri GenerateRequest with prompt, options, energy signals
//   - stream: gRPC bidirectional stream for sending events to client
//
// Returns:
//   - error: Mapped HTTP error (via MapLLMDError) or streaming error
//
// Behavior:
//  1. Get llm-d endpoint for tier (LLMD_MICRO_ENDPOINT, etc.)
//  2. Create llm-d CompletionRequest from Fluxibri GenerateRequest
//  3. Call llm-d Gateway CompletionsStream() with SSE streaming
//  4. Setup ProgressTracker (69s TTFT, 15s inter-token timeout)
//  5. Stream SSE chunks → gRPC GenerateStreamEvent
//  6. Record metrics (latency, token count, tier usage)
//  7. Handle errors (context cancellation, HTTP errors, stream errors)
//
// Timeout Strategy:
//   - TTFT: 69 seconds (ARM64 cold start tolerance)
//   - Inter-token: 15 seconds (P95 latency, sliding window)
//   - Context deadline: Inherited from parent context
//
// Error Mapping:
//   - 429 Too Many Requests → triggers cascade fallback
//   - 503 Service Unavailable → retry
//   - 502 Bad Gateway → retry
//   - 404 Not Found → fatal (bad tier config)
//   - 400 Bad Request → fatal (invalid prompt/parameters)
//
// Example:
//
//	tier := TierMicro
//	err := s.generateStreamLLMD(ctx, tier, req, stream)
//	if shouldFallback(err) && tier != TierBig {
//	    logging.Logger.Sugar().Warnw("Tier overloaded, cascading up",
//	        "tier", tier.String(),
//	        "next_tier", tier.NextUp().String(),
//	    )
//	    err = s.generateStreamLLMD(ctx, tier.NextUp(), req, stream)
//	}
func (s *Server) generateStreamLLMD(
	ctx context.Context,
	tier TierType,
	req *pb.GenerateRequest,
	stream pb.Orchestrator_GenerateStreamServer,
) error {
	// Start timing for metrics
	startTime := time.Now()
	tokenCount := 0

	logging.Logger.Sugar().Infow("🌊 [LLMD_STREAM_START] Starting llm-d streaming",
		"tier", tier.String(),
		"prompt_length", len(req.Prompt),
		"max_tokens", req.Options.GetMaxTokens(),
		"temperature", req.Options.GetTemperature(),
	)

	// 1. Get llm-d endpoint for tier
	endpoint := s.getLLMDEndpoint(tier)
	if endpoint == "" {
		err := fmt.Errorf("no llm-d endpoint configured for tier %s (check LLMD_%s_ENDPOINT)", tier.String(), tier.String())
		logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] Endpoint not configured",
			"tier", tier.String(),
			"error", err,
		)
		return err
	}

	logging.Logger.Sugar().Debugw("🎯 [LLMD_ENDPOINT] Resolved endpoint",
		"tier", tier.String(),
		"endpoint", endpoint,
	)

	// 2. Create llm-d CompletionRequest
	llmdReq := &llmd.CompletionRequest{
		Model:       tier.ModelName(),
		Prompt:      req.Prompt,
		MaxTokens:   int(req.Options.GetMaxTokens()),
		Temperature: float64(req.Options.GetTemperature()),
		Stream:      true,
	}

	// Optional: Add stop sequences if provided
	if len(req.Options.GetStopSequences()) > 0 {
		llmdReq.Stop = req.Options.GetStopSequences()
	}

	logging.Logger.Sugar().Debugw("📋 [LLMD_REQUEST] Created CompletionRequest",
		"model", llmdReq.Model,
		"max_tokens", llmdReq.MaxTokens,
		"temperature", llmdReq.Temperature,
		"stop_sequences", llmdReq.Stop,
	)

	// 3. Call llm-d Gateway with streaming
	respStream, err := s.llmdClient.CompletionsStream(ctx, endpoint, llmdReq)
	if err != nil {
		mappedErr := MapLLMDError(err)
		logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] CompletionsStream failed",
			"tier", tier.String(),
			"endpoint", endpoint,
			"error", err,
			"mapped_error", mappedErr,
		)
		return mappedErr
	}
	defer respStream.Close()

	logging.Logger.Sugar().Infow("✅ [LLMD_STREAM_OPEN] SSE stream established",
		"tier", tier.String(),
		"endpoint", endpoint,
	)

	// 4. Setup ProgressTracker (69s TTFT, 15s inter-token)
	tracker := NewProgressTracker(ctx, 69*time.Second, 15*time.Second)
	defer tracker.Close()

	logging.Logger.Sugar().Debugw("⏱️ [PROGRESS_TRACKER] Initialized",
		"ttft_timeout", "69s",
		"inter_token_timeout", "15s",
	)

	// 5. Stream SSE chunks → gRPC events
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
			return ctx.Err()
		default:
		}

		// Receive next SSE chunk
		chunk, err := respStream.Recv()
		if err == io.EOF {
			// Stream completed normally
			logging.Logger.Sugar().Infow("✅ [LLMD_STREAM_DONE] Stream completed",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"duration", time.Since(startTime),
				"ttft", ttftDuration,
			)

			// Send final "done" event
			doneEvent := &pb.GenerateStreamEvent{
				Event: "done",
			}
			if err := stream.Send(doneEvent); err != nil {
				return fmt.Errorf("send done event: %w", err)
			}

			// Record metrics
			s.recordLLMDMetrics(tier, time.Since(startTime), tokenCount, nil)
			return nil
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
			s.recordLLMDMetrics(tier, time.Since(startTime), tokenCount, err)
			return mappedErr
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

		// Update progress tracker (extends timeout)
		tracker.RecordTokenEvent()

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
		finishReason := choice.FinishReason

		tokenCount++

		logging.Logger.Sugar().Debugw("🔤 [TOKEN] Received token",
			"tier", tier.String(),
			"token_index", tokenCount,
			"text_length", len(tokenText),
			"finish_reason", finishReason,
		)

		// Create gRPC event
		event := &pb.GenerateStreamEvent{
			Event:        "token",
			Text:         tokenText,
			FinishReason: finishReason,
		}

		// Optional: Add token_id if available in chunk
		if choice.LogProbs != nil && choice.LogProbs.TokenID != 0 {
			event.TokenId = int64(choice.LogProbs.TokenID)
		}

		// Send to gRPC client
		if err := stream.Send(event); err != nil {
			logging.Logger.Sugar().Errorw("❌ [GRPC_SEND_ERROR] Failed to send event",
				"tier", tier.String(),
				"token_index", tokenCount,
				"error", err,
			)
			return fmt.Errorf("send gRPC event: %w", err)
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

	// Record final metrics
	s.recordLLMDMetrics(tier, time.Since(startTime), tokenCount, nil)

	return nil
}

// getLLMDEndpoint returns the llm-d Gateway endpoint for the given tier.
//
// Endpoints are configured via environment variables:
//   - LLMD_MICRO_ENDPOINT - TinyLlama 1.1B (CPU, low latency)
//   - LLMD_SMALL_ENDPOINT - Phi-3.5-mini 8B (balanced)
//   - LLMD_BIG_ENDPOINT - Mistral-7B (GPU, high quality)
//
// Example configuration:
//
//	LLMD_MICRO_ENDPOINT=http://fluxibri-gateway:8000/llmd/micro
//	LLMD_SMALL_ENDPOINT=http://fluxibri-gateway:8000/llmd/small
//	LLMD_BIG_ENDPOINT=http://fluxibri-gateway:8000/llmd/big
//
// Returns:
//   - string: Full HTTP URL to llm-d Gateway tier endpoint
//   - "" if tier not configured (caller should return error)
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
//
// Metrics recorded:
//   - llmd_stream_latency_seconds{tier} - End-to-end streaming latency
//   - llmd_stream_tokens_total{tier} - Total tokens streamed
//   - llmd_stream_errors_total{tier,status_code} - HTTP errors by tier
//   - llmd_tier_usage_total{tier} - Tier selection frequency
//
// Parameters:
//   - tier: Worker tier (TierMicro/Small/Big)
//   - duration: End-to-end streaming latency
//   - tokenCount: Total tokens streamed
//   - err: Error if stream failed (nil if successful)
//
// Example:
//
//	s.recordLLMDMetrics(TierMicro, 5*time.Second, 42, nil)
func (s *Server) recordLLMDMetrics(tier TierType, duration time.Duration, tokenCount int, err error) {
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
//
// Fallback is triggered on:
//   - 429 Too Many Requests (tier overloaded)
//   - 503 Service Unavailable (InferencePool down)
//
// Fallback is NOT triggered on:
//   - 400 Bad Request (fatal - invalid prompt)
//   - 404 Not Found (fatal - model missing)
//   - context.Canceled (user abort)
//
// Usage:
//
//	err := s.generateStreamLLMD(ctx, tier, req, stream)
//	if shouldFallback(err) && tier != TierBig {
//	    logging.Logger.Sugar().Warnw("Tier overloaded, cascading up",
//	        "tier", tier.String(),
//	        "next_tier", tier.NextUp().String(),
//	    )
//	    err = s.generateStreamLLMD(ctx, tier.NextUp(), req, stream)
//	}
//
// Parameters:
//   - err: Error from generateStreamLLMD()
//
// Returns:
//   - bool: true if should fallback to next tier, false otherwise
func shouldFallback(err error) bool {
	if err == nil {
		return false
	}

	// Don't fallback on context cancellation
	if errors.Is(err, context.Canceled) {
		return false
	}

	// Fallback on HTTP 429 (rate limited) or 503 (service unavailable)
	var httpErr *llmd.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == 429 || httpErr.StatusCode == 503
	}

	return false
}
