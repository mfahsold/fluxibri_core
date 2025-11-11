// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build deprecated_llmd_api

package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ============================================================================
// INTERACTIVE WEB RESEARCH: Two-Stage Flow Implementation
// ============================================================================
//
// This file implements the interactive web research UX feature (v1.1):
//   - Stage 1: askInteractive() - Generate preview from local docs + coverage analysis
//   - Stage 2: ConfirmWebResearch() - Execute web research if user approves
//
// Research Foundation:
//   - Self-RAG (arXiv:2310.11511): Adaptive retrieval with evidence gating
//   - Transparency & Privacy: Explicit consent before network requests
//   - Offline-First Design: Works without internet (local-only fallback)
//
// Design Principles (DRY/KISS):
//   - Reuses existing retrieval pipeline (no duplication)
//   - Session caching in Redis (5-minute TTL)
//   - Graceful degradation (expired sessions return preview)
//   - Minimal new code (leverages PreviewBuilder + existing Ask logic)
//
// ============================================================================

const (
	// Redis key prefix for interactive session cache
	interactiveSessionKeyPrefix = "fluxibri:interactive:session:"

	// Session TTL: 5 minutes to complete Stage 1 → Stage 2 flow
	// Rationale: User decision typically <30s, TTL provides generous buffer
	interactiveSessionTTL = 5 * time.Minute
)

// interactiveSession holds cached state between Stage 1 (preview) and Stage 2 (confirmation)
type interactiveSession struct {
	Query         string         `json:"query"`
	LocalDocs     []*pb.Document `json:"local_docs"`
	PreviewAnswer string         `json:"preview_answer"`
	Coverage      float32        `json:"coverage"`
	Opportunities []string       `json:"web_opportunities"`
	Recommend     bool           `json:"recommend_web_research"`
	Explanation   string         `json:"coverage_explanation"`
	CachedAt      int64          `json:"cached_at"` // Unix timestamp
	TopK          int32          `json:"top_k"`     // Original request parameters
	MaxTokens     int32          `json:"max_tokens"`
	Mode          string         `json:"mode"`
}

