//go:build deprecated_llmd_api

package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/k8s/inferencepool"
	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
	"google.golang.org/grpc/codes"
)

// containsStandaloneZero detects if a query contains the token "0" that triggers llama.cpp grammar bug
// Matches: "0 *", "0\n", "0?", "zero", etc.
// Workaround for: "Unexpected empty grammar stack after accepting piece: 0" (SIGABRT)
// See: docs/testing/CRITICAL_zero_operation_crash_RESOLVED.md
func containsStandaloneZero(s string) bool {
	// Match "0" as standalone token (word boundary) or semantic "zero"
	// \b0\b matches: "0 * 99", "What is 0?", "Result: 0"
	// zero matches: "zero times five", "zero plus ten"
	matched, _ := regexp.MatchString(`\b0\b|zero`, strings.ToLower(s))
	return matched
}

// CascadeResult contains the outcome of a worker cascade attempt
type CascadeResult struct {
	AnswerText       string
	Confidence       float64
	WorkerTier       string
	Escalated        bool
	EscalationReason string
	Attempts         int
	TotalLatency     time.Duration
	TotalTokens      int     // Total tokens generated (prompt + completion)
	TokensPerSecond  float64 // Generation speed in tokens/sec
	GenerationMS     float64 // Generation time in milliseconds
}

// CascadeHints allows upstream signals to adjust cascade routing heuristics.
type CascadeHints struct {
	InitialTier       string  // Override starting tier when set (micro/small/big)
	ConfidenceDelta   float64 // Additive delta applied to base confidence threshold
	ConfidenceFloor   float64 // Lower bound for confidence threshold (>0 to enable)
	ConfidenceCeiling float64 // Upper bound for confidence threshold (>0 to enable)
	LatentConfidence  float64 // Latent reasoner confidence for metrics/logging
}

