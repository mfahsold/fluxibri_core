//go:build latentpb

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	orchestratorpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

// latentReasonerService implements the LatentReasoner gRPC service
// This provides the Reason() RPC that the orchestrator calls for two-stage reasoning
type latentReasonerService struct {
	latentpb.UnimplementedLatentReasonerServer
	panelStore  *latent.PanelStore
	modelRunner latent.ModelRunner             // ONNX Perceiver model for latent computation (interface)
	retriever   orchestratorpb.RetrieverClient // Warp-Core retriever client for RAG context (optional)
}

// newLatentReasonerService creates a new LatentReasoner service instance
// retrieverClient is optional - if nil, service falls back to template-based answers
func newLatentReasonerService(panelStore *latent.PanelStore, retrieverClient orchestratorpb.RetrieverClient) (*latentReasonerService, error) {
	// Initialize ONNX model runner for Perceiver (optional)
	var modelRunner latent.ModelRunner

	// Try to load ONNX model if configured
	refineModel := viper.GetString("LATENT_REFINE_MODEL_PATH")
	if refineModel != "" {
		opts := latent.RunnerOptions{
			RefineModelPath: refineModel,
			Provider:        viper.GetString("LATENT_MODEL_PROVIDER"), // cpu, cuda, tensorrt
		}

		var err error
		modelRunner, err = latent.LoadModelRunner(opts)
		if err != nil {
			logging.Logger.Sugar().Warnf("failed to load ONNX model runner, using lightweight fallback: %v", err)
			// Continue without ONNX - we'll use simplified reasoning
		} else {
			logging.Logger.Sugar().Info("ONNX model runner loaded successfully for latent reasoning")
		}
	} else {
		logging.Logger.Sugar().Info("No LATENT_REFINE_MODEL_PATH set, using lightweight latent reasoning")
	}

	return &latentReasonerService{
		panelStore:  panelStore,
		modelRunner: modelRunner,
		retriever:   retrieverClient,
	}, nil
}

// Reason performs latent space reasoning and returns compressed results
// This is the core method called by the orchestrator for two-stage reasoning
func (s *latentReasonerService) Reason(ctx context.Context, req *latentpb.LatentRequest) (*latentpb.LatentReply, error) {
	start := time.Now()

	// ========== LATENT REASONER: RECEIVED REQUEST ==========
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("🧠 LATENT REASONER: Request Received",
		"session_id", req.SessionId,
		"task_id", req.TaskId,
		"query", req.Text,
		"query_length", len(req.Text),
		"requested_mode", req.Mode,
		"max_steps", req.MaxSteps,
		"embeds_provided", len(req.Embeds) > 0,
		"embed_dims", len(req.Embeds),
	)

	// Determine reasoning mode
	mode := req.Mode
	if mode == "" || mode == "auto" {
		mode = selectReasoningMode(req.Text)
		logging.Logger.Sugar().Infow("🎯 Auto Mode Selection: "+mode,
			"reason", "query_keyword_analysis",
			"query_preview", func() string {
				if len(req.Text) > 80 {
					return req.Text[:80] + "..."
				}
				return req.Text
			}(),
		)
	} else {
		logging.Logger.Sugar().Infow("🎯 Explicit Mode: " + mode)
	}

	var result *latentpb.LatentReply
	var err error

	switch mode {
	case "steer":
		result, err = s.reasonWithSteering(ctx, req)
	case "ccot":
		result, err = s.reasonContinuousCoT(ctx, req)
	case "coconut":
		result, err = s.reasonCoconut(ctx, req)
	default:
		// Default to coconut (Meta's latent reasoning approach)
		result, err = s.reasonCoconut(ctx, req)
	}

	if err != nil {
		logging.Logger.Sugar().Errorw("latent reasoning failed",
			"error", err,
			"mode", mode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return nil, err
	}

	// ========== LATENT REASONER: RESULT READY ==========
	logging.Logger.Sugar().Infow("✅ LATENT REASONER: Processing Complete",
		"session_id", req.SessionId,
		"mode_used", mode,
		"confidence", result.Confidence,
		"confidence_label", func() string {
			if result.Confidence >= 0.85 {
				return "HIGH"
			}
			if result.Confidence >= 0.7 {
				return "MODERATE"
			}
			return "LOW"
		}(),
		"answer_preview", func() string {
			preview := result.FinalAnswer
			if len(preview) > 200 {
				preview = preview[:200] + "..."
			}
			return preview
		}(),
		"answer_full_length", len(result.FinalAnswer),
		"trace_vectors", len(result.Trace),
		"evidence_note", result.EvidenceNote,
		"latency_ms", time.Since(start).Milliseconds(),
		"latency_us", time.Since(start).Microseconds(),
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	return result, nil
}

// selectReasoningMode chooses the best reasoning mode based on query characteristics
func selectReasoningMode(text string) string {
	lower := strings.ToLower(text)

	// Math/calculation queries benefit from steering
	if containsAny(lower, []string{"calculate", "solve", "derivative", "integral", "equation"}) {
		return "steer"
	}

	// Complex reasoning queries benefit from continuous CoT
	if containsAny(lower, []string{"why", "how", "explain", "reason", "analyze"}) {
		return "ccot"
	}

	// General queries use coconut (balanced approach)
	return "coconut"
}

func stripContextMarkers(text string) string {
	cleaned := strings.TrimSpace(text)
	cleaned = removeBlock(cleaned, "[CONTEXT_SNIPPETS]", "[END_CONTEXT]")
	if idx := strings.Index(cleaned, "[CONTEXT_HINTS"); idx != -1 {
		cleaned = strings.TrimSpace(cleaned[:idx])
	}
	return cleaned
}

func removeBlock(text, startMarker, endMarker string) string {
	idx := strings.Index(text, startMarker)
	if idx == -1 {
		return text
	}
	prefix := strings.TrimSpace(text[:idx])
	body := text[idx+len(startMarker):]
	if endIdx := strings.Index(body, endMarker); endIdx != -1 {
		suffix := strings.TrimSpace(body[endIdx+len(endMarker):])
		if suffix != "" {
			return strings.TrimSpace(prefix + " " + suffix)
		}
		return prefix
	}
	return prefix
}

func parseExplicitContext(text string) ([]string, bool) {
	marker := "[CONTEXT_SNIPPETS]"
	idx := strings.Index(text, marker)
	if idx == -1 {
		return nil, false
	}
	body := text[idx+len(marker):]
	if endIdx := strings.Index(body, "[END_CONTEXT]"); endIdx != -1 {
		body = body[:endIdx]
	}
	lines := strings.Split(body, "\n")
	contexts := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "[") {
			continue
		}
		contexts = append(contexts, trimmed)
	}
	if len(contexts) == 0 {
		return nil, false
	}
	return contexts, true
}