// askInteractive implements Stage 1 of the interactive web research flow.
//
// Flow:
//  1. Retrieve local documents from Warp-Core (same as normal Ask)
//  2. Generate preview answer using micro tier (fast, concise)
//  3. Analyze coverage and web opportunities (PreviewBuilder)
//  4. Cache session state in Redis (TTL: 5 minutes)
//  5. Return QueryResponse with stage=1 and preview fields populated
//
// The client displays the preview to the user and prompts for consent.
// If approved, the client calls ConfirmWebResearch() with the session_id.
func (s *Server) askInteractive(ctx context.Context, req *pb.QueryRequest, sessionID, rawQuery string, startTime time.Time) (*pb.QueryResponse, error) {
	logging.Logger.Sugar().Infow("🎭 [INTERACTIVE_STAGE1_START] Generating preview from local knowledge",
		"session_id", sessionID,
		"query", rawQuery,
	)

	// ========================================================================
	// Phase 1: Query Classification (same as normal Ask)
	// ========================================================================
	queryType := ClassifyQuery(rawQuery)
	maxTokens := queryType.GetMaxTokens()

	// Adjust for complexity keywords (brief/explain/comprehensive)
	maxTokens = AdjustMaxTokensForComplexity(rawQuery, maxTokens)

	// Handle client overrides (--max-tokens, --mode flags)
	if clientMaxTokens := int(req.GetMaxTokens()); clientMaxTokens > 0 {
		maxTokens = clientMaxTokens
	}

	// ========================================================================
	// Phase 2: Document Retrieval (local-only for preview)
	// ========================================================================
	// Use same retrieval logic as normal Ask, but with reduced top_k for speed
	// Rationale: Preview needs to be fast (<2s), full retrieval can wait for Stage 2
	topK := int(req.GetTopK())
	if topK == 0 {
		topK = 3 // Preview default: 3 docs for quick coverage assessment
	}

	docs := []*pb.Document{}
	coverage := float32(0.0)

	// Check if query should bypass retrieval (Self-RAG pattern - arXiv:2310.11511)
	// Skip retrieval for context-free queries (math, code) that are answerable
	// from LLM's parametric knowledge alone
	shouldBypass := (queryType == QueryTypeMath || queryType == QueryTypeCode)

	if !shouldBypass && s.Retriever != nil {
		retrievalCtx, cancelRetrieval := s.contextWithRetrievalTimeout(ctx)
		defer func() {
			if cancelRetrieval != nil {
				cancelRetrieval()
			}
		}()

		// Retrieve documents from Warp-Core
		retrievalReq := &pb.RetrievalRequest{
			QueryText: rawQuery,
			TopK:      int32(topK),
		}

		retrievalResp, err := s.Retriever.Retrieve(retrievalCtx, retrievalReq)
		if err != nil {
			logging.Logger.Sugar().Warnw("[INTERACTIVE_STAGE1] Retrieval failed, using zero coverage",
				"error", err,
			)
			// Non-fatal: Continue with empty docs (0% coverage)
		} else {
			docs = retrievalResp.GetResults() // Get documents from Results field
			// Simple coverage heuristic: (retrieved_docs / top_k)
			// More sophisticated scoring can be added in future iterations
			if topK > 0 {
				coverage = float32(len(docs)) / float32(topK)
			}

			logging.Logger.Sugar().Infow("[INTERACTIVE_STAGE1] Documents retrieved",
				"doc_count", len(docs),
				"coverage", coverage,
			)
		}
	} else {
		logging.Logger.Sugar().Infow("[INTERACTIVE_STAGE1] Retrieval bypassed (context-free query)",
			"query_type", queryType.String(),
		)
	}

	// ========================================================================
	// Phase 3: Generate Preview Answer (micro tier for speed)
	// ========================================================================
	// Use PreviewBuilder to generate concise local-only answer
	previewResp, err := s.previewBuilder.BuildLocalPreview(
		ctx,
		docs,
		rawQuery,
		coverage,
		func(ctx context.Context, prompt string, maxTok int, role string) (string, error) {
			// Generate answer using micro tier (fast, <2s latency)
			// Reuse existing Generate infrastructure for consistency
			genReq := &pb.GenerateRequest{
				Prompt:      prompt,
				MaxTokens:   int32(maxTok),
				Temperature: 0.3,     // Slightly deterministic for preview
				Role:        "micro", // Always micro tier for preview speed
			}

			genResp, err := s.Generate(ctx, genReq)
			if err != nil {
				if shouldFallbackPreview(err) {
					fallback := buildFallbackPreviewAnswer(rawQuery, docs)
					logging.Logger.Sugar().Infow("[INTERACTIVE_STAGE1] Using fallback preview response",
						"reason", "no-worker-available",
						"doc_count", len(docs),
					)
					return fallback, nil
				}
				return "", fmt.Errorf("preview generation failed: %w", err)
			}

			return genResp.GetOutputText(), nil // Get answer from OutputText field
		},
	)

	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to build preview: %v", err)
	}

	// ========================================================================
	// Phase 4: Cache Session State (Redis, TTL 5 minutes)
	// ========================================================================
	session := &interactiveSession{
		Query:         rawQuery,
		LocalDocs:     docs,
		PreviewAnswer: previewResp.PreviewAnswer,
		Coverage:      previewResp.Coverage,
		Opportunities: previewResp.WebOpportunities,
		Recommend:     previewResp.RecommendWebResearch,
		Explanation:   previewResp.CoverageExplanation,
		CachedAt:      time.Now().Unix(),
		TopK:          req.GetTopK(),
		MaxTokens:     req.GetMaxTokens(),
		Mode:          req.GetMode(),
	}

	sessionKey := interactiveSessionKeyPrefix + sessionID
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		logging.Logger.Sugar().Warnw("[INTERACTIVE_STAGE1] Failed to marshal session, continuing without cache",
			"error", err,
		)
		// Non-fatal: Preview still works, but Stage 2 will fail if session cache missing
	} else {
		if err := s.RDB.Set(ctx, sessionKey, sessionJSON, interactiveSessionTTL).Err(); err != nil {
			logging.Logger.Sugar().Warnw("[INTERACTIVE_STAGE1] Failed to cache session in Redis",
				"error", err,
			)
			// Non-fatal: Continue without cache
		} else {
			logging.Logger.Sugar().Infow("[INTERACTIVE_STAGE1] Session cached successfully",
				"session_id", sessionID,
				"ttl_seconds", int(interactiveSessionTTL.Seconds()),
			)
		}
	}

	// ========================================================================
	// Phase 5: Return Preview Response (stage=1)
	// ========================================================================
	elapsedMS := time.Since(startTime).Milliseconds()

	logging.Logger.Sugar().Infow("✅ [INTERACTIVE_STAGE1_COMPLETE] Preview generated successfully",
		"session_id", sessionID,
		"coverage", previewResp.Coverage,
		"recommend_web", previewResp.RecommendWebResearch,
		"elapsed_ms", elapsedMS,
	)

	return &pb.QueryResponse{
		AnswerText:           previewResp.PreviewAnswer,
		RetrievedDocs:        docs,
		SessionId:            sessionID,
		TotalTokens:          0, // Not applicable to preview (no full generation yet)
		TokensPerSecond:      0,
		GenerationTimeMs:     elapsedMS,
		PreviewAnswer:        previewResp.PreviewAnswer,
		Coverage:             previewResp.Coverage,
		WebOpportunities:     previewResp.WebOpportunities,
		RecommendWebResearch: previewResp.RecommendWebResearch,
		CoverageExplanation:  previewResp.CoverageExplanation,
		Stage:                1, // Stage 1: Preview
	}, nil
}