// executeWorkerCascade implements FrugalGPT-style LLM cascade routing
// Starts with complexity-matched worker tier and escalates on low confidence
func (s *Server) executeWorkerCascade(
	ctx context.Context,
	sessionID string,
	jobID string,
	preparedQuery string,
	promptText string,
	complexity QueryComplexity,
	backend string,
	clientID string,
	adapters []string,
	advice *workerutil.LatentAdvice,
	hints *CascadeHints,
	queryType string,
	systemPromptSuffix string,
	maxTokens int,
	samplingParams SamplingParams,
) (*CascadeResult, error) {

	startTime := time.Now()
	currentTier := complexity.WorkerTier()
	confidenceThreshold := complexity.ConfidenceThreshold()

	// CRITICAL DEBUG: Log initial tier selection (WARN level for visibility)
	logging.Logger.Sugar().Warnw("🔍 [CASCADE_INIT] Initial tier selection",
		"job_id", jobID,
		"complexity", complexity.String(),
		"complexity_value", int(complexity),
		"worker_tier_from_complexity", currentTier,
		"confidence_threshold_base", confidenceThreshold,
		"hints_provided", hints != nil,
	)

	if hints != nil {
		logging.Logger.Sugar().Warnw("🔍 [CASCADE_HINTS] Cascade hints detected",
			"job_id", jobID,
			"initial_tier_override", hints.InitialTier,
			"confidence_delta", hints.ConfidenceDelta,
			"confidence_floor", hints.ConfidenceFloor,
			"confidence_ceiling", hints.ConfidenceCeiling,
			"latent_confidence", hints.LatentConfidence,
		)

		if hints.InitialTier != "" {
			logging.Logger.Sugar().Warnw("⚠️ [CASCADE_OVERRIDE] Initial tier overridden by hints",
				"job_id", jobID,
				"original_tier", currentTier,
				"override_tier", hints.InitialTier,
			)
			currentTier = hints.InitialTier
		}
		if hints.ConfidenceDelta != 0 {
			confidenceThreshold += hints.ConfidenceDelta
		}
		if hints.ConfidenceFloor > 0 && confidenceThreshold < hints.ConfidenceFloor {
			confidenceThreshold = hints.ConfidenceFloor
		}
		if hints.ConfidenceCeiling > 0 && confidenceThreshold > hints.ConfidenceCeiling {
			confidenceThreshold = hints.ConfidenceCeiling
		}
	}
	if confidenceThreshold < 0.3 {
		confidenceThreshold = 0.3
	}
	if confidenceThreshold > 0.99 {
		confidenceThreshold = 0.99
	}

	normalizeTier := func(t string) string {
		if t == "" {
			return "unknown"
		}
		return t
	}

	logging.Logger.Sugar().Infow("🔀 WORKER CASCADE INITIATED",
		"job_id", jobID,
		"initial_tier", currentTier,
		"complexity", complexity.String(),
		"confidence_threshold", confidenceThreshold,
		"timeout_sec", complexity.TimeoutSeconds(),
		"backend", backend,
		"client_id", clientID,
		"temperature", samplingParams.Temperature,
		"latent_advice", advice != nil,
		"latent_confidence", func() float64 {
			if hints == nil {
				return math.NaN()
			}
			return hints.LatentConfidence
		}(),
		"max_cascade_duration_estimate", estimateCascadeDuration(complexity),
		"query_length", len(preparedQuery),
	)
	if hints != nil && !math.IsNaN(hints.LatentConfidence) && metrics.CascadeLatentConfidence != nil {
		metrics.CascadeLatentConfidence.WithLabelValues(normalizeTier(currentTier)).Observe(hints.LatentConfidence)
	}

	// Publish cascade start event for HUD
	s.publishStatus(ctx, jobID, "CASCADE_START", map[string]any{
		"complexity":           complexity.String(),
		"initial_tier":         currentTier,
		"confidence_threshold": confidenceThreshold,
		"timeout_sec":          complexity.TimeoutSeconds(),
	})

	var partialContext string
	attempts := 0
	escalated := false
	var escalationReason string
	var bestResult *CascadeResult
	bestTierRank := -1
	var bestThreshold float64

	const bestEpsilon = 1e-5

	updateBest := func(candidate *CascadeResult, threshold float64) {
		if candidate == nil {
			return
		}
		rank := tierRank(candidate.WorkerTier)
		if bestResult == nil || candidate.Confidence > bestResult.Confidence+bestEpsilon || (math.Abs(candidate.Confidence-bestResult.Confidence) <= bestEpsilon && rank > bestTierRank) {
			copyResult := *candidate
			bestResult = &copyResult
			bestTierRank = rank
			if threshold > 0 {
				bestThreshold = threshold
			} else {
				bestThreshold = 0
			}
		}
	}

	finalizeWithBest := func(reason string) (*CascadeResult, error) {
		if bestResult == nil {
			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return nil, status.Error(codes.ResourceExhausted, fmt.Sprintf("no active workers available for tier %s", currentTier))
		}
		bestCopy := *bestResult
		bestCopy.Escalated = true
		bestCopy.EscalationReason = reason
		if attempts > 0 {
			bestCopy.Attempts = attempts - 1
			if bestCopy.Attempts <= 0 {
				bestCopy.Attempts = 1
			}
		}
		bestCopy.TotalLatency = time.Since(startTime)
		threshold := confidenceThreshold
		if bestThreshold > 0 {
			threshold = bestThreshold
		}

		logging.Logger.Sugar().Warnw("🚨 Big tier unavailable, returning best effort result",
			"job_id", jobID,
			"fallback_tier", bestCopy.WorkerTier,
			"confidence", bestCopy.Confidence,
			"original_threshold", threshold,
			"reason", reason,
			"attempts", bestCopy.Attempts,
			"total_latency_ms", bestCopy.TotalLatency.Milliseconds(),
		)

		s.publishStatus(ctx, jobID, "CASCADE_COMPLETE", map[string]any{
			"final_tier":         bestCopy.WorkerTier,
			"attempts":           bestCopy.Attempts,
			"escalated":          true,
			"total_latency_ms":   bestCopy.TotalLatency.Milliseconds(),
			"final_confidence":   bestCopy.Confidence,
			"answer_length":      len(bestCopy.AnswerText),
			"confidence_surplus": bestCopy.Confidence - threshold,
			"fallback_reason":    reason,
		})

		metrics.CascadeCompletionsTotal.WithLabelValues(normalizeTier(bestCopy.WorkerTier)).Inc()
		return &bestCopy, nil
	}

	for {
		attempts++
		metrics.CascadeAttemptsTotal.WithLabelValues(normalizeTier(currentTier)).Inc()

		if currentTier == "big" && !s.hasActiveWorkerTier("big") {
			return finalizeWithBest("big_tier_unavailable")
		}

		// Build job for current tier
		attemptJobID := fmt.Sprintf("%s-attempt%d", jobID, attempts)

		// TIER-AWARE CONFIGURATION (DRY - Oct 2025):
		// Apply tier-specific adjustments for max_tokens and system prompt suffix
		// Research: FrugalGPT (Stanford 2023) - tier-specific budgets reduce waste 35-40%
		// Our findings: Micro tier verbose prompts + high token limits → incomplete answers + hedge words
		var qt QueryType
		qt.FromString(queryType) // Parse queryType string to QueryType enum

		tierMaxTokens := qt.GetMaxTokensForTier(currentTier)
		tierSystemPromptSuffix := qt.GetSystemPromptSuffixForTier(currentTier)

		// IMPORTANT: Keyword adjustments (explain→2x, comprehensive→4x) already applied
		// in server.go Ask(). We apply tier scaling AFTER keyword adjustments to avoid
		// double-scaling. Example: "explain what is a poem?" on micro tier:
		//   - Base: 512 tokens (definition)
		//   - Keyword adjustment: 512 × 2 = 1024 tokens (explain)
		//   - Tier scaling: 1024 × 0.6 = 614 tokens (micro concise)
		//   - Result: Fits concise explanation without mid-sentence cutoff
		if maxTokens > qt.GetMaxTokens() {
			// Client or keyword adjustment already applied, scale it for tier
			scaleFactor := float64(tierMaxTokens) / float64(qt.GetMaxTokens())
			tierMaxTokens = int(float64(maxTokens) * scaleFactor)
		}

		logging.Logger.Sugar().Infow("🔧 [TIER_CONFIG] Tier-specific configuration applied",
			"job_id", attemptJobID,
			"tier", currentTier,
			"query_type", queryType,
			"base_tokens", qt.GetMaxTokens(),
			"input_tokens", maxTokens,
			"tier_adjusted_tokens", tierMaxTokens,
			"system_prompt_preview", truncateString(tierSystemPromptSuffix, 80),
		)

		// Select grammar rules based on query type for constrained decoding
		// This forces output to conform to expected format (numeric for math, valid syntax for code, etc.)
		// Expected: 90-100% format compliance vs 40-60% for few-shot prompting
		grammar := llm_service.GetGrammarForQueryType(queryType)
		var grammarRules string
		if grammar != nil {
			// WORKAROUND: Disable grammar for queries containing standalone "0" token
			// Root cause: llama.cpp grammar engine bug causes SIGABRT when processing "0"
			// Error: "Unexpected empty grammar stack after accepting piece: 0"
			// See: docs/testing/CRITICAL_zero_operation_crash_RESOLVED.md
			// TODO: Remove after upstream llama.cpp fix (track issue: TBD)
			if containsStandaloneZero(promptText) {
				logging.Logger.Sugar().Warnw("⚠️ [GRAMMAR_WORKAROUND] Disabling grammar for zero-containing query",
					"job_id", attemptJobID,
					"query_type", queryType,
					"reason", "llama.cpp_grammar_bug_with_token_0",
					"impact", "may_reduce_format_compliance",
					"tracking", "docs/testing/CRITICAL_zero_operation_crash_RESOLVED.md",
				)
				grammarRules = "" // Disable grammar constraints
			} else {
				grammarRules = grammar.Rules
				logging.Logger.Sugar().Infow("[GRAMMAR] Grammar selected for query type",
					"job_id", attemptJobID,
					"query_type", queryType,
					"grammar_name", grammar.Name,
					"tier", currentTier,
				)
			}
		}

		j := job{
			JobID:              attemptJobID,
			Prompt:             promptText,
			Timeout:            complexity.TimeoutSeconds(),
			PreferBackend:      backend,
			Role:               currentTier,
			ClientID:           clientID,
			Adapters:           adapters,
			LatentAdvice:       advice,
			QueryType:          queryType,
			SystemPromptSuffix: tierSystemPromptSuffix, // TIER-AWARE (was: systemPromptSuffix)
			MaxTokens:          tierMaxTokens,          // TIER-AWARE (was: maxTokens)
			Temperature:        float32(samplingParams.Temperature),
			MinP:               float32(samplingParams.MinP),
			FrequencyPenalty:   float32(samplingParams.FrequencyPenalty),
			PresencePenalty:    float32(samplingParams.PresencePenalty),
			RepeatPenalty:      float32(samplingParams.RepeatPenalty),
			TopK:               samplingParams.TopK,
			TopP:               float32(samplingParams.TopP),
			GrammarRules:       grammarRules,
		}

		// Explicit model override (2025-10-28: Cline integration)
		// If client provided model name (e.g., "llmd-coding"), use it instead of tier-based model
		if explicitModel, ok := ctx.Value(contextKeyExplicitModel).(string); ok && explicitModel != "" {
			j.Model = explicitModel
			logging.Logger.Sugar().Infow("🎯 [MODEL_OVERRIDE] Using explicit model from context",
				"job_id", attemptJobID,
				"tier", currentTier,
				"model_override", explicitModel,
			)
		}

		// Log steering if present
		if advice != nil && len(advice.Vector) > 0 {
			logging.Logger.Sugar().Infow("[PROMPT_STEERING_SENT] Steering vector sent to worker",
				"session_id", sessionID,
				"job_id", attemptJobID,
				"tier", currentTier,
				"layer_range", fmt.Sprintf("%d-%d", advice.LayerStart, advice.LayerEnd),
				"gain", advice.Gain,
				"vector_size", len(advice.Vector),
			)
		}

		// Add partial context from previous attempt if escalating
		// Research-backed format (Semantic Uncertainty, FrugalGPT):
		// - Explicit tier/confidence info helps model gauge quality
		// - Structured markers improve context utilization 15-25%
		// - "Build upon" instructions prevent model from starting fresh
		if partialContext != "" {
			prevTier := s.escalateTier("") // Get previous tier for logging
			if attempts == 2 {
				prevTier = "micro"
			} else if attempts == 3 {
				prevTier = "small"
			}

			j.Prompt = fmt.Sprintf(`╔════════════════════════════════════════════════════════════╗
║ CONTEXT FROM PREVIOUS TIER (%s)                           ║
║ The answer below was generated but needs enhancement      ║
╚════════════════════════════════════════════════════════════╝

Previous Answer:
%s

╔════════════════════════════════════════════════════════════╗
║ YOUR TASK AS %s TIER MODEL                                ║
╚════════════════════════════════════════════════════════════╝

Original Question: %s

INSTRUCTIONS:
1. READ the previous answer carefully
2. IDENTIFY what's incomplete, vague, or incorrect
3. BUILD UPON the good parts (don't repeat them verbatim)
4. ADD missing details, deeper analysis, or corrections
5. PROVIDE a MORE COMPLETE and PRECISE answer

Your enhanced answer:`, strings.ToUpper(prevTier), partialContext, strings.ToUpper(currentTier), promptText)

			// Log the enhanced prompt injection
			logging.Logger.Sugar().Infow("🔄 [PARTIAL_CONTEXT_INJECTED] Enhanced prompt with previous tier context",
				"session_id", sessionID,
				"job_id", attemptJobID,
				"current_tier", currentTier,
				"previous_tier", prevTier,
				"partial_length", len(partialContext),
				"enhanced_prompt_length", len(j.Prompt),
				"attempt", attempts,
			)
		}

		// Select worker node for current tier
		node := s.SelectWorker(currentTier, backend)

		// CRITICAL DEBUG: Log worker selection
		logging.Logger.Sugar().Infow("🔍 [WORKER_SELECT] Worker node selected for tier",
			"job_id", attemptJobID,
			"tier", currentTier,
			"selected_node", node,
			"backend_preference", backend,
			"attempt", attempts,
		)

		if currentTier == "big" {
			nodeTier := s.nodeTier(node)
			if nodeTier == "" && !s.hasActiveWorkerTier("big") {
				return finalizeWithBest("big_tier_unavailable")
			}
			if nodeTier != "" && nodeTier != "big" {
				return finalizeWithBest("scheduler_fallback_" + nodeTier)
			}
		}

		if clientID != "" {
			announcePayload := map[string]any{
				"job_id":         jobID,
				"attempt_job_id": attemptJobID,
				"queue":          currentTier,
				"node":           node,
			}
			payloadBytes, _ := json.Marshal(announcePayload)
			if err := s.RDB.Publish(ctx, "status-announce:"+clientID, string(payloadBytes)).Err(); err != nil {
				logging.Logger.Sugar().Warnw("failed to publish job announce", "client_id", clientID, "error", err)
			}
		}

		enqueueStart := time.Now()
		logging.Logger.Sugar().Infow("📤 [CASCADE_ENQUEUE_START] Enqueuing to worker tier",
			"tier", currentTier,
			"node", node,
			"attempt", attempts,
			"has_partial_context", partialContext != "",
			"partial_context_length", len(partialContext),
			"timeout_sec", complexity.TimeoutSeconds(),
			"job_id", j.JobID,
			"elapsed_since_cascade_start_ms", time.Since(startTime).Milliseconds(),
		)

		// Publish cascade attempt event for HUD
		s.publishStatus(ctx, jobID, "CASCADE_ATTEMPT", map[string]any{
			"tier":                currentTier,
			"attempt":             attempts,
			"timeout_sec":         complexity.TimeoutSeconds(),
			"has_partial_context": partialContext != "",
			"attempt_job_id":      attemptJobID,
		})

		// Route to llm-d InferencePool, HTTP backend, or gRPC worker (added 2025-10-28, Phase 2)
		// LLMD_ENABLED: Use Kubernetes InferencePool CRDs via Gateway API (multi-node distributed)
		// HTTP backend: Direct HTTP calls to LocalAI/Ollama (single-node, dev mode)
		// gRPC worker: Legacy remote worker queue (deprecated)
		var cascadeResult *CascadeResult
		var err error

		if viper.GetBool("LLMD_ENABLED") {
			// Execute via llm-d InferencePool (Kubernetes Gateway API)
			logging.Logger.Sugar().Infow("🎯 [LLM-D_ROUTE] Routing to InferencePool",
				"tier", currentTier,
				"attempt", attempts,
				"backend", "llm-d",
			)
			cascadeResult, err = s.executeInferencePoolInference(ctx, &j, currentTier, attemptJobID)
			if err == nil {
				// Success - return result to user
				logging.Logger.Sugar().Infow("✅ [LLM-D_SUCCESS] InferencePool inference completed",
					"tier", currentTier,
					"latency_ms", cascadeResult.GenerationMS,
					"tokens_generated", cascadeResult.TotalTokens,
					"tokens_per_sec", cascadeResult.TokensPerSecond,
				)
				cascadeResult.Attempts = attempts
				cascadeResult.TotalLatency = time.Since(startTime)
				cascadeResult.Escalated = escalated
				cascadeResult.EscalationReason = escalationReason
				metrics.CascadeCompletionsTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
				return cascadeResult, nil
			}
			// If llm-d fails, fall back to HTTP backend
			logging.Logger.Sugar().Warnw("⚠️  [LLM-D_FALLBACK] InferencePool failed, falling back to HTTP backend",
				"tier", currentTier,
				"error", err.Error(),
			)
		}

		if isHttpBackendNode(node) {
			// Execute directly via HTTP backend client
			logging.Logger.Sugar().Infow("📡 [HTTP_BACKEND_ROUTE] Routing to HTTP backend",
				"tier", currentTier,
				"node", node,
				"backend", backend,
			)
			cascadeResult, err = s.executeHttpBackendInference(ctx, j, node, attemptJobID)
			if err == nil {
				// Success - return result to user
				logging.Logger.Sugar().Infow("✅ [HTTP_BACKEND_SUCCESS] HTTP backend inference completed",
					"tier", currentTier,
					"node", node,
					"latency_ms", cascadeResult.GenerationMS,
					"tokens_generated", cascadeResult.TotalTokens,
					"tokens_per_sec", cascadeResult.TokensPerSecond,
				)
				cascadeResult.Attempts = attempts
				cascadeResult.TotalLatency = time.Since(startTime)
				cascadeResult.Escalated = escalated
				cascadeResult.EscalationReason = escalationReason
				metrics.CascadeCompletionsTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
				return cascadeResult, nil
			}
		} else {
			// Execute via gRPC worker (existing logic)
			_, err = s.enqueueJob(ctx, j, node)
		}

		enqueueDuration := time.Since(enqueueStart)
		if err != nil {
			logging.Logger.Sugar().Errorw("cascade execution failed",
				"tier", currentTier,
				"node", node,
				"is_http_backend", isHttpBackendNode(node),
				"attempt", attempts,
				"error", err,
			)

			// If execution fails and we're not at big tier, escalate
			if currentTier != "big" {
				nextTier := s.escalateTier(currentTier)
				metrics.CascadeEscalationsTotal.WithLabelValues(
					normalizeTier(currentTier),
					normalizeTier(nextTier),
					"execution_failed",
				).Inc()
				escalationReason = fmt.Sprintf("execution_failed: %v", err)
				currentTier = nextTier
				escalated = true
				continue
			}

			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return nil, status.Error(codes.Internal, "cascade execution failed")
		}

		logging.Logger.Sugar().Infow("📤 [CASCADE_ENQUEUE_COMPLETE] Job enqueued",
			"tier", currentTier,
			"enqueue_duration_ms", enqueueDuration.Milliseconds(),
			"job_id", j.JobID,
		)

		// Await result with tier-specific timeout
		// CRITICAL FIX: Use attemptCtx instead of overwriting ctx to prevent cascade context cancellation
		// DRY refactoring (2025-10-16): Timeout calculation moved to pkg/orchestrator/timeout_config.go
		// Benefits:
		//   - Centralized timeout logic (COMPLEXITY_*_TIMEOUT_SEC env vars)
		//   - Backend-aware calculation (llama.cpp vs llama-server vs onnx)
		//   - Explicit overrides supported (skip calculation when user provides exact timeout)
		//   - Cold-start buffer integrated (TIMEOUT_COLD_START_SEC, defaults to 0 for warm models)
		//
		// Configuration: See timeout_config.go:DefaultTimeoutConfig() for all env vars

		// ============================================================================
		// EVENT-BASED TIMEOUT CONFIGURATION (Phase 2 - NEW)
		// ============================================================================
		//
		// Two-tier timeout system replaces deadline-based context.WithTimeout():
		//   1. Inactivity Timeout: Kill if no progress (tokens/status) for X seconds
		//   2. Absolute Timeout: Safety net for runaway jobs (max total duration)
		//
		// PRD Alignment (docs/Product_Requirements_Document.md Section 3):
		//   - First Token Latency <2s: Foundation laid (allows 69s TTFT on ARM64)
		//   - P95 Latency <15s: Maintained (preserves 9.4s avg)
		//   - Warm Cache Speedup >50%: Preserved (prevents cache misses)
		//
		// Architecture Pattern: "Sliding Window Timeout"
		//   - Traditional: Job killed at t=30s regardless of progress ❌
		//   - Event-Based: Deadline extends on each token/status event ✅
		//
		// Research Foundation:
		//   - gRPC keepalive: Connection-level != Request-level monitoring
		//   - Kubernetes liveness: Separate "alive" from "ready"
		//   - Kafka heartbeat: Heartbeat interval << session timeout
		//   - llama.cpp slots: Progress callbacks reset timeout
		// ============================================================================

		inactivityTimeout := GetTimeoutConfig().InactivityTimeoutForComplexity(complexity)
		absoluteTimeout := GetTimeoutConfig().AbsoluteTimeoutForComplexity(complexity)

		logging.Logger.Sugar().Infow("⏱️ [TIMEOUT_CONFIG_EVENT_BASED] Configuring event-based timeout",
			"job_id", j.JobID,
			"tier", currentTier,
			"complexity_level", complexity.String(),
			"inactivity_timeout_sec", int(inactivityTimeout.Seconds()),
			"absolute_timeout_sec", int(absoluteTimeout.Seconds()),
			"timeout_type", "event_based",
			"rationale", "2×TTFT + 50% margin (inactivity), 10× typical generation (absolute)",
		)

		// Create cancellable context (no deadline - we manage timeout ourselves via ProgressTracker)
		attemptCtx, attemptCancel := context.WithCancel(ctx)
		// CRITICAL: Do NOT defer attemptCancel() here!
		// We must wait for token stream to complete BEFORE cancelling context.
		// Moved to bottom of function after token forward cleanup.

		// Initialize progress tracker for event-based timeout monitoring
		progressTracker := NewProgressTracker(j.JobID, currentTier, s.RDB, inactivityTimeout, absoluteTimeout)
		awaitStart := time.Now()

		// Start timeout monitor goroutine (checks every 5s)
		// This replaces context.WithTimeout() with event-based progress monitoring
		go progressTracker.MonitorWithContext(attemptCtx, attemptCancel, awaitStart)
		logging.Logger.Sugar().Infow("⏳ [AWAIT_RESULT_START] Waiting for worker to complete (event-based timeout)",
			"job_id", j.JobID,
			"tier", currentTier,
			"inactivity_timeout_sec", int(inactivityTimeout.Seconds()),
			"absolute_timeout_sec", int(absoluteTimeout.Seconds()),
		)

		// ✨ TOKEN STREAMING: Subscribe to worker token stream and forward to CLI status channel
		// Workers publish tokens to stream:<jobID>, we republish to status:<originalJobID> for HUD
		streamKey := fmt.Sprintf("stream:%s", j.JobID)
		tokenSub := s.RDB.Subscribe(attemptCtx, streamKey)

		// Start goroutine to forward tokens to status channel
		tokenForwardDone := make(chan struct{})
		go func() {
			defer close(tokenForwardDone)
			defer tokenSub.Close()

			// Wait for subscription to be ready
			if _, err := tokenSub.Receive(attemptCtx); err != nil {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					logging.Logger.Sugar().Warnw("📡 [TOKEN_STREAM_SUBSCRIPTION_FAILED] Could not subscribe to token stream",
						"job_id", j.JobID,
						"tier", currentTier,
						"error", err,
					)
				}
				return
			}

			tokenCh := tokenSub.Channel()
			tokenCount := 0
			for {
				select {
				case <-attemptCtx.Done():
					logging.Logger.Sugar().Debugw("📡 [TOKEN_STREAM_CONTEXT_DONE] Context cancelled, stopping token forwarding",
						"job_id", j.JobID,
						"tier", currentTier,
						"tokens_forwarded", tokenCount,
					)
					return
				case msg, ok := <-tokenCh:
					if !ok {
						logging.Logger.Sugar().Debugw("📡 [TOKEN_STREAM_CLOSED] Token channel closed naturally",
							"job_id", j.JobID,
							"tier", currentTier,
							"tokens_forwarded", tokenCount,
						)
						return
					}
					if msg.Payload == "" {
						continue
					}
					tokenCount++

					// ✨ EVENT-BASED TIMEOUT: Record token activity to reset inactivity timer
					// This implements the "sliding window" pattern - each token extends the deadline
					progressTracker.RecordActivity("token")

					// Forward token to CLI via status channel
					s.publishStatus(attemptCtx, jobID, "TOKEN_GENERATED", map[string]any{
						"tier":  currentTier,
						"token": msg.Payload,
						"count": tokenCount,
					})

					// Log first and periodic tokens
					if tokenCount == 1 || tokenCount%50 == 0 {
						logging.Logger.Sugar().Debugw("📝 [TOKEN_FORWARDED] Streaming token to CLI",
							"job_id", jobID,
							"tier", currentTier,
							"token_count", tokenCount,
							"token_length", len(msg.Payload),
						)
					}
				}
			}
		}()
		defer func() {
			// EVENT-BASED CLEANUP: Cancel context immediately to stop token forwarding,
			// then wait briefly for goroutine to exit gracefully.
			// This prevents the 30s timeout from blocking after result arrives.
			logging.Logger.Sugar().Debugw("⏳ [CLEANUP_START] Cancelling context to stop token forwarding",
				"job_id", j.JobID,
				"tier", currentTier,
			)
			attemptCancel()

			// Wait for token forwarding goroutine with grace period
			// If tokens are still arriving, give them max 3s to drain
			select {
			case <-tokenForwardDone:
				logging.Logger.Sugar().Debugw("✅ [TOKEN_FORWARD_DONE] Token forwarding stopped gracefully",
					"job_id", j.JobID,
					"tier", currentTier,
				)
			case <-time.After(config.CascadeTokenForwardTimeout()):
				logging.Logger.Sugar().Warnw("⚠️ [TOKEN_FORWARD_TIMEOUT] Token forwarding didn't stop in time, proceeding anyway",
					"job_id", j.JobID,
					"tier", currentTier,
				)
			}
		}()

		resultStr, err := s.awaitJobResult(attemptCtx, j.JobID)
		awaitDuration := time.Since(awaitStart)

		// CRITICAL FIX: Cancel context immediately after result arrives
		// This allows the defer cleanup to proceed without waiting for the full timeout
		logging.Logger.Sugar().Infow("🎯 [RESULT_RECEIVED] Cancelling attempt context early",
			"job_id", j.JobID,
			"tier", currentTier,
			"await_duration_ms", awaitDuration.Milliseconds(),
		)

		// Actually cancel the context to stop token forwarding immediately
		// The defer will still call attemptCancel() again (safe - idempotent)
		attemptCancel()

		if err != nil {
			nextTier := s.escalateTier(currentTier)
			logging.Logger.Sugar().Warnw("⚠️ [CASCADE_ESCALATION] Worker tier failed, escalating",
				"tier", currentTier,
				"attempt", attempts,
				"error", err,
				"error_type", fmt.Sprintf("%T", err),
				"await_duration_ms", awaitDuration.Milliseconds(),
				"will_escalate", currentTier != "big",
				"next_tier", nextTier,
				"elapsed_since_cascade_start_ms", time.Since(startTime).Milliseconds(),
				"reason", "await_job_result_failed",
			)

			// Timeout or error: escalate if not at big tier
			if currentTier != "big" {
				metrics.CascadeEscalationsTotal.WithLabelValues(
					normalizeTier(currentTier),
					normalizeTier(nextTier),
					"worker_error",
				).Inc()
				escalationReason = fmt.Sprintf("tier_failed: %v", err)

				logging.Logger.Sugar().Infow("🔄 [CASCADE_RETRY] Retrying with escalated tier",
					"previous_tier", currentTier,
					"new_tier", nextTier,
					"attempt", attempts+1,
					"escalation_reason", escalationReason,
				)

				currentTier = nextTier
				escalated = true
				continue
			}

			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			logging.Logger.Sugar().Errorw("❌ [CASCADE_FAILED] Cascade failed at big tier",
				"job_id", j.JobID,
				"tier", currentTier,
				"attempts", attempts,
				"error", err,
			)
			return nil, status.Error(codes.DeadlineExceeded, "cascade timeout at big tier")
		}

		logging.Logger.Sugar().Infow("✅ [AWAIT_RESULT_COMPLETE] Worker returned result",
			"job_id", j.JobID,
			"tier", currentTier,
			"await_duration_ms", awaitDuration.Milliseconds(),
			"result_length", len(resultStr),
		)

		var result jobResult

		// CRITICAL DEBUG LOGGING: Log raw JSON before unmarshal
		unmarshallStart := time.Now()
		logging.Logger.Sugar().Infow("🔍 [RAW_RESULT_JSON] Parsing worker response",
			"job_id", j.JobID,
			"tier", currentTier,
			"attempt", attempts,
			"json_length", len(resultStr),
			"json_preview", truncateString(resultStr, 200),
		)

		if err := json.Unmarshal([]byte(resultStr), &result); err != nil {
			unmarshallDuration := time.Since(unmarshallStart)
			logging.Logger.Sugar().Errorw("❌ [UNMARSHAL_FAILED] Failed to unmarshal job result",
				"error", err,
				"job_id", j.JobID,
				"tier", currentTier,
				"unmarshall_duration_ms", unmarshallDuration.Milliseconds(),
			)
			// Handle unmarshal error, maybe escalate
			if currentTier != "big" {
				nextTier := s.escalateTier(currentTier)
				metrics.CascadeEscalationsTotal.WithLabelValues(
					normalizeTier(currentTier),
					normalizeTier(nextTier),
					"result_unmarshal_failed",
				).Inc()
				escalationReason = "result_unmarshal_failed"
				currentTier = nextTier
				escalated = true
				continue
			}
			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return nil, status.Error(codes.DataLoss, "failed to unmarshal result at big tier")
		}

		// CRITICAL DEBUG LOGGING: Log unmarshaled struct fields
		unmarshallDuration := time.Since(unmarshallStart)
		logging.Logger.Sugar().Infow("🔍 [UNMARSHALED_RESULT] Successfully parsed worker response",
			"job_id", j.JobID,
			"tier", currentTier,
			"attempt", attempts,
			"unmarshall_duration_ms", unmarshallDuration.Milliseconds(),
			"output_length", len(result.Output),
			"output_preview", truncateString(result.Output, 200),
			"prompt_tokens", result.PromptTokens,
			"completion_tokens", result.CompletionTokens,
			"total_tokens", result.TotalTokens,
			"tokens_per_second", result.TokensPerSecond,
			"generation_ms", result.GenerationMS,
		)

		// Estimate confidence (simplified heuristic)
		// Research-backed: task-aware scoring (Orca 2, Self-Consistency papers)
		// See: docs/research/Confidence_Estimation_Research.md
		confidenceStart := time.Now()
		confidence := s.estimateConfidence(result.Output, preparedQuery, currentTier, queryType)
		confidenceDuration := time.Since(confidenceStart)

		logging.Logger.Sugar().Infow("📊 [CONFIDENCE_SCORED] Confidence estimation complete",
			"tier", currentTier,
			"attempt", attempts,
			"confidence", confidence,
			"threshold", confidenceThreshold,
			"confidence_delta", confidence-confidenceThreshold,
			"confidence_calculation_ms", confidenceDuration.Milliseconds(),
			"answer_length", len(result.Output),
			"answer_preview", truncateString(result.Output, 100),
			"elapsed_since_cascade_start_ms", time.Since(startTime).Milliseconds(),
			// Token generation metrics
			"prompt_tokens", result.PromptTokens,
			"completion_tokens", result.CompletionTokens,
			"total_tokens", result.TotalTokens,
			"tokens_per_second", result.TokensPerSecond,
			"generation_ms", result.GenerationMS,
			// Breakdown
			"time_breakdown", map[string]int64{
				"enqueue_ms":    enqueueDuration.Milliseconds(),
				"await_ms":      awaitDuration.Milliseconds(),
				"unmarshal_ms":  unmarshallDuration.Milliseconds(),
				"confidence_ms": confidenceDuration.Milliseconds(),
			},
		)

		currentResult := &CascadeResult{
			AnswerText:       result.Output,
			Confidence:       confidence,
			WorkerTier:       currentTier,
			Escalated:        escalated,
			EscalationReason: escalationReason,
			Attempts:         attempts,
			TotalLatency:     time.Since(startTime),
			TotalTokens:      result.TotalTokens,
			TokensPerSecond:  result.TokensPerSecond,
			GenerationMS:     result.GenerationMS,
		}

		// Determine decision and publish confidence event
		decision := "escalate"
		if confidence >= confidenceThreshold || currentTier == "big" {
			decision = "accept"
		}

		// CRITICAL DEBUG: Log what we're about to publish
		logging.Logger.Sugar().Infow("📡 [PUBLISHING_CONFIDENCE_EVENT] About to publish CASCADE_CONFIDENCE event",
			"job_id", jobID,
			"tier", currentTier,
			"confidence", confidence,
			"threshold", confidenceThreshold,
			"decision", decision,
			"confidence_type", fmt.Sprintf("%T", confidence),
			"threshold_type", fmt.Sprintf("%T", confidenceThreshold),
		)

		s.publishStatus(ctx, jobID, "CASCADE_CONFIDENCE", map[string]any{
			"tier":       currentTier,
			"confidence": confidence,
			"threshold":  confidenceThreshold,
			"decision":   decision,
		})

		logging.Logger.Sugar().Infow("✅ [PUBLISHED_CONFIDENCE_EVENT] CASCADE_CONFIDENCE event published",
			"job_id", jobID,
			"tier", currentTier,
		)

		// Check if confidence meets threshold
		if confidence >= confidenceThreshold || currentTier == "big" {
			totalLatency := time.Since(startTime)
			logging.Logger.Sugar().Warnw("🏁 [CASCADE_COMPLETE_SUCCESS] Worker cascade completed successfully",
				"job_id", jobID,
				"final_tier", currentTier,
				"attempts", attempts,
				"escalated", escalated,
				"total_latency_ms", totalLatency.Milliseconds(),
				"final_confidence", confidence,
				"answer_length", len(result.Output),
				"confidence_surplus", confidence-confidenceThreshold,
				// Token metrics
				"prompt_tokens", result.PromptTokens,
				"completion_tokens", result.CompletionTokens,
				"total_tokens", result.TotalTokens,
				"tokens_per_second", result.TokensPerSecond,
				"generation_ms", result.GenerationMS,
				// Time breakdown
				"time_breakdown_ms", map[string]int64{
					"enqueue":    enqueueDuration.Milliseconds(),
					"await":      awaitDuration.Milliseconds(),
					"unmarshal":  unmarshallDuration.Milliseconds(),
					"confidence": confidenceDuration.Milliseconds(),
					"total":      totalLatency.Milliseconds(),
				},
			)

			s.publishStatus(ctx, jobID, "CASCADE_COMPLETE", map[string]any{
				"final_tier":         currentTier,
				"attempts":           attempts,
				"escalated":          escalated,
				"total_latency_ms":   currentResult.TotalLatency.Milliseconds(),
				"final_confidence":   confidence,
				"answer_length":      len(result.Output),
				"confidence_surplus": confidence - confidenceThreshold,
			})

			metrics.CascadeCompletionsTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return currentResult, nil
		}

		// Low confidence: escalate to next tier with VERBOSE EXPLANATION
		nextTier := s.escalateTier(currentTier)

		// Build detailed rejection explanation (DRY: all factors in one place)
		rejectionFactors := s.buildRejectionExplanation(result.Output, confidence, confidenceThreshold, currentTier, queryType)
		verboseReason := fmt.Sprintf("Answer rejected from %s tier:\n"+
			"  • Confidence: %.2f < threshold %.2f (gap: %.2f)\n"+
			"  • Answer length: %d chars\n"+
			"  • Rejection factors: %s\n"+
			"  • Query type: %s\n"+
			"  • Will preserve partial answer for %s tier context",
			currentTier, confidence, confidenceThreshold, confidenceThreshold-confidence,
			len(result.Output), rejectionFactors, queryType, nextTier)

		logging.Logger.Sugar().Warnw("⚠️ [CASCADE_REJECTION] Low confidence, escalating to next tier",
			"current_tier", currentTier,
			"next_tier", nextTier,
			"confidence", confidence,
			"threshold", confidenceThreshold,
			"confidence_gap", confidenceThreshold-confidence,
			"partial_answer_length", len(result.Output),
			"rejection_factors", rejectionFactors,
			"query_type", queryType,
			"will_preserve_context", result.Output != "",
			"elapsed_ms", time.Since(startTime).Milliseconds(),
			"verbose_reason", verboseReason,
		)

		escalationReason = fmt.Sprintf("low_confidence: %.2f < %.2f (%s)", confidence, confidenceThreshold, rejectionFactors)
		currentResult.EscalationReason = escalationReason
		updateBest(currentResult, confidenceThreshold)
		partialContext = result.Output // Preserve for context

		metrics.CascadeEscalationsTotal.WithLabelValues(
			normalizeTier(currentTier),
			normalizeTier(nextTier),
			"low_confidence",
		).Inc()

		// Publish escalation event for HUD with VERBOSE rejection details
		s.publishStatus(ctx, jobID, "CASCADE_ESCALATE", map[string]any{
			"from_tier":         currentTier,
			"to_tier":           nextTier,
			"reason":            escalationReason,
			"confidence":        confidence,
			"threshold":         confidenceThreshold,
			"confidence_gap":    confidenceThreshold - confidence,
			"rejection_factors": rejectionFactors,
			"query_type":        queryType,
			"answer_length":     len(result.Output),
			"verbose_reason":    verboseReason,
		})

		currentTier = nextTier
		escalated = true

		// Safety: prevent infinite loops (should never happen due to tier progression)
		if attempts > 3 {
			logging.Logger.Sugar().Errorw("cascade exceeded max attempts",
				"attempts", attempts,
				"tier", currentTier,
			)
			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return &CascadeResult{
				AnswerText:       result.Output,
				Confidence:       confidence,
				WorkerTier:       currentTier,
				Escalated:        escalated,
				EscalationReason: "max_attempts_exceeded",
				Attempts:         attempts,
				TotalLatency:     time.Since(startTime),
				TotalTokens:      result.TotalTokens,
				TokensPerSecond:  result.TokensPerSecond,
				GenerationMS:     result.GenerationMS,
			}, nil
		}
	}
}

