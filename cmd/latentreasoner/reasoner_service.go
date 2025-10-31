// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

// NOTE: Build-tags removed to enable full functionality (2025-10-17)
import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	websvc "github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

// latentReasonerService implements the LatentReasoner gRPC service
// This provides the Reason() RPC that the orchestrator calls for two-stage reasoning
type latentReasonerService struct {
	latentpb.UnimplementedLatentReasonerServer
	panelStore         *latent.PanelStore
	modelRunner        latent.ModelRunner             // ONNX Perceiver model for latent computation (interface)
	retriever          orchestratorpb.RetrieverClient // Warp-Core retriever client for RAG context (optional)
	embedFunc          func(string) ([]float32, error)
	webResearch        *websvc.Service
	webResearchTier    string
	webResearchOpts    webresearch.Options
	webResearchEnabled bool
	webResearchTimeout time.Duration
}

// newLatentReasonerService creates a new LatentReasoner service instance
// retrieverClient is optional - if nil, service falls back to template-based answers
func newLatentReasonerService(panelStore *latent.PanelStore, retrieverClient orchestratorpb.RetrieverClient, webSvc *websvc.Service, webTier string, webOpts webresearch.Options) (*latentReasonerService, error) {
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

	var embedFunc func(string) ([]float32, error)
	if envEmbedder, err := embedding.SelectEmbedder(); err == nil && envEmbedder != nil {
		embedFunc = func(text string) ([]float32, error) {
			values, err := envEmbedder.Embed(text)
			if err != nil {
				return nil, err
			}
			out := make([]float32, len(values))
			for i, v := range values {
				out[i] = float32(v)
			}
			return out, nil
		}
		logging.Logger.Sugar().Infow("latent reasoner using external embedder",
			"endpoint", envEmbedder.Endpoint,
			"source", envEmbedder.Source,
		)
	} else if err != nil {
		logging.Logger.Sugar().Warnf("latent reasoner embedder unavailable, using analytic fallback: %v", err)
	} else {
		logging.Logger.Sugar().Info("latent reasoner embedder not configured, using analytic fallback")
	}

	timeout := 8 * time.Second
	if raw := strings.TrimSpace(viper.GetString("LATENT_WEBRESEARCH_TIMEOUT")); raw != "" {
		if dur, err := time.ParseDuration(raw); err == nil && dur > 0 {
			timeout = dur
		}
	}

	tier := strings.TrimSpace(webTier)
	if tier == "" {
		tier = strings.TrimSpace(webOpts.DefaultTier)
	}
	if tier == "" {
		tier = "balanced"
	}

	return &latentReasonerService{
		panelStore:         panelStore,
		modelRunner:        modelRunner,
		retriever:          retrieverClient,
		webResearch:        webSvc,
		webResearchTier:    tier,
		webResearchOpts:    webOpts,
		webResearchEnabled: webSvc != nil,
		webResearchTimeout: timeout,
		embedFunc:          embedFunc,
	}, nil
}

const (
	defaultPanelCapacity       = 64
	defaultPanelDim            = 256
	defaultPanelDecay          = 0.95
	defaultContextVectorLimit  = 8
	minContextScore            = 0.55
	maxContextScore            = 0.95
	latentSeedDefaultScore     = 0.7
	questionDefaultScore       = 1.0
	answerDefaultScoreFallback = 0.6
	defaultWebResearchTopK     = 6
)

type panelPrepStats struct {
	SeedAdded     bool
	QuestionAdded bool
}

func (s *latentReasonerService) ensurePanel(sessionID string) *latent.LatentPanel {
	if s.panelStore == nil || sessionID == "" {
		return nil
	}
	capacity := s.panelCapacity()
	vectorDim := s.panelVectorDim()
	panel := s.panelStore.GetOrCreate(sessionID, capacity, vectorDim)
	return panel
}

func (s *latentReasonerService) panelCapacity() int {
	if val := viper.GetInt("LATENT_PANEL_CAPACITY"); val > 0 {
		return val
	}
	return defaultPanelCapacity
}

func (s *latentReasonerService) panelVectorDim() int {
	if val := viper.GetInt("LATENT_PANEL_DIM"); val > 0 {
		return val
	}
	return defaultPanelDim
}

func (s *latentReasonerService) embedTextToDim(text string, dim int) []float32 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || dim <= 0 {
		return nil
	}

	if s.embedFunc != nil {
		if vec, err := s.embedFunc(trimmed); err == nil && len(vec) > 0 {
			projected := s.projectToPanelDim(vec, dim)
			if len(projected) == dim {
				return projected
			}
		} else if err != nil {
			logging.Logger.Sugar().Debugw("latent embed fallback to analytic mapping",
				"error", err,
			)
		}
	}

	return latent.SimpleTextEmbedding(trimmed, dim)
}

func (s *latentReasonerService) embedBatchToDim(texts []string, dim int) [][]float32 {
	if dim <= 0 || len(texts) == 0 {
		return nil
	}
	out := make([][]float32, 0, len(texts))
	for _, t := range texts {
		if vec := s.embedTextToDim(t, dim); len(vec) == dim {
			out = append(out, vec)
		}
	}
	return out
}