// ConfirmWebResearch implements Stage 2 of the interactive web research flow.
//
// Flow:
//  1. Retrieve cached session state from Redis by session_id
//  2. If approved=true → Execute full Ask with web research
//  3. If approved=false → Return cached preview as final answer
//  4. Delete session cache (one-time use)
//
// Graceful Degradation:
//   - If session expired (>5 min): Return error, client can retry with new Ask
//   - If Redis unavailable: Fallback to local-only answer
func (s *Server) ConfirmWebResearch(ctx context.Context, req *pb.ConfirmWebResearchRequest) (*pb.QueryResponse, error) {
	sessionID := req.GetSessionId()
	approved := req.GetApproved()

	logging.Logger.Sugar().Infow("🎭 [INTERACTIVE_STAGE2_START] Processing user decision",
		"session_id", sessionID,
		"approved", approved,
	)

	// ========================================================================
	// Phase 1: Retrieve Cached Session
	// ========================================================================
	sessionKey := interactiveSessionKeyPrefix + sessionID
	sessionJSON, err := s.RDB.Get(ctx, sessionKey).Result()
	if err != nil {
		logging.Logger.Sugar().Errorw("[INTERACTIVE_STAGE2] Session not found in cache",
			"session_id", sessionID,
			"error", err,
		)
		return nil, status.Errorf(codes.NotFound,
			"session expired or not found (sessions expire after %d minutes)",
			int(interactiveSessionTTL.Minutes()))
	}

	var session interactiveSession
	if err := json.Unmarshal([]byte(sessionJSON), &session); err != nil {
		logging.Logger.Sugar().Errorw("[INTERACTIVE_STAGE2] Failed to unmarshal session",
			"error", err,
		)
		return nil, status.Error(codes.Internal, "session data corrupted")
	}

	// Delete session cache (one-time use, prevent replay)
	if err := s.RDB.Del(ctx, sessionKey).Err(); err != nil {
		logging.Logger.Sugar().Warnw("[INTERACTIVE_STAGE2] Failed to delete session cache",
			"error", err,
		)
		// Non-fatal: Continue with processing
	}

	// ========================================================================
	// Phase 2: Handle User Decision
	// ========================================================================
	startTime := time.Now()

	if !approved {
		// User declined web research → Return cached preview as final answer
		logging.Logger.Sugar().Infow("✅ [INTERACTIVE_STAGE2_COMPLETE] User declined web research, using preview",
			"session_id", sessionID,
		)

		return &pb.QueryResponse{
			AnswerText:           session.PreviewAnswer,
			RetrievedDocs:        session.LocalDocs,
			SessionId:            sessionID,
			TotalTokens:          0,
			TokensPerSecond:      0,
			GenerationTimeMs:     0,
			PreviewAnswer:        session.PreviewAnswer,
			Coverage:             session.Coverage,
			WebOpportunities:     session.Opportunities,
			RecommendWebResearch: session.Recommend,
			CoverageExplanation:  session.Explanation,
			Stage:                2, // Stage 2: Final answer (local-only)
		}, nil
	}

	// ========================================================================
	// Phase 3: Execute Web Research + Full Generation
	// ========================================================================
	// User approved web research → Execute full Ask pipeline with web augmentation
	logging.Logger.Sugar().Infow("[INTERACTIVE_STAGE2] User approved web research, executing full pipeline",
		"session_id", sessionID,
	)

	// Create new QueryRequest with web research enabled (but NOT interactive mode)
	// to avoid infinite recursion
	fullReq := &pb.QueryRequest{
		SessionId:              sessionID,
		QueryText:              session.Query,
		TopK:                   session.TopK,
		MaxTokens:              session.MaxTokens,
		Mode:                   session.Mode,
		InteractiveWebResearch: false, // CRITICAL: Disable interactive mode for Stage 2
	}

	// Call normal Ask() which will trigger web research if configured
	// The normal Ask() flow will:
	//   1. Classify query
	//   2. Retrieve docs (local + web if enabled)
	//   3. Generate full answer with web-augmented context
	//   4. Return final response
	finalResp, err := s.Ask(ctx, fullReq)
	if err != nil {
		logging.Logger.Sugar().Errorw("[INTERACTIVE_STAGE2] Full generation failed",
			"session_id", sessionID,
			"error", err,
		)
		return nil, status.Errorf(codes.Internal, "web-augmented generation failed: %v", err)
	}

	// Mark response as Stage 2 (final answer with web research)
	finalResp.Stage = 2
	finalResp.GenerationTimeMs = time.Since(startTime).Milliseconds()

	logging.Logger.Sugar().Infow("✅ [INTERACTIVE_STAGE2_COMPLETE] Web-augmented answer generated",
		"session_id", sessionID,
		"total_tokens", finalResp.GetTotalTokens(),
		"elapsed_ms", finalResp.GetGenerationTimeMs(),
	)

	return finalResp, nil
}