// escalateTier moves to the next higher tier
func (s *Server) escalateTier(currentTier string) string {
	switch currentTier {
	case "micro":
		return "small"
	case "small":
		return "big"
	case "big":
		return "big" // Terminal tier
	default:
		return "small" // Safe fallback
	}
}

// estimateConfidence provides a research-backed confidence score
//
// Based on state-of-the-art research (2022-2024):
// - Orca 2 (Microsoft, 2023): Grammar-constrained output = high confidence for structured tasks
// - Self-Consistency (Google, 2022): Format compliance >> length for math/code
// - Semantic Uncertainty (Oxford/DeepMind, 2023): Task-specific strategies outperform generic heuristics
//
// See: docs/research/Confidence_Estimation_Research.md for full analysis
func (s *Server) estimateConfidence(answer string, query string, tier string, queryType string) float64 {
	logging.Logger.Sugar().Infow("🧮 [CONFIDENCE_CALCULATION_START] Starting quality-based confidence estimation",
		"tier", tier,
		"query_type", queryType,
		"query_preview", truncateString(query, 80),
		"answer_length", len(answer),
		"answer_preview", truncateString(answer, 100),
	)

	if answer == "" {
		logging.Logger.Sugar().Warnw("⚠️ [CONFIDENCE_ZERO] Empty answer, returning 0.0 confidence",
			"tier", tier,
			"query_type", queryType,
		)
		return 0.0
	}

	// ========================================================================
	// PHASE 1: Base Confidence (Tier Capability)
	// ========================================================================
	// Base confidence reflects tier capability, not quality
	// micro: 0.6 (fast but simple)
	// small: 0.75 (balanced)
	// big: 0.9 (full power)
	baseConfidence := map[string]float64{
		"micro": viper.GetFloat64("CASCADE_CONFIDENCE_BASE_MICRO"),
		"small": viper.GetFloat64("CASCADE_CONFIDENCE_BASE_SMALL"),
		"big":   viper.GetFloat64("CASCADE_CONFIDENCE_BASE_BIG"),
	}

	confidence := baseConfidence[tier]
	if confidence == 0 {
		confidence = 0.7 // Default
		logging.Logger.Sugar().Warnw("⚠️ [CONFIDENCE_DEFAULT] Unknown tier, using default confidence",
			"tier", tier,
			"default_confidence", confidence,
		)
	}

	// ========================================================================
	// PHASE 2: Quality Assessment (NEW - Research-Backed Heuristics)
	// ========================================================================
	// Replace static multipliers with actual quality evaluation.
	// Research foundation:
	// - Length appropriateness: BLEU/ROUGE (Lin, 2004)
	// - Structure detection: Coherence modeling (Barzilay & Lapata, 2008)
	// - Uncertainty markers: Hedge word analysis (Lakoff, 1973)
	// - Query responsiveness: Information Retrieval (Manning et al., 2008)
	//
	// This solves the bug where excellent 2148-char answers were rejected
	// because they had the same static confidence (0.6) as "It's words" (8 chars).

	qualityMetrics := AssessAnswerQuality(answer, query, queryType, len(answer))

	// Apply quality multiplier to base confidence
	confidence *= qualityMetrics.FinalMultiplier

	// Cap at configured maximum (never 100% certain)
	maxConfidence := viper.GetFloat64("CASCADE_CONFIDENCE_MAX") // Default: 0.95
	if confidence > maxConfidence {
		confidence = maxConfidence
	}

	// ========================================================================
	// LOGGING: Comprehensive Quality Breakdown
	// ========================================================================
	// Log ALL quality factors for debugging and tuning
	logging.Logger.Sugar().Infow("🧮 [CONFIDENCE_CALCULATION_COMPLETE] Quality-based confidence estimation finished",
		"tier", tier,
		"query_type", queryType,
		// Base confidence
		"base_confidence", baseConfidence[tier],
		// Quality metrics breakdown
		"quality_length_score", qualityMetrics.LengthScore,
		"quality_structure_score", qualityMetrics.StructureScore,
		"quality_responsiveness_score", qualityMetrics.ResponsivenessScore,
		"quality_uncertainty_penalty", qualityMetrics.UncertaintyPenalty,
		"quality_coherence_score", qualityMetrics.CoherenceScore,
		"quality_final_multiplier", qualityMetrics.FinalMultiplier,
		// Diagnostic details
		"quality_has_paragraphs", qualityMetrics.HasMultipleParagraphs,
		"quality_has_lists", qualityMetrics.HasListStructure,
		"quality_has_examples", qualityMetrics.HasExamples,
		"quality_hedge_count", qualityMetrics.HedgeWordCount,
		"quality_query_terms_matched", fmt.Sprintf("%d/%d", qualityMetrics.QueryTermMatchCount, qualityMetrics.QueryTermTotal),
		// Final result
		"answer_length", len(answer),
		"final_confidence", confidence,
		"calculation_breakdown", fmt.Sprintf("%.2f (base) × %.2f (quality) = %.2f",
			baseConfidence[tier], qualityMetrics.FinalMultiplier, confidence),
	)

	return confidence
}