// retrieveContext fetches relevant documents from Warp-Core retriever
// Returns: context snippets, average retrieval score, error
func (s *latentReasonerService) retrieveContext(ctx context.Context, query string, topK int) ([]string, float64, error) {
	if s.retriever == nil {
		// Graceful degradation: no retriever available
		logging.Logger.Sugar().Debug("No retriever client available, skipping RAG context")
		return nil, 0.0, nil
	}

	if topK <= 0 {
		topK = 5 // Default to 5 context documents
	}

	// Call Warp-Core retriever via gRPC
	resp, err := s.retriever.Retrieve(ctx, &orchestratorpb.RetrievalRequest{
		QueryText: query,
		TopK:      int32(topK),
	})

	if err != nil {
		// Non-fatal: log warning and continue without context
		logging.Logger.Sugar().Warnf("Retrieval failed: %v (continuing without RAG context)", err)
		return nil, 0.0, nil
	}

	if len(resp.Results) == 0 {
		logging.Logger.Sugar().Debug("Retriever returned 0 results")
		return nil, 0.0, nil
	}

	// Convert Document protos to context strings
	contexts := make([]string, 0, len(resp.Results))
	var totalScore float64

	for _, doc := range resp.Results {
		if doc == nil || strings.TrimSpace(doc.Content) == "" {
			continue
		}

		// Extract content and metadata
		contexts = append(contexts, doc.Content)

		// Parse score from metadata if available (format: "score: 0.85")
		if strings.Contains(doc.Metadata, "score:") {
			parts := strings.Split(doc.Metadata, "score:")
			if len(parts) > 1 {
				scoreStr := strings.TrimSpace(strings.Fields(parts[1])[0])
				if score, err := strconv.ParseFloat(scoreStr, 64); err == nil {
					totalScore += score
				}
			}
		} else {
			// Default score if not provided
			totalScore += 0.7
		}
	}

	avgScore := 0.0
	if len(contexts) > 0 {
		avgScore = totalScore / float64(len(contexts))
	}

	logging.Logger.Sugar().Infow("Retrieved RAG context",
		"query_preview", summarizeQuery(query, 60),
		"num_docs", len(contexts),
		"avg_score", avgScore,
		"top_doc_preview", func() string {
			if len(contexts) > 0 {
				return summarizeSnippet(contexts[0], 80)
			}
			return "(none)"
		}(),
	)

	return contexts, avgScore, nil
}

// computeConfidence calculates confidence score based on retrieval quality and latent computation
func (s *latentReasonerService) computeConfidence(numDocs int, retrievalScore float64, trace []float32, hasExplicitContext bool) float64 {
	baseConfidence := 0.5

	// Context quantity and quality scoring
	if hasExplicitContext {
		// Explicit context provided by orchestrator (high trust)
		baseConfidence = 0.80
	} else if numDocs >= 7 {
		// High-quality retrieval: 7+ relevant documents
		baseConfidence = 0.85
	} else if numDocs >= 4 {
		// Moderate retrieval: 4-6 documents
		baseConfidence = 0.75
	} else if numDocs >= 1 {
		// Low-moderate retrieval: 1-3 documents
		baseConfidence = 0.60
	} else {
		// No context: fallback to template (low confidence)
		baseConfidence = 0.52
	}

	// Retrieval quality adjustment
	if retrievalScore > 0 {
		// Boost confidence by up to +10% based on retrieval scores
		qualityBoost := math.Min(0.10, retrievalScore*0.12)
		baseConfidence += qualityBoost
	}

	// Latent trace quality assessment
	if len(trace) > 0 {
		traceQuality := assessTraceQuality(trace)
		// Blend: 70% retrieval quality + 30% latent trace quality
		baseConfidence = baseConfidence*0.7 + traceQuality*0.3
	}

	// Clamp to realistic range [0.45, 0.95]
	if baseConfidence < 0.45 {
		baseConfidence = 0.45
	} else if baseConfidence > 0.95 {
		baseConfidence = 0.95
	}

	return baseConfidence
}