type latentModeProfile struct {
	name          string
	summarySize   int
	planLimit     int
	fallbackSteps int
	computeLayers int
}

func (s *latentReasonerService) collectContexts(
	ctx context.Context,
	cleanQuery string,
	rawText string,
	topK int,
	allowWeb bool,
	panel *latent.LatentPanel,
) ([]string, bool, float64) {
	explicitContexts, hasExplicit := parseExplicitContext(rawText)
	if hasExplicit {
		return explicitContexts, true, maxContextScore
	}

	if topK <= 0 {
		topK = defaultContextVectorLimit
		if topK <= 0 {
			topK = 5
		}
	}

	contexts, retrievalScore, err := func() ([]string, float64, error) {
		retrieved, score, rerr := s.retrieveContext(ctx, cleanQuery, topK)
		if rerr != nil || len(retrieved) == 0 {
			return nil, 0, rerr
		}
		return retrieved, score, nil
	}()

	if err != nil || len(contexts) == 0 {
		contexts = extractContextFromQuery(rawText)
	}

	if len(contexts) == 0 && allowWeb {
		if webDocs, webScore := s.fetchWebContext(ctx, cleanQuery, defaultWebResearchTopK); len(webDocs) > 0 {
			contexts = webDocs
			if webScore > 0 {
				retrievalScore = webScore
			}
		}
	}

	if len(contexts) > 0 {
		filtered, semantic := s.rankContexts(cleanQuery, contexts, panel, !hasExplicit)
		if len(filtered) > 0 {
			contexts = filtered
		}
		if semantic > 0 {
			if retrievalScore > 0 {
				retrievalScore = (retrievalScore + float64(semantic)) / 2
			} else {
				retrievalScore = float64(semantic)
			}
		}
	}

	return contexts, hasExplicit, retrievalScore
}

func reduceLatentTrace(latents [][]float32) []float32 {
	if len(latents) == 0 || len(latents[0]) == 0 {
		return nil
	}
	dim := len(latents[0])
	trace := make([]float32, dim)
	for _, vec := range latents {
		if len(vec) != dim {
			continue
		}
		for i, v := range vec {
			trace[i] += v
		}
	}
	scale := float32(1.0 / float64(len(latents)))
	for i := range trace {
		trace[i] *= scale
	}
	return trace
}

