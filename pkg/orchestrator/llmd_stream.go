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
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/proto/gen/fluxibri/llm"
	"github.com/spf13/viper"
)

// mapLLMDError maps llm-d HTTP errors to orchestrator errors (follows gRPC error model).
// Reference: https://grpc.io/docs/guides/error/ (standard error codes)
func mapLLMDError(err error) error {
	if err == nil {
		return nil
	}

	errStr := err.Error()

	// 429 Too Many Requests → ResourceExhausted (queue full, tier overloaded)
	if strings.Contains(errStr, "429") || strings.Contains(errStr, "Too Many Requests") {
		return fmt.Errorf("tier overloaded (429 rate limit): %w", err)
	}

	// 503 Service Unavailable → Unavailable (backend down, model not loaded)
	if strings.Contains(errStr, "503") || strings.Contains(errStr, "Service Unavailable") {
		return fmt.Errorf("tier unavailable (503 backend down): %w", err)
	}

	// 504 Gateway Timeout → DeadlineExceeded (request timeout)
	if strings.Contains(errStr, "504") || strings.Contains(errStr, "Gateway Timeout") {
		return fmt.Errorf("tier timeout (504 gateway timeout): %w", err)
	}

	// 500 Internal Server Error → Internal (backend error)
	if strings.Contains(errStr, "500") || strings.Contains(errStr, "Internal Server Error") {
		return fmt.Errorf("tier internal error (500 backend error): %w", err)
	}

	return err
}

// generateStreamLLMD streams LLM inference from llm-d Gateway to gRPC client.
//
// This function implements the SSE→gRPC streaming bridge.
func (s *Server) generateStreamLLMD(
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
		return fmt.Errorf("llm-d endpoint not configured for tier %s", tier.String())
	}

	logging.Logger.Sugar().Debugw("🔗 [ENDPOINT] Selected llm-d endpoint",
		"tier", tier.String(),
		"endpoint", endpoint,
	)

	// 2. Create llm-d CompletionRequest
	llmdReq := &llmd.CompletionRequest{
		Prompt:      req.GetPrompt(),
		MaxTokens:   int(req.GetMaxTokens()),
		Temperature: req.GetTemperature(),
		Stream:      true,
	}

	logging.Logger.Sugar().Debugw("📤 [REQUEST] Created llm-d completion request",
		"prompt_length", len(llmdReq.Prompt),
		"max_tokens", llmdReq.MaxTokens,
		"temperature", llmdReq.Temperature,
	)

	// 3. Create llm-d client for this tier endpoint
	tierClient := llmd.NewClient(endpoint)

	// 4. Call llm-d Gateway with streaming
	respStream, err := tierClient.CompletionsStream(ctx, llmdReq)
	if err != nil {
		mappedErr := mapLLMDError(err)
		logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] CompletionsStream failed",
			"tier", tier.String(),
			"endpoint", endpoint,
			"error", err,
			"mapped_error", mappedErr,
		)
		recordLLMDMetrics(tier, time.Since(startTime), 0, err)
		return mappedErr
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
			// Stream completed normally
			logging.Logger.Sugar().Infow("✅ [LLMD_STREAM_DONE] Stream completed",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"duration", time.Since(startTime),
				"ttft", ttftDuration,
			)
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, nil)
			return nil
		}

		if err != nil {
			// Stream error (network, timeout, etc.)
			mappedErr := mapLLMDError(err)
			logging.Logger.Sugar().Errorw("❌ [LLMD_STREAM_ERROR] Recv failed",
				"tier", tier.String(),
				"tokens_streamed", tokenCount,
				"error", err,
				"mapped_error", mappedErr,
			)
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, err)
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
			recordLLMDMetrics(tier, time.Since(startTime), tokenCount, err)
			return fmt.Errorf("send gRPC response: %w", err)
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

	// Fallback on HTTP 429 (rate limited) or 503 (service unavailable)
	var httpErr *llmd.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == 429 || httpErr.StatusCode == 503
	}

	return false
}
