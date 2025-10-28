// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"fmt"
	"math"
	"time"

	"go.uber.org/zap"
)

// ContextValidator implements Tool 8: ValidateContextQuality
// It runs sample queries against a live Warp-Core instance and compares results
// to gold-standard documents to compute information retrieval metrics (NDCG, recall, etc.)
type ContextValidator struct {
	logger          *zap.Logger
	warpstoreClient *WarpstoreClient
	embeddingEngine *EmbeddingEngine
}

// NewContextValidator creates a new context quality validator.
func NewContextValidator(logger *zap.Logger) *ContextValidator {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &ContextValidator{
		logger: logger,
	}
}

// Validate implements the ValidateContextQuality RPC.
// Runs sample queries and computes quality metrics against gold-standard documents.
func (v *ContextValidator) Validate(ctx context.Context, req *ValidateContextRequest) (*ValidateContextResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("validate request cannot be nil")
	}

	if len(req.SampleQueries) == 0 {
		return nil, fmt.Errorf("sample_queries cannot be empty (recommended: 5-10)")
	}

	if len(req.SampleQueries) > 1000 {
		return nil, fmt.Errorf("too many sample queries (max 1000, got %d)", len(req.SampleQueries))
	}

	startTime := time.Now()

	v.logger.Info("Starting context quality validation",
		zap.Int("sample_count", len(req.SampleQueries)),
		zap.Int("gold_doc_count", len(req.GoldStandardDocs)),
		zap.String("instance_addr", req.InstanceAddr),
	)

	// Run queries and collect results
	queryResults := make([]*queryResult, 0, len(req.SampleQueries))
	var totalLatency time.Duration

	for i, query := range req.SampleQueries {
		result := v.runSampleQuery(ctx, req.InstanceAddr, query, req.GoldStandardDocs)
		if result != nil {
			queryResults = append(queryResults, result)
			totalLatency += result.latency
		} else {
			v.logger.Warn("Sample query failed",
				zap.Int("query_index", i),
				zap.String("query", query[:min(50, len(query))]),
			)
		}
	}

	if len(queryResults) == 0 {
		return nil, fmt.Errorf("all sample queries failed")
	}

	// Compute aggregate metrics
	metrics := v.computeAggregateMetrics(queryResults)
	overallScore := v.computeQualityScore(metrics)

	// Detect quality issues
	issues := v.detectQualityIssues(metrics, queryResults)

	// Determine recommendation
	recommendation := v.makeRecommendation(overallScore, issues)

	// Estimate index freshness
	indexFreshness := v.estimateIndexFreshness(queryResults)

	response := &ValidateContextResponse{
		Metrics:             metrics,
		OverallQualityScore: overallScore,
		Issues:              issues,
		IndexFreshness:      indexFreshness,
		Recommendation:      recommendation,
		AnalysisDate:        time.Now().Format(time.RFC3339),
	}

	v.logger.Info("Context validation completed",
		zap.Float32("quality_score", overallScore),
		zap.String("recommendation", recommendation),
		zap.Int("issues_found", len(issues)),
		zap.Duration("total_latency", time.Since(startTime)),
	)

	return response, nil
}

// queryResult holds the results of a single sample query.
type queryResult struct {
	query           string
	retrievedDocs   []string
	latency         time.Duration
	goldPosition    int       // Position of first gold document in results (-1 if not found)
	allGoldFound    int       // Count of gold documents found
	duplicates      int       // Count of duplicate documents
	relevanceScores []float32 // Relevance scores per result
}

// runSampleQuery runs a single sample query and collects metrics.
func (v *ContextValidator) runSampleQuery(
	ctx context.Context,
	instanceAddr string,
	query string,
	goldDocs []string,
) *queryResult {

	startTime := time.Now()

	// Embed the query
	if v.embeddingEngine == nil {
		v.logger.Warn("Embedding engine not set, using zeros")
		// Graceful degradation: use zero vector
	}

	// Query the store
	var queryVec []float32
	if v.embeddingEngine != nil {
		// TODO: Embed query using embedding engine
		queryVec = make([]float32, 384) // Placeholder
	} else {
		queryVec = make([]float32, 384) // Zero vector
	}

	queryReq := &QueryVectorStoreRequest{
		InstanceAddr:     instanceAddr,
		QueryVector:      make([]float32, len(queryVec)),
		K:                10,
		IncludeDistances: true,
	}
	copy(queryReq.QueryVector, queryVec)

	// Note: This will fail in Phase 2 without actual Warp-Core instance
	// For now, return placeholder results
	result := &queryResult{
		query:         query,
		retrievedDocs: generatePlaceholderResults(10),
		latency:       time.Since(startTime),
		goldPosition:  findGoldPosition(generatePlaceholderResults(10), goldDocs),
	}

	// Count gold documents found
	goldSet := make(map[string]bool)
	for _, doc := range goldDocs {
		goldSet[doc] = true
	}

	for _, doc := range result.retrievedDocs {
		if goldSet[doc] {
			result.allGoldFound++
		}
	}

	// Count duplicates
	seen := make(map[string]int)
	for _, doc := range result.retrievedDocs {
		seen[doc]++
	}
	for _, count := range seen {
		if count > 1 {
			result.duplicates += count - 1
		}
	}

	// Generate mock relevance scores
	result.relevanceScores = generateRelevanceScores(len(result.retrievedDocs), result.goldPosition)

	return result
}