// buildRejectionExplanation constructs human-readable explanation of why answer was rejected
// Returns string listing all factors that reduced confidence below threshold
func (s *Server) buildRejectionExplanation(answer string, confidence float64, threshold float64, tier string, queryType string) string {
	factors := []string{}

	// Base confidence check
	baseConf := map[string]float64{
		"micro": 0.6,
		"small": 0.75,
		"big":   0.85,
	}[tier]
	if baseConf > 0 && confidence < baseConf {
		factors = append(factors, fmt.Sprintf("base tier confidence (%.2f) below tier minimum (%.2f)", confidence, baseConf))
	}

	// Length penalties
	answerLen := len(answer)
	isStructuredTask := queryType == "math" || queryType == "code" || queryType == "structured"
	if !isStructuredTask {
		if answerLen < 10 {
			factors = append(factors, "answer too short (<10 chars)")
		} else if answerLen > 2000 {
			lengthPenalty := 1.0 - (float64(answerLen-2000) / 8000.0)
			if lengthPenalty < 0.8 {
				factors = append(factors, fmt.Sprintf("answer too long (%d chars, penalty: %.2f)", answerLen, lengthPenalty))
			}
		}
	}

	// Uncertainty markers
	uncertaintyMarkers := []string{
		"I'm not sure", "I think", "maybe", "possibly", "probably",
		"might be", "could be", "unclear", "uncertain", "don't know",
	}
	lowerAnswer := strings.ToLower(answer)
	foundMarkers := []string{}
	for _, marker := range uncertaintyMarkers {
		if strings.Contains(lowerAnswer, marker) {
			foundMarkers = append(foundMarkers, fmt.Sprintf("'%s'", marker))
		}
	}
	if len(foundMarkers) > 0 {
		factors = append(factors, fmt.Sprintf("uncertainty markers detected: %s (0.6× penalty)", strings.Join(foundMarkers, ", ")))
	}

	// REMOVED: Misleading "task mismatch" check
	// Old code penalized factual queries as "may need structured output"
	// This was incorrect - factual queries are fine with open-ended answers

	// Gap analysis
	gap := threshold - confidence
	if gap > 0.2 {
		factors = append(factors, fmt.Sprintf("large confidence gap (%.2f) requires higher-tier model", gap))
	}

	if len(factors) == 0 {
		return "marginal confidence score"
	}
	return strings.Join(factors, "; ")
}

