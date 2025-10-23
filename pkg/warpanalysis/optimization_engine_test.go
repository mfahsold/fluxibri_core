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

// TestNewOptimizationEngine tests engine initialization.
func TestNewOptimizationEngine(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, err := NewRoadmapPlanner(logger)
	require.NoError(t, err)

	engine := NewOptimizationEngine(logger, roadmapPlanner)

	assert.NotNil(t, engine)
	assert.NotNil(t, engine.logger)
	assert.NotNil(t, engine.roadmapPlanner)
	assert.NotNil(t, engine.knowledgeBase)
}

// TestNewOptimizationEngineNilLogger tests nil logger handling.
func TestNewOptimizationEngineNilLogger(t *testing.T) {
	roadmapPlanner, err := NewRoadmapPlanner(nil)
	require.NoError(t, err)

	engine := NewOptimizationEngine(nil, roadmapPlanner)
	assert.NotNil(t, engine)
	assert.NotNil(t, engine.logger)
}

// TestOptimizeNilRequest tests Optimize with nil request.
func TestOptimizeNilRequest(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	resp, err := engine.Optimize(context.Background(), nil)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

// TestOptimizeEmptyConstraint tests Optimize with empty constraint.
func TestOptimizeEmptyConstraint(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/path/to/store",
		Constraint:   "",
		Target:       0.8,
	}

	resp, err := engine.Optimize(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be specified")
}

// TestOptimizeInvalidTarget tests Optimize with invalid target.
func TestOptimizeInvalidTarget(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/path/to/store",
		Constraint:   "latency",
		Target:       0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must be positive")
}

// TestOptimizeForLatency tests optimization for latency constraint.
func TestOptimizeForLatency(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent", // Will use default metrics
		Constraint:   "latency",
		Target:       50.0,
		SampleSize:   100,
	}

	resp, err := engine.Optimize(context.Background(), req)
	// Should succeed with degraded metrics
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Greater(t, len(resp.Recommendations), 0)
	assert.NotNil(t, resp.CurrentPerformance)
}

// TestOptimizeForEnergy tests optimization for energy constraint.
func TestOptimizeForEnergy(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "energy",
		Target:       0.05, // 50 microjoules
		SampleSize:   100,
	}

	resp, err := engine.Optimize(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Greater(t, len(resp.Recommendations), 0)
	assert.Contains(t, []string{"latency", "energy", "recall"}, resp.Constraint)
}

// TestOptimizeForRecall tests optimization for recall constraint.
func TestOptimizeForRecall(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "recall",
		Target:       0.95,
		SampleSize:   100,
	}

	resp, err := engine.Optimize(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Greater(t, len(resp.Recommendations), 0)
}

// TestOptimizeResponseStructure tests response message structure.
func TestOptimizeResponseStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.CurrentPerformance)
	assert.NotEmpty(t, resp.Recommendations)
	assert.NotNil(t, resp.AggregateImpact)
	assert.NotEmpty(t, resp.Strategy)
	assert.NotEmpty(t, resp.AnalysisDate)
}

// TestRecommendationStructure tests individual recommendation structure.
func TestRecommendationStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	require.NoError(t, err)
	require.Greater(t, len(resp.Recommendations), 0)

	rec := resp.Recommendations[0]
	assert.NotEmpty(t, rec.Parameter)
	assert.NotEmpty(t, rec.CurrentValue)
	assert.NotEmpty(t, rec.RecommendedValue)
	assert.NotEmpty(t, rec.Rationale)
	assert.NotNil(t, rec.EstimatedImpact)
	assert.Greater(t, rec.ConfidenceScore, float32(0))
	assert.LessOrEqual(t, rec.ConfidenceScore, float32(1))
}

// TestEstimatedImpactStructure tests estimated impact message.
func TestEstimatedImpactStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	require.NoError(t, err)

	impact := resp.AggregateImpact
	assert.NotNil(t, impact)
	// Impact should have some changes
	assert.True(t, impact.RecallDelta != 0 || impact.LatencyDeltaMs != 0 || impact.EnergyDeltaUj != 0)
}