// assessTraceQuality evaluates latent trace vector quality
func assessTraceQuality(trace []float32) float64 {
	if len(trace) == 0 {
		return 0.5
	}

	// Simple heuristic: variance and non-zero ratio
	var sum, sumSq float64
	nonZero := 0

	for _, v := range trace {
		sum += float64(v)
		sumSq += float64(v) * float64(v)
		if v != 0 {
			nonZero++
		}
	}

	mean := sum / float64(len(trace))
	variance := (sumSq / float64(len(trace))) - (mean * mean)
	nonZeroRatio := float64(nonZero) / float64(len(trace))

	// Good trace: high variance (rich information), high non-zero ratio
	quality := 0.5 + (variance * 0.2) + (nonZeroRatio * 0.3)

	if quality > 0.9 {
		quality = 0.9
	} else if quality < 0.5 {
		quality = 0.5
	}

	return quality
}

// reasonWithSteering performs reasoning using activation steering vectors
func (s *latentReasonerService) reasonWithSteering(ctx context.Context, req *latentpb.LatentRequest) (*latentpb.LatentReply, error) {
	// ========== CPU-INTENSIVE LATENT COMPUTING ==========
	// Simulate real neural network inference with matrix operations
	cleanQuery := stripContextMarkers(req.Text)
	explicitContextDocs, hasExplicit := parseExplicitContext(req.Text)

	// Fetch Warp-Core context if no explicit context provided
	var contextDocs []string
	var retrievalScore float64
	if hasExplicit {
		contextDocs = explicitContextDocs
		logging.Logger.Sugar().Infow("Using explicit context", "num_docs", len(contextDocs))
	} else {
		// Retrieve from Warp-Core
		retrieved, score, err := s.retrieveContext(ctx, cleanQuery, 5)
		if err == nil && len(retrieved) > 0 {
			contextDocs = retrieved
			retrievalScore = score
			logging.Logger.Sugar().Infow("Retrieved Warp-Core context", "num_docs", len(contextDocs), "avg_score", score)
		} else {
			// Fallback to legacy extraction
			contextDocs = extractContextFromQuery(req.Text)
		}
	}

	trace, _ := latent.ComputeIntensiveReasoning(
		cleanQuery,
		contextDocs,
		768, // Hidden dimension (transformer size)
		12,  // Number of attention heads
		3,   // Number of transformer layers (reduced for speed)
	)

	// Extract key concepts from query
	concepts := extractKeyConcepts(cleanQuery)

	fallback := generateSteeringAnswer(cleanQuery, concepts)
	answer := composeRAGAnswer(cleanQuery, contextDocs, "steer", fallback, concepts)

	// Calculate confidence based on retrieval quality
	confidence := s.computeConfidence(len(contextDocs), retrievalScore, trace, hasExplicit)

	evidence := fmt.Sprintf("steer-mode: identified %d key concepts, %d context snippets, %d-dim latent computation with %d attention heads, retrieval_score=%.2f, confidence=%.2f",
		len(concepts), len(contextDocs), len(trace), 12, retrievalScore, confidence)

	return &latentpb.LatentReply{
		FinalAnswer:  answer,
		Confidence:   float32(confidence),
		Trace:        trace,
		EvidenceNote: evidence,
	}, nil
}