func shouldFallbackPreview(err error) bool {
	if err == nil {
		return false
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	if st.Code() != codes.Internal {
		return false
	}
	msg := strings.ToLower(st.Message())
	fallbackIndicators := []string{
		"no worker node selected",
		"no suitable node",
		"no candidates",
		"no workers available",
	}
	for _, indicator := range fallbackIndicators {
		if strings.Contains(msg, indicator) {
			return true
		}
	}
	return false
}

func buildFallbackPreviewAnswer(query string, docs []*pb.Document) string {
	if len(docs) == 0 {
		return fmt.Sprintf("Local preview unavailable (limited local knowledge for \"%s\"). No worker nodes are currently available to summarize the query.", query)
	}

	var builder strings.Builder
	builder.WriteString("Local preview (fallback):\n")

	limit := len(docs)
	if limit > 2 {
		limit = 2
	}

	for i := 0; i < limit; i++ {
		doc := docs[i]
		title := doc.GetDocId()
		if title == "" {
			title = fmt.Sprintf("Document %d", i+1)
		}

		snippet := strings.TrimSpace(doc.GetContent())
		if len(snippet) > 200 {
			snippet = snippet[:200] + "..."
		}

		builder.WriteString(fmt.Sprintf("- %s: %s\n", title, snippet))
	}

	return builder.String()
}