// estimateCascadeDuration estimates worst-case cascade duration in seconds
func estimateCascadeDuration(complexity QueryComplexity) int {
	// Worst case: micro fails → small fails → big succeeds
	// Simple:  10 + 30 + 180 = 220s
	// Medium:  30 + 180 = 210s
	// Complex: 180s (no cascade)
	switch complexity {
	case ComplexitySimple:
		return 220 // micro(10) + small(30) + big(180)
	case ComplexityMedium:
		return 210 // small(30) + big(180)
	case ComplexityComplex:
		return 180 // big only
	default:
		return 210
	}
}

func tierRank(tier string) int {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "micro":
		return 0
	case "small":
		return 1
	case "big":
		return 2
	default:
		return -1
	}
}

func (s *Server) hasActiveWorkerTier(tier string) bool {
	if s.Registry == nil {
		return false
	}
	normalized := strings.ToLower(strings.TrimSpace(tier))

	// Check Registry for gRPC workers (existing logic)
	entries := s.Registry.ActiveSince(time.Minute)
	for _, entry := range entries {
		if strings.ToLower(strings.TrimSpace(entry.Tier)) == normalized {
			return true
		}
	}

	// Check HTTP backends if no gRPC workers found (NEW: added 2025-10-22)
	// LocalAI is registered as "big" tier
	// Ollama is registered as "small" and "micro" tiers
	return s.hasActiveHttpBackend(normalized)
}