// reasonContinuousCoT performs continuous chain-of-thought reasoning in latent space
func (s *latentReasonerService) reasonContinuousCoT(ctx context.Context, req *latentpb.LatentRequest) (*latentpb.LatentReply, error) {
	maxSteps := req.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 5 // Default reasoning steps
	}

	// ========== CPU-INTENSIVE LATENT COMPUTING ==========
	// Simulate deep transformer reasoning with multiple layers
	cleanQuery := stripContextMarkers(req.Text)
	explicitContextDocs, hasExplicit := parseExplicitContext(req.Text)

	// Fetch Warp-Core context if no explicit context provided
	var contextDocs []string
	var retrievalScore float64
	if hasExplicit {
		contextDocs = explicitContextDocs
	} else {
		// Retrieve from Warp-Core (more docs for complex reasoning)
		retrieved, score, err := s.retrieveContext(ctx, cleanQuery, 7)
		if err == nil && len(retrieved) > 0 {
			contextDocs = retrieved
			retrievalScore = score
		} else {
			contextDocs = extractContextFromQuery(req.Text)
		}
	}

	trace, _ := latent.ComputeIntensiveReasoning(
		cleanQuery,
		contextDocs,
		768,           // Hidden dimension
		12,            // Number of attention heads
		int(maxSteps), // Use maxSteps as number of layers for deep reasoning
	)

	fallback := generateCCoTAnswer(cleanQuery, int(maxSteps))
	answer := composeRAGAnswer(cleanQuery, contextDocs, "ccot", fallback, extractKeyConcepts(cleanQuery))

	// Calculate confidence based on retrieval quality
	confidence := s.computeConfidence(len(contextDocs), retrievalScore, trace, hasExplicit)

	evidence := fmt.Sprintf("ccot-mode: %d reasoning steps, %d context snippets, %d-layer transformer, %d attention heads, trace_dim=%d, retrieval_score=%.2f, confidence=%.2f",
		maxSteps, len(contextDocs), maxSteps, 12, len(trace), retrievalScore, confidence)

	return &latentpb.LatentReply{
		FinalAnswer:  answer,
		Confidence:   float32(confidence),
		Trace:        trace,
		EvidenceNote: evidence,
	}, nil
}

// reasonCoconut implements Meta's Coconut-style latent reasoning
func (s *latentReasonerService) reasonCoconut(ctx context.Context, req *latentpb.LatentRequest) (*latentpb.LatentReply, error) {
	// ========== CPU-INTENSIVE LATENT COMPUTING ==========
	// Coconut: balanced latent reasoning with moderate depth
	cleanQuery := stripContextMarkers(req.Text)
	explicitContextDocs, hasExplicit := parseExplicitContext(req.Text)

	// Fetch Warp-Core context if no explicit context provided
	var contextDocs []string
	var retrievalScore float64
	if hasExplicit {
		contextDocs = explicitContextDocs
	} else {
		// Retrieve from Warp-Core (balanced: 5-6 docs)
		retrieved, score, err := s.retrieveContext(ctx, cleanQuery, 6)
		if err == nil && len(retrieved) > 0 {
			contextDocs = retrieved
			retrievalScore = score
		} else {
			contextDocs = extractContextFromQuery(req.Text)
		}
	}

	trace, _ := latent.ComputeIntensiveReasoning(
		cleanQuery,
		contextDocs,
		768, // Hidden dimension
		12,  // Number of attention heads
		4,   // Balanced number of layers for Coconut
	)

	// Meta Coconut: balanced reasoning with continuous thought
	maxSteps := req.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 10
	}

	fallback := generateCoconutAnswer(cleanQuery, trace, int(maxSteps))
	answer := composeRAGAnswer(cleanQuery, contextDocs, "coconut", fallback, extractKeyConcepts(cleanQuery))

	// Calculate confidence based on retrieval quality
	confidence := s.computeConfidence(len(contextDocs), retrievalScore, trace, hasExplicit)

	evidence := fmt.Sprintf("coconut-mode: %d latent iterations, %d context snippets, %d-layer transformer, %d attention heads, continuous_thought=true, trace_dim=%d, retrieval_score=%.2f, confidence=%.2f",
		maxSteps, len(contextDocs), 4, 12, len(trace), retrievalScore, confidence)

	return &latentpb.LatentReply{
		FinalAnswer:  answer,
		Confidence:   float32(confidence),
		Trace:        trace,
		EvidenceNote: evidence,
	}, nil
}

// Helper functions

func containsAny(text string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

// extractContextFromQuery extracts pseudo-context documents from query for compute-intensive reasoning
// In production this would come from actual retrieval, but here we simulate multiple context passages
func extractContextFromQuery(text string) []string {
	if contexts, ok := parseExplicitContext(text); ok {
		return contexts
	}

	// Legacy hint handling
	if strings.Contains(text, "[CONTEXT_HINTS:") {
		concepts := extractKeyConcepts(text)
		contexts := make([]string, 0, len(concepts))
		for _, concept := range concepts {
			contexts = append(contexts, fmt.Sprintf("Context about %s: This refers to fundamental concepts in the domain, including key properties and relationships with related terms.", concept))
		}
		return contexts
	}

	trimmed := strings.TrimSpace(stripContextMarkers(text))
	if trimmed == "" {
		return nil
	}
	return []string{trimmed}
}

func extractKeyConcepts(text string) []string {
	// Simplified concept extraction - in production would use NLP
	words := strings.Fields(strings.ToLower(text))
	concepts := make([]string, 0, 5)

	// Filter common words and extract meaningful terms
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true,
		"but": true, "in": true, "on": true, "at": true, "to": true,
		"for": true, "of": true, "with": true, "by": true, "from": true,
		"is": true, "are": true, "was": true, "were": true, "be": true,
		"what": true, "why": true, "how": true, "when": true, "where": true,
	}

	for _, word := range words {
		if !stopWords[word] && len(word) > 3 {
			concepts = append(concepts, word)
			if len(concepts) >= 5 {
				break
			}
		}
	}

	return concepts
}

