//go:build deprecated_llmd_api

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
)

var (
	ErrQueryNotComplex  = errors.New("query not complex enough for parallel orchestration")
	ErrWebResearchNA    = errors.New("web research not available")
	ErrLatentReasonerNA = errors.New("latent reasoner not available")
)

// ParallelTask represents a sub-task that can be executed concurrently
type ParallelTask struct {
	ID           string
	Type         string // "warp_retrieval", "web_research", "latent_reasoning", "sub_query"
	Query        string
	TopK         int
	Mode         string // For latent reasoning
	QueryType    QueryType
	Sampling     SamplingParams
	SystemSuffix string
	DependsOn    []string
	Result       any
	Error        error
	Duration     time.Duration
	StartTime    time.Time
	CompletedAt  time.Time
}

// ParallelOrchestrationResult combines results from parallel execution
type ParallelOrchestrationResult struct {
	WarpDocs        []*pb.Document
	WebContext      *webresearch.ContextPack
	LatentResults   []*latentpb.LatentReply
	SubQueryResults []string
	TotalDuration   time.Duration
	TasksExecuted   int
	TasksSucceeded  int
	TasksFailed     int
}

// analyzeQueryComplexity determines if a query needs parallel orchestration
func (s *Server) analyzeQueryComplexity(query string) (complex bool, reason string, subQuestions []string) {
	lower := strings.ToLower(query)

	// Indicators of complex multi-part queries
	hasMultipleQuestions := strings.Count(query, "?") > 1
	hasComparison := containsAny(lower, []string{"compare", "difference", "versus", "vs", "contrast"})
	hasMultipleAspects := containsAny(lower, []string{"and", "also", "additionally", "furthermore"})
	hasExplainAndWhy := containsAny(lower, []string{"explain"}) && containsAny(lower, []string{"why"})
	hasCausalChain := containsAny(lower, []string{"why", "how", "because", "lead to", "result in"})

	complexityScore := 0
	reasons := []string{}

	if hasMultipleQuestions {
		complexityScore += 2
		reasons = append(reasons, "multiple_questions")
	}
	if hasComparison {
		complexityScore += 2
		reasons = append(reasons, "comparison_required")
	}
	if hasMultipleAspects {
		complexityScore += 1
		reasons = append(reasons, "multiple_aspects")
	}
	if hasExplainAndWhy {
		complexityScore += 2
		reasons = append(reasons, "explain_and_justify")
	}
	if hasCausalChain {
		complexityScore += 1
		reasons = append(reasons, "causal_reasoning")
	}

	// Word count (longer queries tend to be more complex)
	wordCount := len(strings.Fields(query))
	if wordCount > 20 {
		complexityScore += 1
		reasons = append(reasons, "long_query")
	}

	// Decompose into sub-questions if complex
	if complexityScore >= 3 {
		subQuestions = s.decomposeQueryIntoSubQuestions(query)
	}

	return complexityScore >= 3, strings.Join(reasons, "+"), subQuestions
}

// decomposeQueryIntoSubQuestions breaks down complex queries
func (s *Server) decomposeQueryIntoSubQuestions(query string) []string {
	lower := strings.ToLower(query)
	subQuestions := []string{}

	// Pattern 1: Comparison queries
	if strings.Contains(lower, "compare") || strings.Contains(lower, "difference") {
		// Extract subjects being compared
		if strings.Contains(lower, "transformer") && strings.Contains(lower, "rnn") {
			subQuestions = append(subQuestions,
				"What are the key characteristics of transformer architectures?",
				"What are the key characteristics of RNN architectures?",
				"What are the main architectural differences between transformers and RNNs?",
			)
		}
	}

	// Pattern 2: Why + How questions
	if strings.Contains(lower, "why") && (strings.Contains(lower, "explain") || strings.Contains(lower, "how")) {
		// Split into mechanism and causation
		baseTopic := extractMainTopic(query)
		subQuestions = append(subQuestions,
			fmt.Sprintf("How does %s work?", baseTopic),
			fmt.Sprintf("Why is %s important?", baseTopic),
		)
	}

	// Pattern 3: Multi-aspect questions with "and"
	parts := strings.Split(query, " and ")
	if len(parts) > 1 {
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if len(part) > 10 && !strings.HasPrefix(strings.ToLower(part), "when") {
				subQuestions = append(subQuestions, part+"?")
			}
		}
	}

	// Pattern 4: Explicit numbering (1., 2., etc.)
	if strings.Contains(query, "1.") || strings.Contains(query, "2.") {
		lines := strings.Split(query, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if len(line) > 5 && (strings.HasPrefix(line, "1.") || strings.HasPrefix(line, "2.") || strings.HasPrefix(line, "3.")) {
				subQuestions = append(subQuestions, line[2:])
			}
		}
	}

	// Fallback: If no sub-questions found but complexity is high, use original query
	if len(subQuestions) == 0 {
		subQuestions = append(subQuestions, query)
	}

	return subQuestions
}