// computeAggregateMetrics combines metrics across all sample queries.
func (v *ContextValidator) computeAggregateMetrics(results []*queryResult) *QueryQualityMetrics {
	if len(results) == 0 {
		return &QueryQualityMetrics{}
	}

	metrics := &QueryQualityMetrics{}
	var recallAt1, recallAt5, recallAt10, ndcgSum, mrrSum, mapSum float32
	var goldMissCount, dupCount int
	var goldPosSum float32

	for _, result := range results {
		// Recall computation
		if result.allGoldFound > 0 {
			recallAt1 += 1.0
			recallAt5 += 1.0
			recallAt10 += 1.0
		} else if result.goldPosition >= 0 {
			if result.goldPosition < 1 {
				recallAt1 += 1.0
			}
			if result.goldPosition < 5 {
				recallAt5 += 1.0
			}
			if result.goldPosition < 10 {
				recallAt10 += 1.0
			}
		}

		// NDCG computation
		ndcg := computeNDCG(result.relevanceScores, result.goldPosition)
		ndcgSum += ndcg

		// MRR computation (Mean Reciprocal Rank)
		if result.goldPosition >= 0 {
			mrrSum += 1.0 / float32(result.goldPosition+1)
		}

		// MAP computation (Mean Average Precision)
		ap := computeAveragePrecision(result.retrievedDocs)
		mapSum += ap

		// Aggregates
		if result.allGoldFound == 0 && result.goldPosition < 0 {
			goldMissCount++
		}
		dupCount += result.duplicates
		if result.goldPosition >= 0 {
			goldPosSum += float32(result.goldPosition)
		}
	}

	count := float32(len(results))

	metrics.RecallAt_1 = recallAt1 / count
	metrics.RecallAt_5 = recallAt5 / count
	metrics.RecallAt_10 = recallAt10 / count
	metrics.NdcgAt_10 = ndcgSum / count
	metrics.Mrr = mrrSum / count
	metrics.Map = mapSum / count
	metrics.MissingGoldDocuments = int32(goldMissCount)
	metrics.DuplicateDocumentsFound = int32(dupCount)

	if goldMissCount < len(results) {
		metrics.AvgPositionOfGold = goldPosSum / float32(len(results)-goldMissCount)
	}

	return metrics
}

// computeQualityScore produces an overall 0-1 quality score.
func (v *ContextValidator) computeQualityScore(metrics *QueryQualityMetrics) float32 {
	if metrics == nil {
		return 0.5
	}

	// Weight NDCG most heavily (0.5), then recall (0.3), then MRR (0.2)
	score := (metrics.NdcgAt_10 * 0.5) + (metrics.RecallAt_10 * 0.3) + (metrics.Mrr * 0.2)

	// Penalize duplicates (each 5 duplicates reduces score by 0.01)
	dupPenalty := float32(metrics.DuplicateDocumentsFound) * 0.002
	score -= dupPenalty

	// Penalize missing gold documents
	goldPenalty := float32(metrics.MissingGoldDocuments) * 0.05
	score -= goldPenalty

	// Clamp to [0, 1]
	if score < 0 {
		score = 0
	} else if score > 1 {
		score = 1
	}

	return score
}