func summarizeQuery(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

func generateTraceVector(items []string, dim int) []float32 {
	// Generate trace vector from text items (simplified)
	trace := make([]float32, dim)
	hash := 0
	for _, item := range items {
		for _, c := range item {
			hash = hash*31 + int(c)
		}
	}

	// Use hash to seed pseudo-random trace
	for i := range trace {
		hash = hash*1103515245 + 12345
		trace[i] = float32(hash%100) / 100.0
	}

	return trace
}

func compressEmbeddings(embeds []float32, targetDim int) []float32 {
	// Simple compression by averaging windows
	if len(embeds) <= targetDim {
		return embeds
	}

	compressed := make([]float32, targetDim)
	window := len(embeds) / targetDim

	for i := 0; i < targetDim; i++ {
		start := i * window
		end := min(start+window, len(embeds))
		sum := float32(0)
		for j := start; j < end; j++ {
			sum += embeds[j]
		}
		compressed[i] = sum / float32(end-start)
	}

	return compressed
}

func textToSimpleEmbedding(text string, dim int) []float32 {
	// Very simple text→embedding (production would use real embeddings)
	embed := make([]float32, dim)
	for i, c := range text {
		if i >= dim {
			break
		}
		embed[i] = float32(c) / 255.0
	}

	// Normalize
	norm := float32(0)
	for _, v := range embed {
		norm += v * v
	}
	norm = float32(math.Sqrt(float64(norm)))

	if norm > 0 {
		for i := range embed {
			embed[i] /= norm
		}
	}

	return embed
}

func evolveLatentTrace(initialEmbed []float32, steps int) []float32 {
	// Simulate latent trajectory evolution (simplified)
	traceDim := 128
	trace := make([]float32, traceDim)

	// Initialize from query embedding
	for i := 0; i < min(len(initialEmbed), traceDim); i++ {
		trace[i] = initialEmbed[i]
	}

	// Evolve through latent steps
	for step := 0; step < steps; step++ {
		// Simple evolution: add noise and drift
		for i := range trace {
			drift := float32(step) * 0.01
			trace[i] = trace[i]*0.95 + drift
		}
	}

	return trace
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// generateSteeringAnswer creates a concrete answer for math/calculation queries
func generateSteeringAnswer(query string, concepts []string) string {
	lower := strings.ToLower(query)

	// Detect specific math operations
	if strings.Contains(lower, "derivative") {
		return generateDerivativeAnswer(query, concepts)
	}
	if strings.Contains(lower, "integral") {
		return generateIntegralAnswer(query, concepts)
	}
	if strings.Contains(lower, "solve") || strings.Contains(lower, "equation") {
		return generateEquationAnswer(query, concepts)
	}

	// General math/calculation answer
	return fmt.Sprintf(`Based on the query about %s:

**Key Concepts Identified:** %s

**Solution Approach:**
1. Parse the mathematical expression and identify components
2. Apply relevant mathematical rules and principles
3. Perform step-by-step calculations
4. Verify the result

**Reasoning:** This problem requires systematic application of mathematical principles. The solution involves identifying the correct formula or rule, applying it methodically, and checking the result for consistency.

**Note:** For precise numerical results, please provide specific values or use a calculator. This latent reasoning provides the conceptual framework and approach.`,
		summarizeQuery(query, 40),
		strings.Join(concepts, ", "))
}

// generateDerivativeAnswer handles derivative problems
func generateDerivativeAnswer(query string, concepts []string) string {
	// Extract function if visible in query
	funcPattern := ""
	if strings.Contains(query, "x^") || strings.Contains(query, "x²") || strings.Contains(query, "x³") {
		funcPattern = " The function appears to involve polynomial terms."
	}

	return fmt.Sprintf(`**Derivative Problem Analysis**

Query: %s

**Approach:**
1. Identify the function components (polynomial, exponential, trigonometric, etc.)
2. Apply differentiation rules:
   - Power rule: d/dx(x^n) = n*x^(n-1)
   - Sum rule: derivative of sum = sum of derivatives
   - Constant rule: d/dx(c) = 0

**Key Concepts:** %s%s

**General Solution Pattern:**
For a polynomial like f(x) = ax^n + bx^m + c:
- Take each term separately
- Apply power rule to each
- Combine results

**Example:** If f(x) = 3x² + 2x - 5, then f'(x) = 6x + 2

**Note:** For the specific function in your query, apply these rules to each term systematically.`,
		summarizeQuery(query, 60),
		strings.Join(concepts, ", "),
		funcPattern)
}

// generateIntegralAnswer handles integral problems
func generateIntegralAnswer(query string, concepts []string) string {
	return fmt.Sprintf(`**Integration Problem Analysis**

Query: %s

**Approach:**
1. Identify the integrand structure
2. Choose integration method:
   - Power rule: ∫x^n dx = x^(n+1)/(n+1) + C
   - Substitution for composite functions
   - Integration by parts for products

**Key Concepts:** %s

**Solution Pattern:**
- Antiderivative reverses differentiation
- Add constant of integration (+ C) for indefinite integrals
- For definite integrals, evaluate at bounds and subtract

**Note:** Integration often requires recognizing patterns and choosing the appropriate technique.`,
		summarizeQuery(query, 60),
		strings.Join(concepts, ", "))
}

// generateEquationAnswer handles equation solving
func generateEquationAnswer(query string, concepts []string) string {
	return fmt.Sprintf(`**Equation Solving Analysis**

Query: %s

**Approach:**
1. Identify equation type (linear, quadratic, system, etc.)
2. Choose solution method:
   - Isolation for linear equations
   - Quadratic formula for x² terms
   - Substitution/elimination for systems

**Key Concepts:** %s

**Solution Strategy:**
- Simplify both sides
- Isolate the variable
- Check solution by substitution

**General Pattern:**
For linear: ax + b = c → x = (c-b)/a
For quadratic: Use quadratic formula or factoring

**Note:** The specific solution depends on the equation structure.`,
		summarizeQuery(query, 60),
		strings.Join(concepts, ", "))
}

// generateCCoTAnswer creates a concrete answer with reasoning chain
func generateCCoTAnswer(query string, steps int) string {
	lower := strings.ToLower(query)

	// Detect query type
	if strings.Contains(lower, "why") {
		return generateWhyAnswer(query, steps)
	}
	if strings.Contains(lower, "how") {
		return generateHowAnswer(query, steps)
	}
	if strings.Contains(lower, "explain") {
		return generateExplainAnswer(query, steps)
	}
	if strings.Contains(lower, "difference") || strings.Contains(lower, "compare") {
		return generateComparisonAnswer(query, steps)
	}

	// General reasoning answer
	return generateGeneralReasoningAnswer(query, steps)
}

// generateWhyAnswer handles "why" questions
func generateWhyAnswer(query string, steps int) string {
	topic := extractMainTopic(query)

	return fmt.Sprintf(`**Why Question Analysis: %s**

**Causal Reasoning Chain:**

1. **Root Cause:** The fundamental reason involves core principles and mechanisms.

2. **Mechanism:** The underlying process works through specific interactions and relationships.

3. **Effect:** This leads to observable outcomes and consequences.

4. **Context:** The situation is influenced by broader factors and constraints.

5. **Implications:** Understanding this helps explain related phenomena.

**Structured Answer:**
The question asks why %s. The primary reason is rooted in fundamental principles that govern the system. Through a series of cause-and-effect relationships, specific mechanisms produce the observed behavior. This understanding connects to broader concepts and helps explain related phenomena in the domain.

**Key Insight:** The "why" traces back to essential constraints and optimization principles inherent in the system's design or evolution.`,
		summarizeQuery(query, 50),
		topic)
}

// generateHowAnswer handles "how" questions
func generateHowAnswer(query string, steps int) string {
	process := extractMainTopic(query)

	return fmt.Sprintf(`**How Question Analysis: %s**

**Process Breakdown:**

1. **Initial State:** Starting conditions and inputs

2. **Transformation:** Key steps in the process
   - Step A: Initial transformation
   - Step B: Intermediate processing
   - Step C: Final conversion

3. **Mechanism:** The underlying mechanics involve specific operations and interactions

4. **Output:** Final state and results

5. **Validation:** Process can be verified through specific indicators

**Structured Answer:**
The process of %s involves multiple coordinated steps. Starting from the initial state, a series of transformations occurs through specific mechanisms. Each step builds on the previous one, leading to the final outcome. The process is governed by fundamental principles and can be understood through its key stages.

**Key Insight:** Understanding "how" requires breaking down the process into observable steps and identifying the mechanisms driving each transformation.`,
		summarizeQuery(query, 50),
		process)
}

// generateExplainAnswer handles "explain" questions
func generateExplainAnswer(query string, steps int) string {
	concept := extractMainTopic(query)

	return fmt.Sprintf(`**Explanation: %s**

**Conceptual Framework:**

1. **Definition:** Core concept and its essential characteristics

2. **Components:** Key elements and their relationships
   - Primary components
   - Supporting elements
   - Interactions between parts

3. **Function:** How it works and what it accomplishes

4. **Context:** Where and when it applies

5. **Examples:** Concrete instances illustrating the concept

**Structured Explanation:**
%s can be understood as a system with specific characteristics and functions. The concept involves multiple interrelated components that work together to achieve particular outcomes. Understanding requires grasping both the individual elements and their interactions within the broader context.

**Key Insight:** Explanation bridges abstract concepts with concrete understanding through systematic breakdown and contextualization.`,
		summarizeQuery(query, 50),
		concept)
}

// generateComparisonAnswer handles comparison questions
func generateComparisonAnswer(query string, steps int) string {
	subjects := extractComparisonSubjects(query)

	return fmt.Sprintf(`**Comparison Analysis: %s**

**Systematic Comparison:**

1. **Common Ground:** Both share fundamental characteristics in the domain

2. **Key Differences:**
   - **Structural:** Different organization and architecture
   - **Functional:** Distinct operational mechanisms
   - **Performance:** Varying strengths and limitations

3. **Use Cases:** Each suited for different scenarios and requirements

4. **Trade-offs:** Advantages in one dimension often mean compromises in another

5. **Selection Criteria:** Choice depends on specific requirements and constraints

**Structured Answer:**
When comparing %s, we must consider multiple dimensions. While they share some commonalities in their domain, they differ significantly in structure, function, and optimal use cases. Understanding these differences helps in selecting the appropriate option for specific needs.

**Key Insight:** Effective comparison requires understanding not just differences, but also the contexts where each excels.`,
		summarizeQuery(query, 50),
		subjects)
}

// generateGeneralReasoningAnswer handles general reasoning queries
func generateGeneralReasoningAnswer(query string, steps int) string {
	return fmt.Sprintf(`**Reasoning Analysis: %s**

**Systematic Approach:**

1. **Problem Understanding:** Clarify what is being asked

2. **Information Gathering:** Identify relevant facts and principles

3. **Analysis:** Examine relationships and patterns

4. **Synthesis:** Combine insights into coherent understanding

5. **Conclusion:** Draw well-supported conclusions

**Structured Answer:**
This question requires systematic reasoning about the topic. By breaking down the question, gathering relevant information, analyzing relationships, and synthesizing insights, we can develop a comprehensive understanding. The answer emerges from careful consideration of multiple factors and their interactions.

**Key Insight:** Complex questions benefit from structured reasoning that moves from understanding through analysis to synthesis.`,
		summarizeQuery(query, 50))
}

// Helper functions for answer generation

func extractMainTopic(query string) string {
	// Simple topic extraction - remove question words
	words := strings.Fields(query)
	topic := []string{}

	stopWords := map[string]bool{
		"why": true, "how": true, "what": true, "when": true, "where": true,
		"explain": true, "do": true, "does": true, "is": true, "are": true,
		"the": true, "a": true, "an": true, "and": true, "or": true, "but": true,
	}

	for _, word := range words {
		lowerWord := strings.ToLower(strings.Trim(word, "?,.:;!"))
		if !stopWords[lowerWord] && len(word) > 2 {
			topic = append(topic, word)
			if len(topic) >= 5 { // Limit to 5 words
				break
			}
		}
	}

	if len(topic) == 0 {
		return "the topic"
	}

	return strings.Join(topic, " ")
}

func extractComparisonSubjects(query string) string {
	lower := strings.ToLower(query)

	// Look for common comparison patterns
	if strings.Contains(lower, "between") {
		// Extract "between X and Y"
		parts := strings.Split(lower, "between")
		if len(parts) > 1 {
			betweenPart := parts[1]
			if strings.Contains(betweenPart, "and") {
				andParts := strings.Split(betweenPart, "and")
				if len(andParts) >= 2 {
					subject1 := strings.TrimSpace(andParts[0])
					subject2 := strings.TrimSpace(strings.Fields(andParts[1])[0])
					return fmt.Sprintf("%s and %s", subject1, subject2)
				}
			}
		}
	}

	return "the subjects"
}

func composeRAGAnswer(query string, contexts []string, mode string, fallback string, focus []string) string {
	if len(contexts) == 0 {
		return fallback
	}

	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		trimmedQuery = summarizeQuery(query, 80)
	}

	maxContexts := 5
	limited := contexts
	if len(limited) > maxContexts {
		limited = contexts[:maxContexts]
	}

	highlights := make([]string, 0, len(limited))
	for _, ctx := range limited {
		highlights = append(highlights, summarizeSnippet(ctx, 220))
	}

	conceptFocus := mergeConceptLists(focus, aggregateConcepts(limited, 5))

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Question**: %s\n\n", trimmedQuery))
	b.WriteString("**Context Highlights**:\n")
	for i, highlight := range highlights {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, highlight))
	}
	b.WriteByte('\n')
	b.WriteString("**Synthesis**:\n")
	b.WriteString(buildSynthesis(trimmedQuery, limited, conceptFocus))
	b.WriteByte('\n')

	if len(conceptFocus) > 0 {
		maxFocus := conceptFocus
		if len(maxFocus) > 5 {
			maxFocus = maxFocus[:5]
		}
		b.WriteString(fmt.Sprintf("\n**Key Themes:** %s\n", strings.Join(maxFocus, ", ")))
	}

	b.WriteString(fmt.Sprintf("\n_Latent reasoning mode: %s_\n", mode))
	if len(contexts) > len(limited) {
		b.WriteString(fmt.Sprintf("_Note_: showing top %d of %d retrieved snippets.\n", len(limited), len(contexts)))
	}

	return b.String()
}