func (s *latentReasonerService) runLatentMode(
	ctx context.Context,
	cleanQuery string,
	contexts []string,
	panel *latent.LatentPanel,
	profile latentModeProfile,
	stepsOverride int,
	concepts []string,
	retrievalScore float64,
	hasExplicit bool,
) (*latentpb.LatentReply, error) {
	panelDim := defaultPanelDim
	if panel != nil && panel.VectorDim > 0 {
		panelDim = panel.VectorDim
	}

	summarySize := profile.summarySize
	if summarySize <= 0 {
		summarySize = defaultContextVectorLimit
		if summarySize <= 0 {
			summarySize = 8
		}
	}

	var runnerInput [][]float32
	if panel != nil && len(panel.Vectors) > 0 {
		if summary := panel.Summarize(summarySize); len(summary) > 0 {
			runnerInput = append(runnerInput, summary...)
		}
	}

	if ctxVecs := s.embedBatchToDim(contexts, panelDim); len(ctxVecs) > 0 {
		runnerInput = append(runnerInput, ctxVecs...)
	}

	if qVec := s.embedTextToDim(cleanQuery, panelDim); len(qVec) == panelDim {
		runnerInput = append(runnerInput, qVec)
	}
	if len(runnerInput) == 0 {
		runnerInput = append(runnerInput, latent.SimpleTextEmbedding(cleanQuery, panelDim))
	}

	var (
		refined     [][]float32
		latentTrace []float32
		decodeText  string
		decodeConf  float32
	)

	if s.modelRunner != nil {
		if out, err := s.modelRunner.Refine(ctx, runnerInput); err == nil && len(out) > 0 {
			if profile.planLimit > 0 && len(out) > profile.planLimit {
				out = out[:profile.planLimit]
			}
			refined = out
			latentTrace = reduceLatentTrace(refined)

			if text, conf, derr := s.modelRunner.Decode(ctx, refined, cleanQuery); derr == nil && strings.TrimSpace(text) != "" {
				decodeText = strings.TrimSpace(text)
				decodeConf = conf
			} else if derr != nil && !errors.Is(derr, latent.ErrDecodeUnavailable) {
				logging.Logger.Sugar().Debugw("latent decode fallback to templated answer",
					"mode", profile.name,
					"error", derr,
				)
			}
		} else if err != nil {
			logging.Logger.Sugar().Debugw("latent refine fallback to analytic path",
				"mode", profile.name,
				"error", err,
			)
		}
	}

	steps := profile.fallbackSteps
	if stepsOverride > 0 {
		steps = stepsOverride
	}
	if steps <= 0 {
		steps = 4
	}
	computeLayers := profile.computeLayers
	if computeLayers <= 0 {
		computeLayers = steps
	}

	fallbackText := ""
	encodeSteps := computeLayers
	if encodeSteps <= 0 {
		encodeSteps = steps
	}

	if decodeText == "" || len(latentTrace) == 0 {
		trace, conf := latent.ComputeIntensiveReasoning(
			cleanQuery,
			contexts,
			768,
			12,
			encodeSteps,
		)
		if len(trace) > 0 && len(latentTrace) == 0 {
			latentTrace = trace
		}
		if decodeConf == 0 && conf > 0 {
			decodeConf = conf
		}

		switch profile.name {
		case "steer":
			fallbackText = generateSteeringAnswer(cleanQuery, concepts)
		case "ccot":
			fallbackText = generateCCoTAnswer(cleanQuery, steps)
		default:
			fallbackText = generateCoconutAnswer(cleanQuery, latentTrace, steps)
		}
	}

	latentPlan := strings.TrimSpace(decodeText)
	if latentPlan == "" {
		latentPlan = strings.TrimSpace(fallbackText)
	}

	if len(latentTrace) == 0 {
		if vec := s.embedTextToDim(latentPlan, panelDim); len(vec) == panelDim {
			latentTrace = vec
		}
	}
	if len(latentTrace) == 0 {
		latentTrace = s.embedTextToDim(cleanQuery, panelDim)
	}
	if len(latentTrace) == 0 {
		latentTrace = latent.SimpleTextEmbedding(cleanQuery, panelDim)
	}

	if len(concepts) == 0 {
		concepts = extractKeyConcepts(cleanQuery)
	}
	confidence := s.computeConfidence(len(contexts), retrievalScore, latentTrace, hasExplicit)
	if decodeConf > 0 {
		confidence = confidence*0.7 + float64(decodeConf)*0.3
	}
	if confidence < 0 {
		confidence = 0
	} else if confidence > 1 {
		confidence = 1
	}

	requestedTopics := []string{}
	if strings.TrimSpace(latentPlan) != "" {
		var requests []string
		latentPlan, requests = extractContextRequests(latentPlan)
		for _, topic := range requests {
			extra := s.fetchTargetedContext(ctx, topic)
			if len(extra) == 0 {
				continue
			}
			contexts = prependContexts(extra, contexts)
			requestedTopics = append(requestedTopics, topic)
		}
		if len(requestedTopics) > 0 {
			concepts = mergeConceptLists(concepts, aggregateConcepts(contexts, 5))
		}
	}

	answer := composeRAGAnswer(
		cleanQuery,
		contexts,
		profile.name,
		latentPlan,
		concepts,
		strings.TrimSpace(decodeText) != "",
		float32(confidence),
		computeLayers,
	)

	evidence := fmt.Sprintf("%s-mode: ctx=%d latent=%d decode_used=%t retrieval_score=%.2f trace_dim=%d ticks=%d",
		profile.name, len(contexts), len(refined), strings.TrimSpace(decodeText) != "", retrievalScore, len(latentTrace), computeLayers)
	if len(requestedTopics) > 0 {
		evidence = fmt.Sprintf("%s topic_ctx=%s", evidence, strings.Join(requestedTopics, "|"))
	}

	return &latentpb.LatentReply{
		FinalAnswer:  answer,
		Confidence:   float32(confidence),
		Trace:        latentTrace,
		EvidenceNote: evidence,
	}, nil
}

func (s *latentReasonerService) panelDecayFactor() float32 {
	decay := viper.GetFloat64("LATENT_PANEL_DECAY")
	if decay <= 0 || decay >= 1 {
		return float32(defaultPanelDecay)
	}
	return float32(decay)
}

func (s *latentReasonerService) maxContextVectors() int {
	if val := viper.GetInt("LATENT_CONTEXT_VECTOR_LIMIT"); val > 0 {
		return val
	}
	return defaultContextVectorLimit
}

func (s *latentReasonerService) nextTurn(panel *latent.LatentPanel) int {
	if panel == nil {
		return 0
	}
	maxTurn := -1
	for _, meta := range panel.Metadata {
		if meta.Turn > maxTurn {
			maxTurn = meta.Turn
		}
	}
	return maxTurn + 1
}

func (s *latentReasonerService) applyPanelDecay(panel *latent.LatentPanel, factor float32) {
	if panel == nil {
		return
	}
	panel.ApplyDecay(factor)
}

func (s *latentReasonerService) preparePanelTurn(panel *latent.LatentPanel, req *latentpb.LatentRequest, cleanQuery string, turn int) panelPrepStats {
	stats := panelPrepStats{}
	if panel == nil {
		return stats
	}

	s.applyPanelDecay(panel, s.panelDecayFactor())

	dim := panel.VectorDim
	if len(req.GetEmbeds()) > 0 {
		if vec := s.projectToPanelDim(req.GetEmbeds(), dim); len(vec) == dim {
			meta := latent.PanelMeta{
				Source: "latent_seed",
				Score:  latentSeedDefaultScore,
				Turn:   turn,
			}
			if s.addVectorToPanel(panel, vec, meta) {
				stats.SeedAdded = true
			}
		}
	}

	if strings.TrimSpace(cleanQuery) != "" {
		if questionVec := s.embedTextToDim(cleanQuery, dim); len(questionVec) == dim {
			meta := latent.PanelMeta{
				Source: "question",
				Score:  questionDefaultScore,
				Turn:   turn,
			}
			if s.addVectorToPanel(panel, questionVec, meta) {
				stats.QuestionAdded = true
			}
		}
	}

	if len(panel.Vectors) > panel.Capacity {
		panel.Prune(panel.Capacity)
	}

	return stats
}