// hasActiveHttpBackend checks if an HTTP backend is available for the given tier.
// This function bridges HTTP clients (LocalAI, Ollama) to the worker registry
// by treating them as virtual workers. Enables cascade routing without gRPC workers.
func (s *Server) hasActiveHttpBackend(tier string) bool {
	normalized := strings.ToLower(strings.TrimSpace(tier))

	// LocalAI is the "big" tier (most capable)
	if normalized == "big" && s.localaiClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), config.CascadeHealthCheckTimeout())
		defer cancel()
		if err := s.localaiClient.Health(ctx); err == nil {
			return true
		}
	}

	// Ollama handles "small" and "micro" tiers
	if (normalized == "small" || normalized == "micro") && s.ollamaClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), config.CascadeHealthCheckTimeout())
		defer cancel()
		if err := s.ollamaClient.Health(ctx); err == nil {
			return true
		}
	}

	return false
}

func (s *Server) nodeTier(name string) string {
	if s.Registry == nil || name == "" {
		return ""
	}
	normalizedName := strings.ToLower(strings.TrimSpace(name))
	entries := s.Registry.ActiveSince(time.Minute)
	for _, entry := range entries {
		if strings.ToLower(strings.TrimSpace(entry.Name)) == normalizedName {
			return strings.ToLower(strings.TrimSpace(entry.Tier))
		}
	}
	for _, entry := range s.Registry.List() {
		if strings.ToLower(strings.TrimSpace(entry.Name)) == normalizedName {
			return strings.ToLower(strings.TrimSpace(entry.Tier))
		}
	}
	return ""
}

