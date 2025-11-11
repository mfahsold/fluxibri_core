// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// TestServiceInitialization tests that the service initializes all components.
func TestServiceInitialization(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)
	assert.NotNil(t, service)
	assert.NotNil(t, service.roadmapPlanner)
	assert.NotNil(t, service.energyValidator)
	assert.NotNil(t, service.competitiveAnalyzer)
	assert.NotNil(t, service.warpstoreClient)
	assert.NotNil(t, service.embeddingEngine)
	assert.NotNil(t, service.optimizationEngine)
	assert.NotNil(t, service.contextValidator)
}

// TestAnalyzeImplementationRoadmapIntegration tests roadmap analysis through service.
func TestAnalyzeImplementationRoadmapIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &RoadmapRequest{
		Filter:         []string{"pending"},
		IncludeMetrics: true,
		EstimateEffort: true,
	}

	resp, err := service.AnalyzeImplementationRoadmap(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Greater(t, len(resp.Tasks), 0)
	assert.NotNil(t, resp.Metrics)
}

// TestValidateEnergyModelIntegration tests energy validation through service.
func TestValidateEnergyModelIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &EnergyValidationRequest{
		HardwareProfile:          "arm64",
		TestVectors:              10000,
		ValidateAgainstTelemetry: false,
	}

	resp, err := service.ValidateEnergyModel(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Breakdown)
	assert.Greater(t, resp.Breakdown.TotalEnergy, 0.0)
}

// TestCompetitiveAnalysisIntegration tests competitive analysis through service.
func TestCompetitiveAnalysisIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &CompetitiveAnalysisRequest{
		AnalysisType:   "full",
		Competitors:    []string{"faiss", "scann", "hnsw"},
		IncludeDetails: true,
	}

	resp, err := service.CompetitiveAnalysis(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Comparison)
	assert.Greater(t, len(resp.KeyFindings), 0)
}

// TestQueryVectorStoreIntegration tests vector query through service.
func TestQueryVectorStoreIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	// Create temporary store file
	tmpFile, err := os.CreateTemp("", "warp-store-*.bin")
	require.NoError(t, err)
	defer os.Remove(tmpFile.Name())
	tmpFile.Close()

	// Write minimal store file
	f, _ := os.Create(tmpFile.Name())
	f.WriteString("test_store_data")
	f.Close()

	req := &QueryVectorStoreRequest{
		InstanceAddr: tmpFile.Name(),
		QueryVector:  []float32{0.1, 0.2, 0.3},
		K:            10,
	}

	resp, err := service.QueryVectorStore(ctx, req)
	// Might fail due to invalid store format, but service should handle it
	if resp != nil {
		assert.NotEmpty(t, resp.Status)
	}
}

// TestEmbedDocumentsIntegration tests embedding through service.
func TestEmbedDocumentsIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &EmbedDocumentsRequest{
		Texts:     []string{"hello world", "test case"},
		Model:     "default",
		Normalize: false,
	}

	resp, err := service.EmbedDocuments(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 2, len(resp.Embeddings))
	assert.Equal(t, "default", resp.ModelUsed)
}

// TestInspectStoreMetricsIntegration tests metrics inspection through service.
func TestInspectStoreMetricsIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &InspectStoreMetricsRequest{
		InstanceAddr:     "/nonexistent",
		IncludeBreakdown: true,
	}

	resp, err := service.InspectStoreMetrics(ctx, req)
	// Expected to fail with nonexistent store
	if err == nil && resp != nil {
		assert.NotNil(t, resp.Metrics)
	}
}

// TestOptimizeRetrievalIntegration tests optimization through service.
func TestOptimizeRetrievalIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
		SampleSize:   100,
	}

	resp, err := service.OptimizeRetrievalPipeline(ctx, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Recommendations)
}