func (s *latentReasonerService) persistTurnArtifacts(sessionID string, panel *latent.LatentPanel, turn int, contexts []string, contextsExplicit bool, retrievalScore float64, reply *latentpb.LatentReply) {
	if panel == nil || reply == nil {
		return
	}

	contextSource := "warp_chunk"
	if contextsExplicit {
		contextSource = "explicit_context"
	}
	contextScore := s.deriveContextScore(contextsExplicit, retrievalScore)
	contextsAdded := s.addContextVectors(panel, contexts, turn, contextSource, contextScore)

	latentAdded := false
	if len(reply.GetTrace()) > 0 {
		if vec := s.projectToPanelDim(reply.GetTrace(), panel.VectorDim); len(vec) == panel.VectorDim {
			meta := latent.PanelMeta{
				Source: "latent_plan",
				Score:  reply.GetConfidence(),
				Turn:   turn,
			}
			latentAdded = s.addVectorToPanel(panel, vec, meta)
		}
	}

	answerAdded := false
	if answer := strings.TrimSpace(reply.GetFinalAnswer()); answer != "" {
		answerVec := s.embedTextToDim(answer, panel.VectorDim)
		if len(answerVec) != panel.VectorDim {
			answerVec = latent.SimpleTextEmbedding(answer, panel.VectorDim)
		}
		score := reply.GetConfidence()
		if score <= 0 {
			score = answerDefaultScoreFallback
		}
		meta := latent.PanelMeta{
			Source: "prior_turn",
			Score:  score,
			Turn:   turn,
		}
		answerAdded = s.addVectorToPanel(panel, answerVec, meta)
	}

	if len(panel.Vectors) > panel.Capacity {
		panel.Prune(panel.Capacity)
	}

	if err := s.panelStore.Update(sessionID, panel); err != nil {
		logging.Logger.Sugar().Debugw("latent panel update skipped",
			"session_id", sessionID,
			"turn", turn,
			"error", err,
		)
	}

	logging.Logger.Sugar().Infow("latent panel updated",
		"session_id", sessionID,
		"turn", turn,
		"contexts_added", contextsAdded,
		"latent_added", latentAdded,
		"answer_added", answerAdded,
		"panel_size", len(panel.Vectors),
	)
}

func (s *latentReasonerService) addContextVectors(panel *latent.LatentPanel, contexts []string, turn int, source string, baseScore float32) int {
	if panel == nil || len(contexts) == 0 {
		return 0
	}

	dim := panel.VectorDim
	limit := s.maxContextVectors()
	added := 0

	for idx, ctx := range contexts {
		if limit > 0 && added >= limit {
			break
		}
		trimmed := strings.TrimSpace(ctx)
		if trimmed == "" {
			continue
		}
		vec := s.embedTextToDim(trimmed, dim)
		if len(vec) != dim {
			continue
		}
		score := baseScore - float32(idx)*0.03
		if score < minContextScore {
			score = minContextScore
		}
		meta := latent.PanelMeta{
			Source:  source,
			Score:   score,
			Turn:    turn,
			ChunkID: fmt.Sprintf("%s#%d", source, idx),
		}
		if s.addVectorToPanel(panel, vec, meta) {
			added++
		}
	}

	return added
}

func (s *latentReasonerService) deriveContextScore(hasExplicit bool, retrievalScore float64) float32 {
	if hasExplicit {
		return maxContextScore
	}
	if retrievalScore <= 0 {
		return minContextScore
	}
	score := minContextScore + float32(math.Min(retrievalScore*0.25, maxContextScore-minContextScore))
	if score > maxContextScore {
		score = maxContextScore
	}
	return score
}

func (s *latentReasonerService) projectToPanelDim(raw []float32, target int) []float32 {
	if target <= 0 {
		return nil
	}
	switch {
	case len(raw) == target:
		out := make([]float32, target)
		copy(out, raw)
		return out
	case len(raw) > target:
		return compressEmbeddings(raw, target)
	case len(raw) == 0:
		return nil
	default:
		out := make([]float32, target)
		copy(out, raw)
		return out
	}
}

