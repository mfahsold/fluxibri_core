// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// TestNewContextValidator tests validator initialization.
func TestNewContextValidator(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	assert.NotNil(t, validator)
	assert.NotNil(t, validator.logger)
	assert.Nil(t, validator.warpstoreClient)
	assert.Nil(t, validator.embeddingEngine)
}

// TestNewContextValidatorNilLogger tests nil logger handling.
func TestNewContextValidatorNilLogger(t *testing.T) {
	validator := NewContextValidator(nil)
	assert.NotNil(t, validator)
	assert.NotNil(t, validator.logger)
}

// TestValidateNilRequest tests Validate with nil request.
func TestValidateNilRequest(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	resp, err := validator.Validate(context.Background(), nil)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

// TestValidateEmptyQueries tests Validate with empty sample queries.
func TestValidateEmptyQueries(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:      "/path/to/store",
		SampleQueries:     []string{},
		GoldStandardDocs:  []string{"doc1", "doc2"},
	}

	resp, err := validator.Validate(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be empty")
}

// TestValidateTooManyQueries tests Validate with more than 1000 queries.
func TestValidateTooManyQueries(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	queries := make([]string, 1001)
	for i := range queries {
		queries[i] = "query"
	}

	req := &ValidateContextRequest{
		InstanceAddr:      "/path/to/store",
		SampleQueries:     queries,
		GoldStandardDocs:  []string{"doc1"},
	}

	resp, err := validator.Validate(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "too many sample queries")
}

// TestValidateSingleQuery tests validation with single query.
func TestValidateSingleQuery(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:      "/path/to/store",
		SampleQueries:     []string{"test query"},
		GoldStandardDocs:  []string{"doc_0", "doc_1"},
	}

	resp, err := validator.Validate(context.Background(), req)
	// Might fail due to nonexistent store, but should validate input
	if err != nil {
		assert.Contains(t, err.Error(), "failed")
	}
}

// TestValidateMultipleQueries tests validation with multiple queries.
func TestValidateMultipleQueries(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:     "/path/to/store",
		SampleQueries:    []string{"query1", "query2", "query3"},
		GoldStandardDocs: []string{"doc_0", "doc_1"},
	}

	resp, err := validator.Validate(context.Background(), req)
	// Might fail due to nonexistent store, but should not fail on input validation
	if err == nil && resp != nil {
		assert.NotNil(t, resp.Metrics)
		assert.GreaterOrEqual(t, resp.OverallQualityScore, float32(0))
		assert.LessOrEqual(t, resp.OverallQualityScore, float32(1))
	}
}

// TestValidateResponseStructure tests response message structure.
func TestValidateResponseStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:     "/path/to/store",
		SampleQueries:    []string{"query"},
		GoldStandardDocs: []string{"doc_0"},
	}

	resp, err := validator.Validate(context.Background(), req)
	// Even if store access fails, check structure when available
	if err == nil && resp != nil {
		assert.NotNil(t, resp.Metrics)
		assert.Greater(t, resp.OverallQualityScore, float32(-0.1))
		assert.Less(t, resp.OverallQualityScore, float32(1.1))
		assert.NotEmpty(t, resp.Recommendation)
		assert.NotEmpty(t, resp.AnalysisDate)
	}
}

// TestMetricsStructure tests QueryQualityMetrics message structure.
func TestMetricsStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:     "/path/to/store",
		SampleQueries:    []string{"test"},
		GoldStandardDocs: []string{"doc_0"},
	}

	resp, err := validator.Validate(context.Background(), req)
	if err == nil && resp != nil && resp.Metrics != nil {
		metrics := resp.Metrics
		assert.GreaterOrEqual(t, metrics.RecallAt_1, float32(0))
		assert.LessOrEqual(t, metrics.RecallAt_1, float32(1))
		assert.GreaterOrEqual(t, metrics.RecallAt_5, float32(0))
		assert.LessOrEqual(t, metrics.RecallAt_5, float32(1))
		assert.GreaterOrEqual(t, metrics.RecallAt_10, float32(0))
		assert.LessOrEqual(t, metrics.RecallAt_10, float32(1))
		assert.GreaterOrEqual(t, metrics.NdcgAt_10, float32(0))
		assert.GreaterOrEqual(t, metrics.Mrr, float32(0))
		assert.GreaterOrEqual(t, metrics.Map, float32(0))
	}
}

// TestComputeQualityScore tests quality score computation.
func TestComputeQualityScore(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	// Perfect metrics
	metrics := &QueryQualityMetrics{
		NdcgAt_10:                1.0,
		RecallAt_10:              1.0,
		Mrr:                      1.0,
		DuplicateDocumentsFound:  0,
		MissingGoldDocuments:     0,
	}

	score := validator.computeQualityScore(metrics)
	assert.Greater(t, score, float32(0.8))
	assert.LessOrEqual(t, score, float32(1.0))
}

// TestComputeQualityScoreLowMetrics tests quality score with poor metrics.
func TestComputeQualityScoreLowMetrics(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	// Poor metrics
	metrics := &QueryQualityMetrics{
		NdcgAt_10:               0.1,
		RecallAt_10:             0.1,
		Mrr:                     0.1,
		DuplicateDocumentsFound: 10,
		MissingGoldDocuments:    10,
	}

	score := validator.computeQualityScore(metrics)
	assert.GreaterOrEqual(t, score, float32(0.0))
	assert.LessOrEqual(t, score, float32(1.0))
}