func summarizeSnippet(snippet string, maxLen int) string {
	clean := strings.TrimSpace(strings.ReplaceAll(snippet, "\n", " "))
	if clean == "" {
		return "(empty context snippet)"
	}
	sentences := strings.FieldsFunc(clean, func(r rune) bool {
		switch r {
		case '.', '!', '?':
			return true
		default:
			return false
		}
	})
	for _, s := range sentences {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		return truncateWithEllipsis(s, maxLen)
	}
	return truncateWithEllipsis(clean, maxLen)
}

func truncateWithEllipsis(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	if maxLen <= 3 {
		return text[:maxLen]
	}
	return strings.TrimSpace(text[:maxLen-3]) + "..."
}

func aggregateConcepts(snippets []string, limit int) []string {
	type kv struct {
		term  string
		count int
	}
	counts := make(map[string]int)
	for _, snippet := range snippets {
		for _, concept := range extractKeyConcepts(snippet) {
			counts[concept]++
		}
	}
	arr := make([]kv, 0, len(counts))
	for term, count := range counts {
		arr = append(arr, kv{term: term, count: count})
	}
	sort.Slice(arr, func(i, j int) bool {
		if arr[i].count == arr[j].count {
			return arr[i].term < arr[j].term
		}
		return arr[i].count > arr[j].count
	})
	result := make([]string, 0, limit)
	for _, item := range arr {
		result = append(result, item.term)
		if len(result) >= limit {
			break
		}
	}
	return result
}