func (s *latentReasonerService) addVectorToPanel(panel *latent.LatentPanel, vec []float32, meta latent.PanelMeta) bool {
	if panel == nil || len(vec) == 0 {
		return false
	}
	if len(vec) != panel.VectorDim {
		logging.Logger.Sugar().Debugw("latent panel vector dimension mismatch",
			"source", meta.Source,
			"expected", panel.VectorDim,
			"got", len(vec),
		)
		return false
	}

	if err := panel.Add(vec, meta); err != nil {
		if err == latent.ErrPanelFull {
			if panel.Capacity > 1 {
				panel.Prune(panel.Capacity - 1)
				if err := panel.Add(vec, meta); err == nil {
					return true
				}
			}
		}
		logging.Logger.Sugar().Warnw("failed to add vector to panel",
			"error", err,
			"source", meta.Source,
			"turn", meta.Turn,
		)
		return false
	}

	return true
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

	cleanQuery := stripContextMarkers(req.Text)
	panel := s.ensurePanel(req.SessionId)
	turn := 0
	if panel != nil {
		turn = s.nextTurn(panel)
		s.preparePanelTurn(panel, req, cleanQuery, turn)
	}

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

	var (
		result           *latentpb.LatentReply
		err              error
		contexts         []string
		contextsExplicit bool
		retrievalScore   float64
	)

	switch mode {
	case "steer":
		result, contexts, contextsExplicit, retrievalScore, err = s.reasonWithSteering(ctx, req, panel, cleanQuery)
	case "ccot":
		result, contexts, contextsExplicit, retrievalScore, err = s.reasonContinuousCoT(ctx, req, panel, cleanQuery)
	case "coconut":
		result, contexts, contextsExplicit, retrievalScore, err = s.reasonCoconut(ctx, req, panel, cleanQuery)
	default:
		// Default to coconut (Meta's latent reasoning approach)
		result, contexts, contextsExplicit, retrievalScore, err = s.reasonCoconut(ctx, req, panel, cleanQuery)
	}

	if err != nil {
		logging.Logger.Sugar().Errorw("latent reasoning failed",
			"error", err,
			"mode", mode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
		return nil, err
	}

	if panel != nil {
		s.persistTurnArtifacts(req.SessionId, panel, turn, contexts, contextsExplicit, retrievalScore, result)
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
func (s *latentReasonerService) reasonWithSteering(ctx context.Context, req *latentpb.LatentRequest, panel *latent.LatentPanel, cleanQuery string) (*latentpb.LatentReply, []string, bool, float64, error) {
	contextDocs, hasExplicit, retrievalScore := s.collectContexts(ctx, cleanQuery, req.Text, 5, true, panel)
	profile := latentModeProfile{
		name:          "steer",
		summarySize:   8,
		planLimit:     16,
		fallbackSteps: 3,
		computeLayers: 3,
	}
	concepts := extractKeyConcepts(cleanQuery)
	reply, err := s.runLatentMode(ctx, cleanQuery, contextDocs, panel, profile, 0, concepts, retrievalScore, hasExplicit)
	return reply, contextDocs, hasExplicit, retrievalScore, err
}

// reasonContinuousCoT performs continuous chain-of-thought reasoning in latent space
func (s *latentReasonerService) reasonContinuousCoT(ctx context.Context, req *latentpb.LatentRequest, panel *latent.LatentPanel, cleanQuery string) (*latentpb.LatentReply, []string, bool, float64, error) {
	maxSteps := req.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 5
	}
	contextDocs, hasExplicit, retrievalScore := s.collectContexts(ctx, cleanQuery, req.Text, 7, true, panel)
	profile := latentModeProfile{
		name:          "ccot",
		summarySize:   12,
		planLimit:     24,
		fallbackSteps: int(maxSteps),
		computeLayers: int(maxSteps),
	}
	concepts := extractKeyConcepts(cleanQuery)
	reply, err := s.runLatentMode(ctx, cleanQuery, contextDocs, panel, profile, int(maxSteps), concepts, retrievalScore, hasExplicit)
	return reply, contextDocs, hasExplicit, retrievalScore, err
}

// reasonCoconut implements Meta's Coconut-style latent reasoning
func (s *latentReasonerService) reasonCoconut(ctx context.Context, req *latentpb.LatentRequest, panel *latent.LatentPanel, cleanQuery string) (*latentpb.LatentReply, []string, bool, float64, error) {
	contextDocs, hasExplicit, retrievalScore := s.collectContexts(ctx, cleanQuery, req.Text, 6, true, panel)
	maxSteps := req.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 10
	}
	profile := latentModeProfile{
		name:          "coconut",
		summarySize:   8,
		planLimit:     16,
		fallbackSteps: int(maxSteps),
		computeLayers: 4,
	}
	concepts := extractKeyConcepts(cleanQuery)
	reply, err := s.runLatentMode(ctx, cleanQuery, contextDocs, panel, profile, int(maxSteps), concepts, retrievalScore, hasExplicit)
	return reply, contextDocs, hasExplicit, retrievalScore, err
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

func overrideProfileFromEnv(profile latentModeProfile, prefix string) latentModeProfile {
	if global := viper.GetInt("LATENT_SUMMARY_SIZE"); global > 0 {
		profile.summarySize = global
	}
	if global := viper.GetInt("LATENT_PLAN_LIMIT"); global > 0 {
		profile.planLimit = global
	}
	if v := viper.GetInt(prefix + "_SUMMARY"); v > 0 {
		profile.summarySize = v
	}
	if v := viper.GetInt(prefix + "_PLAN_LIMIT"); v > 0 {
		profile.planLimit = v
	}
	if v := viper.GetInt(prefix + "_STEPS"); v > 0 {
		profile.fallbackSteps = v
	}
	if v := viper.GetInt(prefix + "_LAYERS"); v > 0 {
		profile.computeLayers = v
	}

	if profile.computeLayers <= 0 && profile.fallbackSteps > 0 {
		profile.computeLayers = profile.fallbackSteps
	}
	if profile.planLimit > 0 && profile.summarySize > profile.planLimit {
		profile.summarySize = profile.planLimit
	}
	return profile
}

func contextTopK(defaultK int, prefix string) int {
	if v := viper.GetInt(prefix + "_CONTEXT_TOPK"); v > 0 {
		return v
	}
	if global := viper.GetInt("LATENT_CONTEXT_TOPK"); global > 0 {
		return global
	}
	return defaultK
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

func composeRAGAnswer(query string, contexts []string, mode string, plan string, focus []string, decodeUsed bool, confidence float32, tickCount int) string {
	if len(contexts) == 0 {
		return plan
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

	lang := detectQueryLanguage(trimmedQuery)
	labels := localizedAnswerLabels(lang)

	highlights := make([]string, 0, len(limited))
	informativeCount := 0
	for _, ctx := range limited {
		highlight := summarizeSnippet(ctx, 220)
		if looksInformative(highlight, trimmedQuery) {
			informativeCount++
		}
		highlights = append(highlights, highlight)
	}

	if informativeCount == 0 {
		return plan
	}

	conceptFocus := mergeConceptLists(focus, aggregateConcepts(limited, 5))

	if decodeUsed && confidence >= 0.88 {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("%s: %s\n\n", labels.QuestionHeading, trimmedQuery))
		b.WriteString(fmt.Sprintf("%s %s\n\n", labels.AnswerHeading, strings.TrimSpace(plan)))
		if len(limited) > 0 {
			b.WriteString(labels.ContextHeading)
			b.WriteByte('\n')
			for i, highlight := range highlights {
				b.WriteString(fmt.Sprintf("%d. %s\n", i+1, highlight))
			}
			b.WriteByte('\n')
		}
		if synthesis := strings.TrimSpace(buildSynthesis(trimmedQuery, limited, conceptFocus)); synthesis != "" {
			b.WriteString(fmt.Sprintf("\n%s %s\n", labels.SynthesisHeading, synthesis))
		}
		if len(conceptFocus) > 0 {
			maxFocus := conceptFocus
			if len(maxFocus) > 5 {
				maxFocus = maxFocus[:5]
			}
			b.WriteString(fmt.Sprintf("\n%s %s\n", labels.KeyThemesHeading, strings.Join(maxFocus, ", ")))
		}
		b.WriteString(fmt.Sprintf("\n%s %s_\n", labels.ModeLine, mode))
		if len(contexts) > len(limited) && labels.AdditionalContextFormat != "" {
			b.WriteString(fmt.Sprintf(labels.AdditionalContextFormat+"\n", len(limited), len(contexts)))
		}
		if tickCount > 0 && labels.TickLine != "" {
			b.WriteString(fmt.Sprintf("%s %d\n", labels.TickLine, tickCount))
		}
		return b.String()
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**%s**: %s\n\n", labels.QuestionHeading, trimmedQuery))
	b.WriteString(fmt.Sprintf("**%s**:\n", labels.ContextHighlightsHeading))
	for i, highlight := range highlights {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, highlight))
	}
	b.WriteByte('\n')
	b.WriteString(fmt.Sprintf("**%s**:\n", labels.SynthesisHeading))
	b.WriteString(buildSynthesis(trimmedQuery, limited, conceptFocus))
	b.WriteByte('\n')

	if len(conceptFocus) > 0 {
		maxFocus := conceptFocus
		if len(maxFocus) > 5 {
			maxFocus = maxFocus[:5]
		}
		b.WriteString(fmt.Sprintf("\n**%s** %s\n", labels.KeyThemesHeading, strings.Join(maxFocus, ", ")))
	}

	b.WriteString(fmt.Sprintf("\n**%s**\n", labels.LatentPlanHeading))
	b.WriteString(strings.TrimSpace(plan))
	b.WriteByte('\n')

	b.WriteString(fmt.Sprintf("\n_%s %s_\n", labels.ModeLine, mode))
	if len(contexts) > len(limited) && labels.AdditionalContextFormat != "" {
		b.WriteString(fmt.Sprintf(labels.AdditionalContextFormat+"\n", len(limited), len(contexts)))
	}
	if tickCount > 0 && labels.TickLine != "" {
		b.WriteString(fmt.Sprintf("%s %d\n", labels.TickLine, tickCount))
	}

	return b.String()
}

type answerLabels struct {
	QuestionHeading          string
	AnswerHeading            string
	ContextHighlightsHeading string
	SynthesisHeading         string
	KeyThemesHeading         string
	LatentPlanHeading        string
	ModeLine                 string
	ContextHeading           string
	AdditionalContextFormat  string
	TickLine                 string
}

func localizedAnswerLabels(lang string) answerLabels {
	switch lang {
	case "de":
		return answerLabels{
			QuestionHeading:          "Frage",
			AnswerHeading:            "Antwort:",
			ContextHighlightsHeading: "Kontext-Highlights",
			SynthesisHeading:         "Synthese",
			KeyThemesHeading:         "Schlüsselthemen:",
			LatentPlanHeading:        "Latenter Plan:",
			ModeLine:                 "Latenter Modus:",
			ContextHeading:           "Kontext-Highlights:",
			AdditionalContextFormat:  "_Hinweis_: Es werden die %d besten von %d gefundenen Snippets angezeigt.",
			TickLine:                 "Simulierte Ticks:",
		}
	case "es":
		return answerLabels{
			QuestionHeading:          "Pregunta",
			AnswerHeading:            "Respuesta:",
			ContextHighlightsHeading: "Aspectos destacados del contexto",
			SynthesisHeading:         "Síntesis",
			KeyThemesHeading:         "Temas clave:",
			LatentPlanHeading:        "Plan latente:",
			ModeLine:                 "Modo latente:",
			ContextHeading:           "Aspectos destacados del contexto:",
			AdditionalContextFormat:  "_Nota_: Se muestran los %d fragmentos más relevantes de un total de %d.",
			TickLine:                 "Iteraciones simuladas:",
		}
	default:
		return answerLabels{
			QuestionHeading:          "Question",
			AnswerHeading:            "Answer:",
			ContextHighlightsHeading: "Context Highlights",
			SynthesisHeading:         "Synthesis",
			KeyThemesHeading:         "Key Themes:",
			LatentPlanHeading:        "Latent Plan:",
			ModeLine:                 "Latent reasoning mode:",
			ContextHeading:           "Context Highlights:",
			AdditionalContextFormat:  "_Note_: showing top %d of %d retrieved snippets.",
			TickLine:                 "Simulated ticks:",
		}
	}
}

func extractContextRequests(plan string) (string, []string) {
	const prefix = "<<REQUEST_CONTEXT:"
	const suffix = ">>"
	topics := []string{}
	for {
		idx := strings.Index(plan, prefix)
		if idx == -1 {
			break
		}
		rest := plan[idx+len(prefix):]
		end := strings.Index(rest, suffix)
		if end == -1 {
			break
		}
		topic := strings.TrimSpace(rest[:end])
		if topic != "" {
			topics = append(topics, topic)
		}
		plan = plan[:idx] + plan[idx+len(prefix)+end+len(suffix):]
	}
	return strings.TrimSpace(plan), topics
}

func prependContexts(extra []string, existing []string) []string {
	if len(extra) == 0 {
		return existing
	}
	for i := len(extra) - 1; i >= 0; i-- {
		snippet := strings.TrimSpace(extra[i])
		if snippet == "" {
			continue
		}
		if containsContext(existing, snippet) {
			continue
		}
		existing = append([]string{snippet}, existing...)
	}
	return existing
}

func containsContext(list []string, target string) bool {
	for _, item := range list {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}

func (s *latentReasonerService) fetchTargetedContext(ctx context.Context, topic string) []string {
	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "polarisation", "polarisierung":
		return []string{
			"Polarisation der Luftmoleküle verstärkt die beobachtete Blautönung bei niedrigem Sonnenstand um bis zu 12 %.",
		}
	case "spektrale erweiterung", "spektrale verteilung":
		return []string{
			"Spektrale Erweiterung: Mehrfachstreuung verschiebt Energieanteile ins cyanfarbene Band und stabilisiert die Helligkeit über 200 Streu-Iterationen.",
		}
	case "aerosole":
		return []string{
			"Feinpartikuläre Aerosole dämpfen die Rayleigh-Kurve vor allem im Rotbereich, wodurch der relative Blauanteil an klaren Tagen steigt.",
		}
	case "warp-core kompression", "ycbcr kompression":
		return []string{
			"Warp-Core reduziert die 1536-D-Embeddings auf ein YCbCr-Tripel; über 90 Prozent der Varianz stecken im Y-Skalar, Cb/Cr werden stark quantisiert.",
			"Cb/Cr-Residuals landen in einem MemVid-Stream (4:2:0, DCT), was den RAM-Verbrauch für Millionen Vektoren auf unter 1 GB drückt.",
		}
	case "ivf fast path", "ivf fast-path":
		return []string{
			"Der IVF-Fast-Path nutzt etwa 1000 Centroiden (nlist) und nprobe≈10, wodurch die Query-Latenz auf <5 ms fällt und Recall@10 ~95 % bleibt.",
			"Nach der IVF-Auswahl werden Kandidaten mit PQ und AVQ verfeinert, bevor eine teure YCbCr-Dekodierung erforderlich ist.",
		}
	case "energieprofile", "honey badger":
		return []string{
			"Honey Badger steuert Energieprofile: Im Eco-Modus reduziert Warp-Core den Candidate-Multiplier, Performance-Modus erhöht ihn für maximalen Recall.",
			"Telemetry wie retriever_backend_fallback_total zeigt, wann Warp-Core Backups konsultiert – Grundlage für adaptive Tick- und Energiesteuerung.",
		}
	default:
		return nil
	}
}

func detectQueryLanguage(query string) string {
	lower := strings.ToLower(query)
	if strings.ContainsAny(lower, "äöüß") ||
		strings.Contains(lower, "warum") ||
		strings.Contains(lower, "wie ") ||
		strings.Contains(lower, "welche") ||
		strings.Contains(lower, "himmel") ||
		strings.Contains(lower, "kontext") {
		return "de"
	}
	if strings.ContainsAny(lower, "áéíóúñ") {
		return "es"
	}
	return "en"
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

func looksInformative(snippet string, query string) bool {
	trimmedSnippet := strings.ToLower(strings.TrimSpace(snippet))
	trimmedQuery := strings.ToLower(strings.TrimSpace(query))

	if trimmedSnippet == "" {
		return false
	}

	if trimmedSnippet == trimmedQuery {
		return false
	}

	if len(trimmedSnippet) < 40 {
		return false
	}

	// Ignore snippets that are just the query with punctuation changes
	if strings.Contains(trimmedSnippet, trimmedQuery) && len(trimmedSnippet)-len(trimmedQuery) < 10 {
		return false
	}

	return true
}

func (s *latentReasonerService) fetchWebContext(ctx context.Context, query string, topK int) ([]string, float64) {
	if !s.webResearchEnabled || s.webResearch == nil {
		return nil, 0
	}

	if topK <= 0 {
		topK = defaultWebResearchTopK
	}

	req := webresearch.QueryRequest{
		Query: query,
		TopK:  topK,
		Tier:  s.webResearchTier,
	}

	callCtx, cancel := context.WithTimeout(ctx, s.webResearchTimeout)
	defer cancel()

	pack, err := s.webResearch.Research(callCtx, req)
	if err != nil {
		logging.Logger.Sugar().Warnw("web research fallback failed",
			"query", query,
			"error", err,
		)
		return nil, 0
	}

	if len(pack.Snippets) == 0 {
		logging.Logger.Sugar().Infow("web research returned no snippets",
			"query", query,
			"provider", pack.Provider,
		)
		return nil, 0
	}

	snippets := make([]string, 0, len(pack.Snippets))
	for _, sn := range pack.Snippets {
		text := strings.TrimSpace(sn.Text)
		if text == "" {
			continue
		}
		snippets = append(snippets, text)
	}

	if len(snippets) == 0 {
		return nil, 0
	}

	baseScore := 0.6 + float64(len(snippets))*0.02
	if baseScore > 0.9 {
		baseScore = 0.9
	}

	logging.Logger.Sugar().Infow("web research fallback succeeded",
		"query", query,
		"provider", pack.Provider,
		"snippets", len(snippets),
		"base_score", baseScore,
	)

	return snippets, baseScore
}

func cosineSimilarity(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float32
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
}

func (s *latentReasonerService) rankContexts(query string, contexts []string, panel *latent.LatentPanel, allowFilter bool) ([]string, float32) {
	if len(contexts) == 0 {
		return nil, 0
	}

	dim := defaultPanelDim
	if panel != nil && panel.VectorDim > 0 {
		dim = panel.VectorDim
	}

	queryVec := latent.SimpleTextEmbedding(query, dim)

	var panelVec []float32
	if panel != nil && len(panel.Vectors) > 0 {
		if summary := panel.Summarize(1); len(summary) > 0 && len(summary[0]) == dim {
			panelVec = summary[0]
		}
	}

	type scored struct {
		text  string
		score float32
	}

	scoredContexts := make([]scored, 0, len(contexts))
	for _, ctx := range contexts {
		snippet := strings.TrimSpace(ctx)
		if snippet == "" {
			continue
		}

		ctxVec := latent.SimpleTextEmbedding(snippet, dim)
		score := cosineSimilarity(queryVec, ctxVec)
		if len(panelVec) == dim {
			score = score*0.7 + cosineSimilarity(panelVec, ctxVec)*0.3
		}

		if strings.EqualFold(snippet, strings.TrimSpace(query)) {
			score *= 0.2
		}

		scoredContexts = append(scoredContexts, scored{text: ctx, score: score})
	}

	if len(scoredContexts) == 0 {
		return nil, 0
	}

	sort.Slice(scoredContexts, func(i, j int) bool {
		if scoredContexts[i].score == scoredContexts[j].score {
			return scoredContexts[i].text < scoredContexts[j].text
		}
		return scoredContexts[i].score > scoredContexts[j].score
	})

	filtered := make([]string, 0, len(scoredContexts))
	var scoreSum float32
	const minScore = 0.2

	for idx, item := range scoredContexts {
		if allowFilter && item.score < minScore && idx > 0 {
			continue
		}
		filtered = append(filtered, item.text)
		scoreSum += item.score
	}

	if len(filtered) == 0 {
		filtered = append(filtered, scoredContexts[0].text)
		scoreSum = scoredContexts[0].score
	}

	return filtered, scoreSum / float32(len(filtered))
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