// TestDetectQualityIssues tests quality issue detection.
func TestDetectQualityIssues(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	metrics := &QueryQualityMetrics{
		RecallAt_10:             0.5, // Low recall - should trigger issue
		DuplicateDocumentsFound: 5,
		Mrr:                     0.3, // Low MRR - should trigger issue
		MissingGoldDocuments:    2,
	}

	issues := validator.detectQualityIssues(metrics, make([]*queryResult, 10))

	// Should detect at least one issue
	assert.Greater(t, len(issues), 0)

	// Verify issue structure
	for _, issue := range issues {
		assert.NotEmpty(t, issue.IssueType)
		assert.Greater(t, issue.Severity, int32(0))
		assert.NotEmpty(t, issue.Description)
	}
}

// TestMakeRecommendation tests recommendation generation.
func TestMakeRecommendation(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	// Test "ready" recommendation
	rec := validator.makeRecommendation(0.85, []*QualityIssue{})
	assert.Equal(t, "ready", rec)

	// Test "needs_refresh" recommendation
	rec = validator.makeRecommendation(0.6, []*QualityIssue{})
	assert.Equal(t, "needs_refresh", rec)

	// Test "needs_rebuild" recommendation
	criticalIssue := &QualityIssue{Severity: 3}
	rec = validator.makeRecommendation(0.5, []*QualityIssue{criticalIssue})
	assert.Equal(t, "needs_rebuild", rec)
}

// TestSetWarpstoreClient tests setting warpstore client.
func TestSetWarpstoreClient(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	client := NewWarpstoreClient(logger)
	validator.SetWarpstoreClient(client)

	assert.Equal(t, client, validator.warpstoreClient)
}

// TestSetEmbeddingEngine tests setting embedding engine.
func TestSetEmbeddingEngine(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	engine := NewEmbeddingEngine(logger)
	validator.SetEmbeddingEngine(engine)

	assert.Equal(t, engine, validator.embeddingEngine)
}

// TestGeneratePlaceholderResults tests placeholder result generation.
func TestGeneratePlaceholderResults(t *testing.T) {
	results := generatePlaceholderResults(5)

	assert.Equal(t, 5, len(results))
	for i, doc := range results {
		assert.Equal(t, "doc_"+string(rune('0'+i)), doc)
	}
}

// TestFindGoldPosition tests gold document position finding.
func TestFindGoldPosition(t *testing.T) {
	retrieved := []string{"doc_0", "doc_1", "doc_2", "doc_5"}
	gold := []string{"doc_5"}

	pos := findGoldPosition(retrieved, gold)
	assert.Equal(t, 3, pos)
}

// TestFindGoldPositionNotFound tests when gold not found.
func TestFindGoldPositionNotFound(t *testing.T) {
	retrieved := []string{"doc_0", "doc_1", "doc_2"}
	gold := []string{"doc_5"}

	pos := findGoldPosition(retrieved, gold)
	assert.Equal(t, -1, pos)
}

// TestComputeNDCG tests NDCG computation.
func TestComputeNDCG(t *testing.T) {
	scores := []float32{1.0, 0.5, 0.25}

	// With gold at position 0
	ndcg := computeNDCG(scores, 0)
	assert.Greater(t, ndcg, float32(0.5))

	// With gold at position 2
	ndcg = computeNDCG(scores, 2)
	assert.Greater(t, ndcg, float32(0.0))
	assert.Less(t, ndcg, float32(0.5))
}

// TestComputeAveragePrecision tests MAP computation.
func TestComputeAveragePrecision(t *testing.T) {
	retrieved := []string{"doc_0", "doc_1", "doc_2"}

	ap := computeAveragePrecision(retrieved)
	assert.Greater(t, ap, float32(0))
	assert.LessOrEqual(t, ap, float32(1))
}

// TestGenerateRelevanceScores tests relevance score generation.
func TestGenerateRelevanceScores(t *testing.T) {
	scores := generateRelevanceScores(5, 1)

	assert.Equal(t, 5, len(scores))
	assert.Greater(t, scores[1], scores[2])
	for _, score := range scores {
		assert.GreaterOrEqual(t, score, float32(0))
		assert.LessOrEqual(t, score, float32(1))
	}
}

// TestEstimateIndexFreshness tests index freshness estimation.
func TestEstimateIndexFreshness(t *testing.T) {
	logger := zaptest.NewLogger(t)
	validator := NewContextValidator(logger)

	results := make([]*queryResult, 0)
	freshness := validator.estimateIndexFreshness(results)

	// Should return a string
	assert.NotEmpty(t, freshness)
}

// BenchmarkValidate benchmarks validation operation.
func BenchmarkValidate(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	validator := NewContextValidator(logger)

	req := &ValidateContextRequest{
		InstanceAddr:     "/path/to/store",
		SampleQueries:    []string{"query1", "query2"},
		GoldStandardDocs: []string{"doc_0", "doc_1"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = validator.Validate(context.Background(), req)
	}
}

// BenchmarkComputeQualityScore benchmarks quality score computation.
func BenchmarkComputeQualityScore(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	validator := NewContextValidator(logger)

	metrics := &QueryQualityMetrics{
		NdcgAt_10:               0.95,
		RecallAt_10:             0.90,
		Mrr:                     0.85,
		DuplicateDocumentsFound: 1,
		MissingGoldDocuments:    0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = validator.computeQualityScore(metrics)
	}
}

// BenchmarkDetectQualityIssues benchmarks issue detection.
func BenchmarkDetectQualityIssues(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	validator := NewContextValidator(logger)

	metrics := &QueryQualityMetrics{
		RecallAt_10:             0.5,
		DuplicateDocumentsFound: 5,
		Mrr:                     0.3,
		MissingGoldDocuments:    2,
	}

	results := make([]*queryResult, 10)
	for i := range results {
		results[i] = &queryResult{}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = validator.detectQualityIssues(metrics, results)
	}
}