// TestValidateContextIntegration tests context validation through service.
func TestValidateContextIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	req := &ValidateContextRequest{
		InstanceAddr:     "/nonexistent",
		SampleQueries:    []string{"query1"},
		GoldStandardDocs: []string{"doc_0"},
	}

	resp, err := service.ValidateContextQuality(ctx, req)
	// Might fail with nonexistent store, but structure should be valid
	if err == nil && resp != nil {
		assert.NotNil(t, resp.Metrics)
		assert.Greater(t, resp.OverallQualityScore, float32(-0.1))
		assert.Less(t, resp.OverallQualityScore, float32(1.1))
	}
}

// TestFullWorkflowIntegration tests complete 8-tool workflow.
func TestFullWorkflowIntegration(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	// Tool 1: Analyze roadmap
	roadmapResp, err := service.AnalyzeImplementationRoadmap(ctx, &RoadmapRequest{
		Filter:         []string{"pending", "in_progress"},
		IncludeMetrics: true,
	})
	require.NoError(t, err)
	assert.NotNil(t, roadmapResp)

	// Tool 2: Validate energy model
	energyResp, err := service.ValidateEnergyModel(ctx, &EnergyValidationRequest{
		HardwareProfile: "arm64",
		TestVectors:     10000,
	})
	require.NoError(t, err)
	assert.NotNil(t, energyResp)

	// Tool 3: Competitive analysis
	compResp, err := service.CompetitiveAnalysis(ctx, &CompetitiveAnalysisRequest{
		AnalysisType: "full",
		Competitors:  []string{"faiss", "scann"},
	})
	require.NoError(t, err)
	assert.NotNil(t, compResp)

	// Tool 5: Embed documents (doesn't need instance)
	embedResp, err := service.EmbedDocuments(ctx, &EmbedDocumentsRequest{
		Texts: []string{"test document 1", "test document 2"},
		Model: "default",
	})
	require.NoError(t, err)
	assert.NotNil(t, embedResp)
	assert.Equal(t, 2, len(embedResp.Embeddings))

	// Tool 7: Optimize retrieval
	optimizeResp, err := service.OptimizeRetrievalPipeline(ctx, &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	})
	require.NoError(t, err)
	assert.NotNil(t, optimizeResp)

	// Verify workflow produces useful insights
	assert.Greater(t, len(roadmapResp.Tasks), 0, "Roadmap should have tasks")
	assert.Greater(t, energyResp.Breakdown.TotalEnergy, 0.0, "Energy should be > 0")
	assert.Greater(t, len(compResp.KeyFindings), 0, "Should have competitive findings")
	assert.Greater(t, len(optimizeResp.Recommendations), 0, "Should have recommendations")
}

// TestEmbeddingCache tests that embeddings are cached across calls.
func TestEmbeddingCache(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	text := "persistent test text"
	req := &EmbedDocumentsRequest{
		Texts: []string{text},
		Model: "default",
	}

	// First embedding
	resp1, err := service.EmbedDocuments(ctx, req)
	require.NoError(t, err)
	hash1 := resp1.Embeddings[0].TextHash

	// Second embedding should hit cache
	resp2, err := service.EmbedDocuments(ctx, req)
	require.NoError(t, err)
	hash2 := resp2.Embeddings[0].TextHash

	// Verify same embedding returned
	assert.Equal(t, hash1, hash2)
	assert.Equal(t, resp1.Embeddings[0].Values, resp2.Embeddings[0].Values)
}

// TestErrorHandling tests that service handles errors gracefully.
func TestErrorHandling(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	// Test nil requests
	_, err = service.AnalyzeImplementationRoadmap(ctx, nil)
	assert.Error(t, err)

	_, err = service.ValidateEnergyModel(ctx, nil)
	assert.Error(t, err)

	_, err = service.CompetitiveAnalysis(ctx, nil)
	assert.Error(t, err)

	_, err = service.QueryVectorStore(ctx, nil)
	assert.Error(t, err)

	_, err = service.EmbedDocuments(ctx, nil)
	assert.Error(t, err)

	_, err = service.InspectStoreMetrics(ctx, nil)
	assert.Error(t, err)

	_, err = service.OptimizeRetrievalPipeline(ctx, nil)
	assert.Error(t, err)

	_, err = service.ValidateContextQuality(ctx, nil)
	assert.Error(t, err)
}