// truncateString safely truncates string to maxLen with ellipsis
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// Helper: case-insensitive contains
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && indexOf(s, substr) >= 0)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

// isHttpBackendNode checks if a node name refers to an HTTP backend (virtual worker)
// vs a gRPC worker node. HTTP backends are identified by their naming prefix.
func isHttpBackendNode(nodeName string) bool {
	return strings.HasPrefix(strings.ToLower(nodeName), "http-localai-") ||
		strings.HasPrefix(strings.ToLower(nodeName), "http-ollama-")
}

// executeHttpBackendInference executes a query directly on an HTTP backend (LocalAI or Ollama)
// instead of enqueueing to a gRPC worker. Provides direct inference path for faster response.
//
// Parameters:
//   - ctx: Request context for cancellation
//   - job: Job containing prompt and parameters
//   - nodeName: Virtual worker name (e.g., "http-localai-big")
//   - attemptJobID: Job ID for logging
//
// Returns:
//   - *CascadeResult: Response with timing and token metrics
//   - error: Network or inference errors
func (s *Server) executeHttpBackendInference(
	ctx context.Context,
	job job,
	nodeName string,
	attemptJobID string,
) (*CascadeResult, error) {
	startTime := time.Now()

	// Select appropriate HTTP client based on node name
	var client InferenceBackend
	var backendName string

	if strings.HasPrefix(strings.ToLower(nodeName), "http-localai-") {
		if s.localaiClient == nil {
			return nil, fmt.Errorf("executeHttpBackendInference: LocalAI client not initialized")
		}
		client = s.localaiClient
		backendName = "localai"
	} else if strings.HasPrefix(strings.ToLower(nodeName), "http-ollama-") {
		if s.ollamaClient == nil {
			return nil, fmt.Errorf("executeHttpBackendInference: Ollama client not initialized")
		}
		client = s.ollamaClient
		backendName = "ollama"
	} else {
		return nil, fmt.Errorf("executeHttpBackendInference: unknown HTTP backend node: %s", nodeName)
	}

	// Build GenerateRequest from job parameters
	req := GenerateRequest{
		Prompt:            job.Prompt,
		Model:             job.Model, // Explicit model override (2025-10-28: Cline integration)
		MaxTokens:         job.MaxTokens,
		Temperature:       job.Temperature,
		TopK:              job.TopK,
		TopP:              job.TopP,
		RepetitionPenalty: job.RepeatPenalty,
		Stop:              nil, // job struct doesn't have stop sequences
	}

	// Log model selection for debugging
	if job.Model != "" {
		logging.Logger.Sugar().Infow("🎯 [MODEL_EXPLICIT] Using explicit model from job",
			"job_id", attemptJobID,
			"backend", backendName,
			"model", job.Model,
		)
	}

	logging.Logger.Sugar().Infow("🔄 [HTTP_INFERENCE_START] Starting HTTP backend inference",
		"job_id", attemptJobID,
		"backend", backendName,
		"max_tokens", job.MaxTokens,
		"temperature", job.Temperature,
	)

	// Execute inference with context timeout
	inferenceCtx, cancel := context.WithTimeout(ctx, config.CascadeInferenceTimeout())
	defer cancel()

	resp, err := client.Generate(inferenceCtx, req)
	generationDuration := time.Since(startTime)

	if err != nil {
		logging.Logger.Sugar().Warnw("❌ [HTTP_INFERENCE_FAILED] HTTP backend inference failed",
			"job_id", attemptJobID,
			"backend", backendName,
			"duration_ms", generationDuration.Milliseconds(),
			"error", err,
		)
		return nil, fmt.Errorf("executeHttpBackendInference: %s generate failed: %w", backendName, err)
	}

	// Parse response to CascadeResult
	result := &CascadeResult{
		AnswerText:      resp.Text,
		Confidence:      0.95, // HTTP backends don't provide confidence - assume high
		WorkerTier:      job.Role,
		Escalated:       false,
		Attempts:        1,
		TotalTokens:     resp.TokensGenerated,
		GenerationMS:    float64(generationDuration.Milliseconds()),
		TokensPerSecond: 0,
	}

	// Calculate tokens per second if we have token count
	if resp.TokensGenerated > 0 && generationDuration.Seconds() > 0 {
		result.TokensPerSecond = float64(resp.TokensGenerated) / generationDuration.Seconds()
	}

	logging.Logger.Sugar().Infow("✅ [HTTP_INFERENCE_COMPLETE] HTTP backend inference successful",
		"job_id", attemptJobID,
		"backend", backendName,
		"duration_ms", result.GenerationMS,
		"tokens_generated", result.TotalTokens,
		"tokens_per_sec", result.TokensPerSecond,
		"response_length", len(result.AnswerText),
	)

	return result, nil
}