// executeParallelOrchestration coordinates parallel task execution
func (s *Server) executeParallelOrchestration(ctx context.Context, query string, jobID string, topK int, latentEmbeds []float32) (*ParallelOrchestrationResult, error) {
	startTime := time.Now()

	// Analyze query to determine sub-tasks
	isComplex, complexityReason, subQuestions := s.analyzeQueryComplexity(query)

	var energySignals *pb.EnergySignals
	if val := ctx.Value(contextKeyEnergySignals); val != nil {
		if sig, ok := val.(*pb.EnergySignals); ok {
			energySignals = sig
		}
	}
	// *** INJECTION POINT #1: TIER SELECTION ***
	// Determine optimal worker tier based on query complexity
	selectedTier := s.selectWorkerTier(query, isComplex, energySignals)
	ctx = context.WithValue(ctx, contextKeySelectedTier, selectedTier)
	// *** END INJECTION POINT #1 ***

	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("⚡ PARALLEL ORCHESTRATION ACTIVATED",
		"is_complex", isComplex,
		"complexity_reason", complexityReason,
		"sub_questions_count", len(subQuestions),
		"sub_questions", subQuestions,
		"selected_tier", selectedTier,
	)

	if !isComplex {
		logging.Logger.Sugar().Infow("Query not complex enough for parallel orchestration, using standard pipeline")
		return nil, fmt.Errorf("%w: %s", ErrQueryNotComplex, complexityReason)
	}

	// Create parallel tasks
	tasks := []*ParallelTask{}

	// Task 1: Warp-Core retrieval for main query
	tasks = append(tasks, &ParallelTask{
		ID:    "warp_main",
		Type:  "warp_retrieval",
		Query: query,
		TopK:  topK,
	})

	// Task 2: Web research for main query
	tasks = append(tasks, &ParallelTask{
		ID:    "web_main",
		Type:  "web_research",
		Query: query,
		TopK:  4,
	})

	// Task 3-N: Latent reasoning for each sub-question
	for i, subQ := range subQuestions {
		subQT := ClassifyQuery(subQ)
		subSampling := subQT.GetOptimalSampling()
		tasks = append(tasks, &ParallelTask{
			ID:           fmt.Sprintf("latent_sub_%d", i),
			Type:         "latent_reasoning",
			Query:        subQ,
			Mode:         s.selectLatentReasoningMode(subQT),
			QueryType:    subQT,
			Sampling:     subSampling,
			SystemSuffix: subQT.GetSystemPromptSuffix(),
		})
	}

	// Task N+1: Additional Warp retrieval for sub-questions (if complex enough)
	if len(subQuestions) > 1 {
		for i, subQ := range subQuestions[:min(len(subQuestions), 3)] {
			tasks = append(tasks, &ParallelTask{
				ID:    fmt.Sprintf("warp_sub_%d", i),
				Type:  "warp_retrieval",
				Query: subQ,
				TopK:  3,
			})
		}
	}

	logging.Logger.Sugar().Infow("📋 Parallel Task Plan",
		"total_tasks", len(tasks),
		"warp_tasks", countTasksByType(tasks, "warp_retrieval"),
		"web_tasks", countTasksByType(tasks, "web_research"),
		"latent_tasks", countTasksByType(tasks, "latent_reasoning"),
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Execute tasks in parallel
	result := s.executeTasksInParallel(ctx, tasks, jobID, latentEmbeds)
	result.TotalDuration = time.Since(startTime)

	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("✅ PARALLEL ORCHESTRATION COMPLETED",
		"total_duration_ms", result.TotalDuration.Milliseconds(),
		"tasks_executed", result.TasksExecuted,
		"tasks_succeeded", result.TasksSucceeded,
		"tasks_failed", result.TasksFailed,
		"warp_docs_gathered", len(result.WarpDocs),
		"web_snippets_gathered", func() int {
			if result.WebContext != nil {
				return len(result.WebContext.Snippets)
			}
			return 0
		}(),
		"latent_results", len(result.LatentResults),
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	return result, nil
}

// executeTasksInParallel runs tasks concurrently using goroutines
func (s *Server) executeTasksInParallel(ctx context.Context, tasks []*ParallelTask, jobID string, latentEmbeds []float32) *ParallelOrchestrationResult {
	var wg sync.WaitGroup
	result := &ParallelOrchestrationResult{}

	// Channels for collecting results
	warpChan := make(chan []*pb.Document, len(tasks))
	webChan := make(chan *webresearch.ContextPack, 1)
	latentChan := make(chan *latentpb.LatentReply, len(tasks))

	// Execute each task in a goroutine
	for _, task := range tasks {
		wg.Add(1)
		go func(t *ParallelTask) {
			defer wg.Done()

			t.StartTime = time.Now()
			logging.Logger.Sugar().Infow("🔄 Starting Parallel Task",
				"task_id", t.ID,
				"task_type", t.Type,
				"query", t.Query,
			)

			switch t.Type {
			case "warp_retrieval":
				docs, err := s.executeWarpRetrieval(ctx, t.Query, t.TopK)
				t.Error = err
				if err == nil {
					t.Result = docs
					warpChan <- docs
				}

			case "web_research":
				pack, err := s.executeWebResearch(ctx, t.Query, t.TopK)
				t.Error = err
				if err == nil {
					t.Result = pack
					webChan <- pack
				}

			case "latent_reasoning":
				reply, err := s.executeLatentReasoning(ctx, t.Query, jobID, t.Mode, latentEmbeds, t.QueryType, t.SystemSuffix, t.Sampling)
				t.Error = err
				if err == nil {
					t.Result = reply
					latentChan <- reply
				}
			}

			t.CompletedAt = time.Now()
			t.Duration = t.CompletedAt.Sub(t.StartTime)

			status := "✅ SUCCESS"
			if t.Error != nil {
				status = "❌ FAILED"
			}

			logging.Logger.Sugar().Infow(status+" Parallel Task Complete",
				"task_id", t.ID,
				"task_type", t.Type,
				"duration_ms", t.Duration.Milliseconds(),
				"error", t.Error,
			)
		}(task)
	}

	// Wait for all tasks to complete
	wg.Wait()
	close(warpChan)
	close(webChan)
	close(latentChan)

	// Collect results
	result.WarpDocs = []*pb.Document{}
	for docs := range warpChan {
		result.WarpDocs = append(result.WarpDocs, docs...)
	}

	for pack := range webChan {
		result.WebContext = pack
		break // Only one web research task
	}

	result.LatentResults = []*latentpb.LatentReply{}
	for reply := range latentChan {
		result.LatentResults = append(result.LatentResults, reply)
	}

	// Calculate statistics
	result.TasksExecuted = len(tasks)
	for _, t := range tasks {
		if t.Error == nil {
			result.TasksSucceeded++
		} else {
			result.TasksFailed++
		}
	}

	return result
}

// Helper execution functions

func (s *Server) executeWarpRetrieval(ctx context.Context, query string, topK int) ([]*pb.Document, error) {
	retrievalCtx, cancel := context.WithTimeout(ctx, s.RetrTimeout)
	defer cancel()

	resp, err := s.Retriever.Retrieve(retrievalCtx, &pb.RetrievalRequest{
		QueryText: query,
		TopK:      int32(topK),
	})
	if err != nil {
		return nil, err
	}

	return resp.GetResults(), nil
}

func (s *Server) executeWebResearch(ctx context.Context, query string, topK int) (*webresearch.ContextPack, error) {
	if s.webResearch == nil {
		return nil, ErrWebResearchNA
	}

	pack, err := s.webResearch.Research(ctx, webresearch.QueryRequest{
		Query: query,
		TopK:  topK,
		Tier:  s.webResearchTier,
	})

	return &pack, err
}

func (s *Server) executeLatentReasoning(ctx context.Context, query string, taskID string, mode string, embeds []float32, qt QueryType, systemSuffix string, sampling SamplingParams) (*latentpb.LatentReply, error) {
	if s.LatentReasoner == nil {
		return nil, ErrLatentReasonerNA
	}

	switch normalized := strings.ToLower(strings.TrimSpace(mode)); normalized {
	case "", "auto":
		mode = "auto"
	case "steer", "ccot", "coconut":
		mode = normalized
	case "latent":
		mode = "coconut"
	case "classic":
		mode = "ccot"
	default:
		logging.Logger.Sugar().Warnw("invalid latent reasoning mode provided, falling back to auto",
			"mode", mode,
		)
		mode = "auto"
	}

	// MaxTokens is derived from QueryType
	maxTokens := qt.GetMaxTokens()

	latentReq := &latentpb.LatentRequest{
		SessionId:          taskID,
		TaskId:             taskID,
		Text:               query,
		Embeds:             embeds,
		MaxSteps:           10,
		Mode:               mode,
		QueryType:          qt.String(),
		SystemPromptSuffix: systemSuffix,
		SamplingParams:     sampling.toProto(maxTokens),
	}

	latentCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	logging.Logger.Sugar().Infow("[PROMPT_LATENT_DISPATCH]",
		"session_id", taskID,
		"mode", mode,
		"query_type", qt.String(),
		"system_suffix_applied", systemSuffix != "",
	)

	return s.LatentReasoner.Reason(latentCtx, latentReq)
}

// synthesizeParallelResults combines results from parallel execution using Neural Synthesis
func (s *Server) synthesizeParallelResults(result *ParallelOrchestrationResult, originalQuery string) string {
	// Extract web snippets if available
	var webSnippets []string
	if result.WebContext != nil {
		for _, snippet := range result.WebContext.Snippets {
			webSnippets = append(webSnippets, snippet.Text)
		}
	}

	// Use Neural Synthesizer for intelligent knowledge fusion
	synthesizer := NewNeuralSynthesizer()
	synthesisResult, err := synthesizer.SynthesizeKnowledge(
		originalQuery,
		result.LatentResults,
		result.WarpDocs,
		webSnippets,
	)

	if err != nil {
		logging.Logger.Sugar().Warnw("Neural synthesis failed, falling back to simple concatenation", "error", err)
		// Fallback to simple synthesis
		return s.simpleSynthesis(result, originalQuery)
	}

	// Add performance metadata footer
	footer := fmt.Sprintf("\n\n---\n\n**Performance Metrics:**\n"+
		"- Total processing time: %dms\n"+
		"- Parallel tasks executed: %d (success: %d, failed: %d)\n"+
		"- Quality score: %.2f/1.0\n"+
		"- Synthesis strategy: %s\n",
		result.TotalDuration.Milliseconds(),
		result.TasksExecuted,
		result.TasksSucceeded,
		result.TasksFailed,
		synthesisResult.QualityScore,
		synthesisResult.FusionStrategy,
	)

	return synthesisResult.Answer + footer
}

// simpleSynthesis provides fallback when neural synthesis fails
func (s *Server) simpleSynthesis(result *ParallelOrchestrationResult, originalQuery string) string {
	var synthesis strings.Builder

	synthesis.WriteString(fmt.Sprintf("# %s\n\n", originalQuery))

	// Combine latent reasoning results
	if len(result.LatentResults) > 0 {
		synthesis.WriteString("## Analysis from Multiple Perspectives\n\n")
		for i, latent := range result.LatentResults {
			if latent.Confidence >= 0.5 { // Only include reasonable confidence
				synthesis.WriteString(fmt.Sprintf("### Perspective %d (Confidence: %.0f%%)\n", i+1, latent.Confidence*100))
				synthesis.WriteString(latent.FinalAnswer)
				synthesis.WriteString("\n\n")
			}
		}
	}

	// Add context note
	synthesis.WriteString("---\n")
	synthesis.WriteString(fmt.Sprintf("*Generated from %d parallel reasoning tasks across Warp-Core (%d docs) and Web Research (%d snippets) in %dms*\n",
		result.TasksExecuted,
		len(result.WarpDocs),
		func() int {
			if result.WebContext != nil {
				return len(result.WebContext.Snippets)
			}
			return 0
		}(),
		result.TotalDuration.Milliseconds(),
	))

	return synthesis.String()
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

func countTasksByType(tasks []*ParallelTask, taskType string) int {
	count := 0
	for _, t := range tasks {
		if t.Type == taskType {
			count++
		}
	}
	return count
}

func extractMainTopic(query string) string {
	words := strings.Fields(query)
	topic := []string{}

	stopWords := map[string]bool{
		"why": true, "how": true, "what": true, "when": true, "where": true,
		"explain": true, "do": true, "does": true, "is": true, "are": true,
		"the": true, "a": true, "an": true, "and": true, "or": true,
	}

	for _, word := range words {
		lowerWord := strings.ToLower(strings.Trim(word, "?,.:;!"))
		if !stopWords[lowerWord] && len(word) > 3 {
			topic = append(topic, word)
			if len(topic) >= 3 {
				break
			}
		}
	}

	if len(topic) == 0 {
		return "the topic"
	}

	return strings.Join(topic, " ")
}