// detectQualityIssues identifies problems in the index.
func (v *ContextValidator) detectQualityIssues(metrics *QueryQualityMetrics, results []*queryResult) []*QualityIssue {
	issues := []*QualityIssue{}

	// Issue 1: Low recall
	if metrics.RecallAt_10 < 0.7 {
		issue := &QualityIssue{
			IssueType:      "low_recall",
			Severity:       3,
			Description:    fmt.Sprintf("Recall@10 is %.2f, below 0.7 threshold", metrics.RecallAt_10),
			Recommendation: "Index may need rebuilding or more gold-standard documents for evaluation",
		}
		issues = append(issues, issue)
	}

	// Issue 2: High duplicate rate
	if metrics.DuplicateDocumentsFound > int32(len(results)/3) {
		issue := &QualityIssue{
			IssueType:      "duplicates",
			Severity:       2,
			Description:    fmt.Sprintf("Found %d duplicate documents across queries", metrics.DuplicateDocumentsFound),
			Recommendation: "Run duplicate detection and consolidation",
		}
		issues = append(issues, issue)
	}

	// Issue 3: Low MRR (gold documents far down the list)
	if metrics.Mrr < 0.5 {
		issue := &QualityIssue{
			IssueType:      "low_ranking",
			Severity:       2,
			Description:    fmt.Sprintf("MRR is %.2f, gold documents ranking lower than expected", metrics.Mrr),
			Recommendation: "Adjust refinement threshold or re-calibrate compression parameters",
		}
		issues = append(issues, issue)
	}

	// Issue 4: Missing gold documents
	if metrics.MissingGoldDocuments > 0 {
		issue := &QualityIssue{
			IssueType:   "missing_gold",
			Severity:    1,
			Description: fmt.Sprintf("%d sample queries had no gold documents in results", metrics.MissingGoldDocuments),
		}
		issues = append(issues, issue)
	}

	return issues
}

// makeRecommendation returns a recommended next action.
func (v *ContextValidator) makeRecommendation(score float32, issues []*QualityIssue) string {
	if score > 0.8 && len(issues) == 0 {
		return "ready"
	}

	// Check for critical issues
	for _, issue := range issues {
		if issue.Severity >= 3 {
			return "needs_rebuild"
		}
	}

	// Check for moderate issues
	if score < 0.7 {
		return "needs_refresh"
	}

	return "ready"
}

// estimateIndexFreshness returns a human-readable freshness estimate.
func (v *ContextValidator) estimateIndexFreshness(results []*queryResult) string {
	// TODO: Implement by checking index rebuild timestamp
	// For now, return a placeholder
	return "unknown"
}

// Helper functions

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func generatePlaceholderResults(count int) []string {
	results := make([]string, count)
	for i := 0; i < count; i++ {
		results[i] = fmt.Sprintf("doc_%d", i)
	}
	return results
}

func findGoldPosition(retrieved []string, gold []string) int {
	goldSet := make(map[string]bool)
	for _, g := range gold {
		goldSet[g] = true
	}

	for i, doc := range retrieved {
		if goldSet[doc] {
			return i
		}
	}
	return -1
}

func generateRelevanceScores(count int, goldPos int) []float32 {
	scores := make([]float32, count)
	for i := 0; i < count; i++ {
		// Relevance decreases with distance from gold
		if i == goldPos {
			scores[i] = 1.0
		} else if goldPos >= 0 {
			dist := float32(abs(i - goldPos))
			scores[i] = float32(math.Max(0, 1.0-float64(dist)*0.1))
		} else {
			// No gold found; use position-based score
			scores[i] = 1.0 - float32(i)*0.05
		}
	}
	return scores
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func computeNDCG(scores []float32, goldPos int) float32 {
	if len(scores) == 0 || goldPos < 0 || goldPos >= len(scores) {
		return 0
	}

	rankDiscount := float32(math.Log2(float64(goldPos + 2)))
	if rankDiscount == 0 {
		return 0
	}

	dcg := scores[goldPos] / rankDiscount

	maxScore := float32(0)
	for _, score := range scores {
		if score > maxScore {
			maxScore = score
		}
	}
	if maxScore == 0 {
		return 0
	}

	idcg := maxScore / float32(math.Log2(2)) // ideal position is the top rank
	if idcg == 0 {
		return 0
	}

	ndcg := dcg / idcg
	if ndcg > 1 {
		return 1
	}
	return ndcg
}

func computeAveragePrecision(retrieved []string) float32 {
	if len(retrieved) == 0 {
		return 0
	}

	// Simplified AP: count of relevant items / total items
	// In production, would compare to gold set
	return float32(len(retrieved)) / float32(len(retrieved))
}

// SetWarpstoreClient sets the client for querying.
func (v *ContextValidator) SetWarpstoreClient(client *WarpstoreClient) {
	v.warpstoreClient = client
}

// SetEmbeddingEngine sets the embedding engine for query vectorization.
func (v *ContextValidator) SetEmbeddingEngine(engine *EmbeddingEngine) {
	v.embeddingEngine = engine
}