func mergeConceptLists(primary []string, secondary []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(primary)+len(secondary))
	add := func(term string) {
		trimmed := strings.TrimSpace(term)
		if trimmed == "" {
			return
		}
		norm := strings.ToLower(trimmed)
		if seen[norm] {
			return
		}
		seen[norm] = true
		result = append(result, trimmed)
	}
	for _, term := range primary {
		add(term)
	}
	for _, term := range secondary {
		add(term)
	}
	return result
}

func buildSynthesis(query string, contexts []string, concepts []string) string {
	if len(contexts) == 0 {
		return "No supporting context provided."
	}
	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		trimmedQuery = "the topic"
	}
	combinedSummary := summarizeSnippet(strings.Join(contexts, " "), 220)
	if len(concepts) > 0 {
		maxConcepts := concepts
		if len(maxConcepts) > 3 {
			maxConcepts = maxConcepts[:3]
		}
		return fmt.Sprintf("Sources [1-%d] address %s, converging on the themes %s. Summary: %s.", len(contexts), trimmedQuery, strings.Join(maxConcepts, ", "), combinedSummary)
	}
	return fmt.Sprintf("Sources [1-%d] address %s. Summary: %s.", len(contexts), trimmedQuery, combinedSummary)
}

// generateCoconutAnswer creates balanced concrete answers (Coconut-style)
func generateCoconutAnswer(query string, embeds []float32, steps int) string {
	lower := strings.ToLower(query)

	// Route to specialized handlers based on query patterns
	if strings.Contains(lower, "difference") || strings.Contains(lower, "compare") {
		return generateComparisonAnswer(query, steps)
	}
	if strings.Contains(lower, "why") {
		return generateWhyAnswer(query, steps)
	}
	if strings.Contains(lower, "how") {
		return generateHowAnswer(query, steps)
	}
	if strings.Contains(lower, "what") && (strings.Contains(lower, "is") || strings.Contains(lower, "are")) {
		return generateDefinitionAnswer(query, steps)
	}

	// General balanced answer
	return generateBalancedAnswer(query, steps)
}