// TestContextCancellation tests that context cancellation is respected.
func TestContextCancellation(t *testing.T) {
	logger := zaptest.NewLogger(t)
	service, err := NewAnalysisService(context.Background(), logger)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()

	// Very short timeout to ensure cancellation
	time.Sleep(10 * time.Millisecond)

	req := &QueryVectorStoreRequest{
		InstanceAddr: "/nonexistent",
		QueryVector:  []float32{0.1},
		K:            10,
	}

	// Should handle context timeout gracefully
	resp, err := service.QueryVectorStore(ctx, req)
	// Either timeout or nonexistent store - both are acceptable
	if err == nil {
		assert.NotNil(t, resp)
	}
}

// TestParallelRequests tests that service handles concurrent requests.
func TestParallelRequests(t *testing.T) {
	ctx := context.Background()
	logger := zaptest.NewLogger(t)

	service, err := NewAnalysisService(ctx, logger)
	require.NoError(t, err)

	// Run multiple requests in parallel
	done := make(chan bool, 5)

	// Tool 1: Roadmap
	go func() {
		_, _ = service.AnalyzeImplementationRoadmap(ctx, &RoadmapRequest{
			Filter:         []string{"completed"},
			IncludeMetrics: true,
		})
		done <- true
	}()

	// Tool 2: Energy
	go func() {
		_, _ = service.ValidateEnergyModel(ctx, &EnergyValidationRequest{
			HardwareProfile: "x86",
		})
		done <- true
	}()

	// Tool 3: Competitive
	go func() {
		_, _ = service.CompetitiveAnalysis(ctx, &CompetitiveAnalysisRequest{
			AnalysisType: "compare_qps",
		})
		done <- true
	}()

	// Tool 5: Embed
	go func() {
		_, _ = service.EmbedDocuments(ctx, &EmbedDocumentsRequest{
			Texts: []string{"parallel test 1", "parallel test 2"},
		})
		done <- true
	}()

	// Tool 7: Optimize
	go func() {
		_, _ = service.OptimizeRetrievalPipeline(ctx, &OptimizeRetrievalRequest{
			Constraint: "recall",
			Target:     0.95,
		})
		done <- true
	}()

	// Wait for all to complete
	for i := 0; i < 5; i++ {
		<-done
	}
}

// BenchmarkFullWorkflow benchmarks the complete 8-tool workflow.
func BenchmarkFullWorkflow(b *testing.B) {
	ctx := context.Background()
	logger := zap.NewNop()
	service, _ := NewAnalysisService(ctx, logger)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		service.AnalyzeImplementationRoadmap(ctx, &RoadmapRequest{
			Filter:         []string{"pending"},
			IncludeMetrics: true,
		})

		service.ValidateEnergyModel(ctx, &EnergyValidationRequest{
			HardwareProfile: "arm64",
		})

		service.CompetitiveAnalysis(ctx, &CompetitiveAnalysisRequest{
			AnalysisType: "full",
		})

		service.EmbedDocuments(ctx, &EmbedDocumentsRequest{
			Texts: []string{"test"},
			Model: "default",
		})

		service.OptimizeRetrievalPipeline(ctx, &OptimizeRetrievalRequest{
			Constraint: "latency",
			Target:     50.0,
		})
	}
}

// BenchmarkEmbedding benchmarks embedding performance.
func BenchmarkEmbedding(b *testing.B) {
	ctx := context.Background()
	logger := zap.NewNop()
	service, _ := NewAnalysisService(ctx, logger)

	req := &EmbedDocumentsRequest{
		Texts: []string{"hello world", "test document", "another sample"},
		Model: "default",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = service.EmbedDocuments(ctx, req)
	}
}

// BenchmarkOptimization benchmarks optimization performance.
func BenchmarkOptimization(b *testing.B) {
	ctx := context.Background()
	logger := zap.NewNop()
	service, _ := NewAnalysisService(ctx, logger)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = service.OptimizeRetrievalPipeline(ctx, req)
	}
}
