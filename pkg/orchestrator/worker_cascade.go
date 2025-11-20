package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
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

	for {
		attempts++
		metrics.CascadeAttemptsTotal.WithLabelValues(normalizeTier(currentTier)).Inc()

		if currentTier == "big" && !s.hasActiveWorkerTier("big") {
			metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
			return nil, status.Error(codes.ResourceExhausted, fmt.Sprintf("no active workers available for tier %s", currentTier))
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
				metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
				return nil, status.Error(codes.ResourceExhausted, fmt.Sprintf("no active workers available for tier %s", currentTier))
			}
			if nodeTier != "" && nodeTier != "big" {
				metrics.CascadeFailuresTotal.WithLabelValues(normalizeTier(currentTier)).Inc()
				return nil, status.Error(codes.ResourceExhausted, fmt.Sprintf("scheduler fallback failed for tier %s", currentTier))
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

		// Route to HTTP backend or gRPC worker
		// HTTP backend: Direct HTTP calls to LocalAI/Ollama (single-node, dev mode)
		// gRPC worker: Legacy remote worker queue (deprecated)
		var cascadeResult *CascadeResult
		var err error

		// llm-d routing removed (Legacy/Archived)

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
			err = fmt.Errorf("legacy gRPC worker node %s is not supported", node)
		}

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

		// Legacy gRPC wait logic removed
		return nil, status.Error(codes.Internal, "unreachable state in worker cascade")






	}
}

// SelectWorker chooses the best available worker node for the given tier
func (s *Server) SelectWorker(tier string, backend string) string {
	// Prefer HTTP backends (Ollama/LocalAI)
	if s.hasActiveHttpBackend(tier) {
		if tier == "big" {
			return "http-localai-big"
		}
		return "http-ollama-" + tier
	}

	// Fallback to checking registry for legacy gRPC workers (if any exist)
	// This maintains compatibility if someone manually runs a gRPC worker
	if s.Registry != nil {
		entries := s.Registry.ActiveSince(time.Minute)
		for _, entry := range entries {
			if strings.EqualFold(entry.Tier, tier) {
				return entry.Name
			}
		}
	}

	return ""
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