// TestStrategyDetermination tests strategy selection logic.
func TestStrategyDetermination(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	require.NoError(t, err)

	assert.Contains(t, []string{"aggressive", "balanced", "conservative", "none"}, resp.Strategy)
}

// TestRecommendationConfidence tests that recommendations are sorted by confidence.
func TestRecommendationConfidence(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	resp, err := engine.Optimize(context.Background(), req)
	require.NoError(t, err)

	// Verify recommendations are sorted by confidence (descending)
	for i := 1; i < len(resp.Recommendations); i++ {
		assert.GreaterOrEqual(t, resp.Recommendations[i-1].ConfidenceScore, resp.Recommendations[i].ConfidenceScore)
	}
}

// TestOptimizationEngineSetWarpstoreClient tests setting warpstore client on optimization engine.
func TestOptimizationEngineSetWarpstoreClient(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	client := NewWarpstoreClient(logger)
	engine.SetWarpstoreClient(client)

	assert.Equal(t, client, engine.warpstoreClient)
}

// TestOptimizeUnknownConstraint tests handling of unknown constraint.
func TestOptimizeUnknownConstraint(t *testing.T) {
	logger := zaptest.NewLogger(t)
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "unknown_constraint",
		Target:       0.5,
	}

	resp, err := engine.Optimize(context.Background(), req)
	// Should handle gracefully - might return empty recommendations
	assert.NoError(t, err)
	assert.NotNil(t, resp)
}

// TestComputeAggregateImpact tests aggregate impact computation.
func TestComputeAggregateImpact(t *testing.T) {
	recs := []*OptimizationRecommendation{
		{
			Parameter: "nprobe",
			EstimatedImpact: &EstimatedImpact{
				RecallDelta:    -0.05,
				LatencyDeltaMs: -20.0,
				EnergyDeltaUj:  0.0,
				QpsDelta:       1500,
			},
		},
		{
			Parameter: "gpu_refine",
			EstimatedImpact: &EstimatedImpact{
				RecallDelta:    0.02,
				LatencyDeltaMs: -10.0,
				EnergyDeltaUj:  0.0,
				QpsDelta:       500,
			},
		},
	}

	impact := computeAggregateImpact(recs)

	// Aggregate should sum individual impacts
	assert.InDelta(t, float32(-0.03), impact.RecallDelta, 0.001)
	assert.InDelta(t, float32(-30.0), impact.LatencyDeltaMs, 0.001)
	assert.InDelta(t, float32(2000), impact.QpsDelta, 1)
}

// TestComputeAggregateImpactEmpty tests aggregate impact with empty recommendations.
func TestComputeAggregateImpactEmpty(t *testing.T) {
	impact := computeAggregateImpact([]*OptimizationRecommendation{})
	assert.NotNil(t, impact)
	assert.Equal(t, float32(0), impact.RecallDelta)
	assert.Equal(t, float32(0), impact.LatencyDeltaMs)
}

// TestBuildOptimizationKB tests knowledge base construction.
func TestBuildOptimizationKB(t *testing.T) {
	kb := buildOptimizationKB()

	assert.NotNil(t, kb)
	assert.NotNil(t, kb.patterns)
	assert.Greater(t, len(kb.patterns), 0)

	// Verify nprobe pattern exists
	nprobePattern, exists := kb.patterns["nprobe"]
	assert.True(t, exists)
	assert.NotNil(t, nprobePattern)
	assert.Equal(t, "nprobe", nprobePattern.parameter)
	assert.Greater(t, len(nprobePattern.recommendations), 0)
}

// BenchmarkOptimize benchmarks optimization operation.
func BenchmarkOptimize(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	roadmapPlanner, _ := NewRoadmapPlanner(logger)
	engine := NewOptimizationEngine(logger, roadmapPlanner)

	req := &OptimizeRetrievalRequest{
		InstanceAddr: "/nonexistent",
		Constraint:   "latency",
		Target:       50.0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = engine.Optimize(context.Background(), req)
	}
}