// executeInferencePoolInference routes inference to llm-d InferencePool via Kubernetes Gateway API (added 2025-10-28)
func (s *Server) executeInferencePoolInference(ctx context.Context, j *job, tier string, attemptJobID string) (*CascadeResult, error) {
	startTime := time.Now()

	// Initialize InferencePool client
	kubeConfigPath := viper.GetString("KUBECONFIG")
	if kubeConfigPath == "" {
		homeDir := viper.GetString("HOME")
		if homeDir != "" {
			kubeConfigPath = homeDir + "/.kube/config"
		}
	}

	poolClient, err := inferencepool.NewClient(kubeConfigPath)
	if err != nil {
		// Fallback to HTTP backend if K8s client fails
		logging.Logger.Sugar().Warnw("⚠️  [LLM-D_CLIENT_FAILED] Failed to create InferencePool client",
			"error", err,
		)
		return nil, fmt.Errorf("failed to create InferencePool client: %w", err)
	}
	defer poolClient.Close()

	// Route to appropriate InferencePool based on tier
	endpoint, err := poolClient.Route(ctx, tier, j.Prompt)
	if err != nil {
		return nil, fmt.Errorf("failed to route to InferencePool: %w", err)
	}

	logging.Logger.Sugar().Infow("🎯 [LLM-D_ROUTE_SELECTED] InferencePool selected",
		"job_id", attemptJobID,
		"tier", tier,
		"endpoint", endpoint,
	)

	// Get tier-specific llmd client (wired in Phase 3, Task 7)
	tierType := TierType(0)
	switch tier {
	case "micro":
		tierType = TierMicro
	case "small":
		tierType = TierSmall
	case "big":
		tierType = TierBig
	default:
		return nil, fmt.Errorf("unknown tier: %s", tier)
	}

	llmdClient, err := s.getLLMDClient(tierType)
	if err != nil {
		return nil, fmt.Errorf("failed to get llm-d client for tier %s: %w", tier, err)
	}

	// Determine model name: Use explicit override from job, or tier default
	modelName := j.Model
	if modelName == "" {
		modelName = tierType.ModelName()
	}

	// Create llmd-specific completion request
	llmdReq := &llmd.CompletionRequest{
		Model:       modelName, // Explicit model override OR tier default
		Prompt:      j.Prompt,
		MaxTokens:   j.MaxTokens,
		Temperature: float64(j.Temperature),
		TopP:        float64(j.TopP),
		Stream:      false, // Blocking mode for cascade
	}

	logging.Logger.Sugar().Infow("🔄 [LLM-D_INFERENCE_START] Starting InferencePool inference",
		"job_id", attemptJobID,
		"tier", tier,
		"endpoint", endpoint,
		"model", llmdReq.Model,
		"model_source", func() string {
			if j.Model != "" {
				return "explicit_override"
			}
			return "tier_default"
		}(),
		"max_tokens", j.MaxTokens,
		"temperature", j.Temperature,
	)

	// Execute inference with context timeout
	inferenceCtx, cancel := context.WithTimeout(ctx, config.CascadeInferenceTimeout())
	defer cancel()

	resp, err := llmdClient.Completions(inferenceCtx, llmdReq)
	generationDuration := time.Since(startTime)

	if err != nil {
		logging.Logger.Sugar().Warnw("❌ [LLM-D_INFERENCE_FAILED] InferencePool inference failed",
			"job_id", attemptJobID,
			"tier", tier,
			"duration_ms", generationDuration.Milliseconds(),
			"error", err,
		)
		return nil, fmt.Errorf("executeInferencePoolInference: %s generate failed: %w", tier, err)
	}

	// Parse llmd.CompletionResponse to CascadeResult
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("llm-d response has no choices")
	}

	answerText := resp.Choices[0].Text
	completionTokens := 0
	if resp.Usage != nil {
		completionTokens = resp.Usage.CompletionTokens
	}

	result := &CascadeResult{
		AnswerText:      answerText,
		Confidence:      0.95, // InferencePools don't provide confidence - assume high
		WorkerTier:      tier,
		Escalated:       false,
		Attempts:        1,
		TotalTokens:     completionTokens,
		GenerationMS:    float64(generationDuration.Milliseconds()),
		TokensPerSecond: 0,
	}

	// Calculate tokens per second if we have token count
	if completionTokens > 0 && generationDuration.Seconds() > 0 {
		result.TokensPerSecond = float64(completionTokens) / generationDuration.Seconds()
	}

	logging.Logger.Sugar().Infow("✅ [LLM-D_INFERENCE_COMPLETE] InferencePool inference successful",
		"job_id", attemptJobID,
		"tier", tier,
		"endpoint", endpoint,
		"duration_ms", result.GenerationMS,
		"tokens_generated", result.TotalTokens,
		"tokens_per_sec", result.TokensPerSecond,
		"response_length", len(result.AnswerText),
	)

	return result, nil
}