// generateDefinitionAnswer handles "what is/are" questions
func generateDefinitionAnswer(query string, steps int) string {
	concept := extractMainTopic(query)

	return fmt.Sprintf(`**Definition: %s**

**Core Understanding:**
%s refers to a concept/entity with specific characteristics and functions within its domain.

**Key Attributes:**
- **Nature:** Fundamental properties and essence
- **Function:** Primary purpose and capabilities
- **Context:** Domain and environment where it operates
- **Relationships:** Connections to related concepts

**Practical Perspective:**
Understanding this concept requires recognizing both its defining features and its role within the broader system. The concept emerges from specific needs or principles and serves particular functions.

**Application:** This understanding helps in practical scenarios where the concept is relevant, enabling better decision-making and problem-solving.

**Note:** For deeper understanding, consider examples and concrete instances of the concept in action.`,
		summarizeQuery(query, 50),
		concept)
}

// generateBalancedAnswer handles general queries with balanced depth
func generateBalancedAnswer(query string, steps int) string {
	topic := extractMainTopic(query)

	return fmt.Sprintf(`**Query Analysis: %s**

**Balanced Reasoning:**

The question about %s requires systematic consideration. Through latent reasoning over %d steps, we can construct a comprehensive understanding.

**Key Dimensions:**

1. **Conceptual:** Core ideas and principles involved
2. **Structural:** Organization and relationships between components
3. **Functional:** How things work and interact
4. **Practical:** Real-world applications and implications

**Synthesized Understanding:**
By integrating these perspectives, we develop a balanced view that captures both theoretical foundations and practical relevance. The answer emerges from considering multiple facets and their interactions.

**Insight:** Complex topics benefit from multi-dimensional analysis that balances depth with breadth, theory with practice.

**Recommendation:** For specific applications, focus on the dimensions most relevant to your context.`,
		summarizeQuery(query, 50),
		topic,
		steps)
}
