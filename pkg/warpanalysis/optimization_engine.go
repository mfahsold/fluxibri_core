// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"go.uber.org/zap"
)

// OptimizationEngine implements Tool 7: OptimizeRetrievalPipeline
// It combines static optimization patterns (from roadmap) with live metrics
// to recommend configuration parameters that optimize for specified constraints.
type OptimizationEngine struct {
	logger          *zap.Logger
	roadmapPlanner  *RoadmapPlanner
	warpstoreClient *WarpstoreClient
	knowledgeBase   *optimizationKB
}

// optimizationKB holds learned patterns for optimization recommendations.
type optimizationKB struct {
	patterns map[string]*optimizationPattern
}

// optimizationPattern describes known performance relationships.
type optimizationPattern struct {
	parameter       string
	constraints     []string // "latency", "energy", "recall"
	recommendations map[string]*recommendedValue
}

// recommendedValue holds a parameter recommendation and expected impact.
type recommendedValue struct {
	value           string
	rationale       string
	estimatedImpact *EstimatedImpact
	confidence      float32
}

// NewOptimizationEngine creates an optimization engine with built-in patterns.
func NewOptimizationEngine(logger *zap.Logger, roadmapPlanner *RoadmapPlanner) *OptimizationEngine {
	if logger == nil {
		logger = zap.NewNop()
	}

	engine := &OptimizationEngine{
		logger:         logger,
		roadmapPlanner: roadmapPlanner,
		knowledgeBase:  buildOptimizationKB(),
	}

	engine.logger.Info("OptimizationEngine initialized with built-in patterns")
	return engine
}

// Optimize generates optimization recommendations based on current metrics and constraints.
func (e *OptimizationEngine) Optimize(ctx context.Context, req *OptimizeRetrievalRequest) (*OptimizeRetrievalResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("optimize request cannot be nil")
	}

	if req.Constraint == "" {
		return nil, fmt.Errorf("constraint must be specified (latency, energy, or recall)")
	}

	if req.Target <= 0 {
		return nil, fmt.Errorf("target must be positive (got %f)", req.Target)
	}

	startTime := time.Now()

	// Load current metrics from Warp-Core instance
	metricsReq := &InspectStoreMetricsRequest{
		InstanceAddr:     req.InstanceAddr,
		IncludeBreakdown: true,
	}

	metricsResp, err := e.warpstoreClient.InspectMetrics(ctx, metricsReq)
	if err != nil {
		e.logger.Warn("Could not load live metrics, using defaults",
			zap.String("instance_addr", req.InstanceAddr),
			zap.Error(err),
		)
		// Continue with default metrics on error (graceful degradation)
		metricsResp = &InspectStoreMetricsResponse{
			Metrics: &StoreMetrics{
				TotalVectors:     1000000,
				RecentQps:        8400,
				AvgRecallAt_10:   0.95,
				EnergyPerQueryUj: 0.073,
			},
			Status: "degraded",
		}
	}

	currentMetrics := metricsResp.Metrics

	// Generate recommendations based on constraint
	recommendations := e.generateRecommendations(req.Constraint, req.Target, currentMetrics)

	// Sort by confidence (highest first)
	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].ConfidenceScore > recommendations[j].ConfidenceScore
	})

	// Compute aggregate impact
	aggregateImpact := computeAggregateImpact(recommendations)

	// Determine strategy based on constraint
	strategy := e.determineStrategy(req.Constraint, len(recommendations), aggregateImpact)

	response := &OptimizeRetrievalResponse{
		CurrentPerformance: currentMetrics,
		Recommendations:    recommendations,
		AggregateImpact:    aggregateImpact,
		Strategy:           strategy,
		AnalysisDate:       time.Now().Format(time.RFC3339),
	}

	e.logger.Info("Optimization analysis completed",
		zap.String("constraint", req.Constraint),
		zap.Float32("target", req.Target),
		zap.Int("recommendation_count", len(recommendations)),
		zap.String("strategy", strategy),
		zap.Duration("latency", time.Since(startTime)),
	)

	return response, nil
}

// generateRecommendations creates a list of parameter recommendations.
func (e *OptimizationEngine) generateRecommendations(
	constraint string,
	target float32,
	metrics *StoreMetrics,
) []*OptimizationRecommendation {

	recommendations := []*OptimizationRecommendation{}

	switch constraint {
	case "latency":
		recommendations = e.recommendForLatency(target, metrics)
	case "energy":
		recommendations = e.recommendForEnergy(target, metrics)
	case "recall":
		recommendations = e.recommendForRecall(target, metrics)
	default:
		e.logger.Warn("Unknown constraint", zap.String("constraint", constraint))
	}

	return recommendations
}

// recommendForLatency generates recommendations to optimize for query latency.
func (e *OptimizationEngine) recommendForLatency(target float32, metrics *StoreMetrics) []*OptimizationRecommendation {
	recommendations := []*OptimizationRecommendation{}

	// Recommendation 1: Adjust nprobe for IVF
	// Lower nprobe = lower latency but higher recall loss
	currentQPS := float32(8400)
	if metrics != nil && metrics.RecentQps > 0 {
		currentQPS = metrics.RecentQps
	}

	targetLatency := 1000 / float32(target) // ms per query

	rec1 := &OptimizationRecommendation{
		Parameter:        "nprobe",
		CurrentValue:     "32",
		RecommendedValue: "16",
		Rationale:        fmt.Sprintf("Reduce IVF nprobe from 32 to 16 to achieve ~%.0fms latency target", targetLatency),
		EstimatedImpact: &EstimatedImpact{
			RecallDelta:    -0.05,
			LatencyDeltaMs: -20.0,
			QpsDelta:       1500,
		},
		ConfidenceScore: 0.85,
	}
	recommendations = append(recommendations, rec1)

	// Recommendation 2: Enable GPU accelerated refinement
	rec2 := &OptimizationRecommendation{
		Parameter:        "gpu_refine",
		CurrentValue:     "disabled",
		RecommendedValue: "enabled",
		Rationale:        "Enable GPU-accelerated PQ refinement to reduce CPU bottleneck",
		EstimatedImpact: &EstimatedImpact{
			RecallDelta:    0.02,
			LatencyDeltaMs: -10.0,
			QpsDelta:       500,
		},
		ConfidenceScore: 0.78,
	}
	recommendations = append(recommendations, rec2)

	return recommendations
}

// recommendForEnergy generates recommendations to optimize for energy efficiency.
func (e *OptimizationEngine) recommendForEnergy(target float32, metrics *StoreMetrics) []*OptimizationRecommendation {
	recommendations := []*OptimizationRecommendation{}

	currentEnergy := float32(0.073)
	if metrics != nil && metrics.EnergyPerQueryUj > 0 {
		currentEnergy = metrics.EnergyPerQueryUj
	}

	// Recommendation 1: Reduce GPU decode frequency
	rec1 := &OptimizationRecommendation{
		Parameter:        "gpu_threshold",
		CurrentValue:     "1.0",
		RecommendedValue: "0.7",
		Rationale:        "Lower GPU threshold to skip PQ decode on >70% similarity matches",
		EstimatedImpact: &EstimatedImpact{
			RecallDelta:    -0.03,
			EnergyDeltaUj:  -0.020,
			LatencyDeltaMs: 5.0,
		},
		ConfidenceScore: 0.82,
	}
	recommendations = append(recommendations, rec1)

	// Recommendation 2: Enable compression bypass
	rec2 := &OptimizationRecommendation{
		Parameter:        "compression_mode",
		CurrentValue:     "pq_avq",
		RecommendedValue: "pq_only",
		Rationale:        "Skip AVQ refinement stage to reduce compute; trade-off: -2% recall",
		EstimatedImpact: &EstimatedImpact{
			RecallDelta:    -0.02,
			EnergyDeltaUj:  -0.015,
			LatencyDeltaMs: 3.0,
		},
		ConfidenceScore: 0.75,
	}
	recommendations = append(recommendations, rec2)

	return recommendations
}

// recommendForRecall generates recommendations to optimize for recall quality.
func (e *OptimizationEngine) recommendForRecall(target float32, metrics *StoreMetrics) []*OptimizationRecommendation {
	recommendations := []*OptimizationRecommendation{}

	currentRecall := float32(0.95)
	if metrics != nil && metrics.AvgRecallAt_10 > 0 {
		currentRecall = metrics.AvgRecallAt_10
	}

	if target > currentRecall {
		// Increase recall
		rec1 := &OptimizationRecommendation{
			Parameter:        "nprobe",
			CurrentValue:     "32",
			RecommendedValue: "64",
			Rationale:        fmt.Sprintf("Increase IVF nprobe from 32 to 64 to improve recall from %.2f to %.2f", currentRecall, target),
			EstimatedImpact: &EstimatedImpact{
				RecallDelta:    0.03,
				LatencyDeltaMs: 15.0,
				QpsDelta:       -800,
			},
			ConfidenceScore: 0.88,
		}
		recommendations = append(recommendations, rec1)

		rec2 := &OptimizationRecommendation{
			Parameter:        "refinement_stage",
			CurrentValue:     "pq",
			RecommendedValue: "pq_avq",
			Rationale:        "Enable three-stage refinement (PQ+AVQ) for better recall accuracy",
			EstimatedImpact: &EstimatedImpact{
				RecallDelta:    0.04,
				LatencyDeltaMs: 8.0,
				QpsDelta:       -300,
			},
			ConfidenceScore: 0.8,
		}
		recommendations = append(recommendations, rec2)
	} else {
		// Decrease recall to improve speed
		rec1 := &OptimizationRecommendation{
			Parameter:        "nprobe",
			CurrentValue:     "32",
			RecommendedValue: "16",
			Rationale:        fmt.Sprintf("Reduce IVF nprobe from 32 to 16; recall will drop to ~%.2f", currentRecall-0.05),
			EstimatedImpact: &EstimatedImpact{
				RecallDelta:    -0.05,
				LatencyDeltaMs: -20.0,
				QpsDelta:       1500,
			},
			ConfidenceScore: 0.85,
		}
		recommendations = append(recommendations, rec1)
	}

	return recommendations
}

// determineStrategy selects an optimization strategy based on recommendations.
func (e *OptimizationEngine) determineStrategy(constraint string, recCount int, impact *EstimatedImpact) string {
	if recCount == 0 {
		return "none"
	}

	// Choose strategy based on impact magnitude
	if impact == nil {
		return "conservative"
	}

	absRecallImpact := math.Abs(float64(impact.RecallDelta))
	absLatencyImpact := math.Abs(float64(impact.LatencyDeltaMs))

	// If large positive impact in target constraint, use aggressive
	switch constraint {
	case "latency":
		if absLatencyImpact > 15 {
			return "aggressive"
		}
	case "energy":
		if impact.EnergyDeltaUj < -0.02 {
			return "aggressive"
		}
	case "recall":
		if impact.RecallDelta > 0.04 {
			return "aggressive"
		}
	}

	// If minimal recall loss (<3%), use balanced
	if absRecallImpact < 0.03 {
		return "balanced"
	}

	// Otherwise conservative
	return "conservative"
}

// computeAggregateImpact combines impacts across all recommendations.
func computeAggregateImpact(recs []*OptimizationRecommendation) *EstimatedImpact {
	if len(recs) == 0 {
		return &EstimatedImpact{}
	}

	var totalRecallDelta, totalLatencyDelta, totalEnergyDelta, totalQpsDelta float32

	for _, rec := range recs {
		if rec.EstimatedImpact == nil {
			continue
		}
		totalRecallDelta += rec.EstimatedImpact.RecallDelta
		totalLatencyDelta += rec.EstimatedImpact.LatencyDeltaMs
		totalEnergyDelta += rec.EstimatedImpact.EnergyDeltaUj
		totalQpsDelta += rec.EstimatedImpact.QpsDelta
	}

	return &EstimatedImpact{
		RecallDelta:    totalRecallDelta,
		LatencyDeltaMs: totalLatencyDelta,
		EnergyDeltaUj:  totalEnergyDelta,
		QpsDelta:       totalQpsDelta,
	}
}

// buildOptimizationKB constructs the knowledge base of optimization patterns.
func buildOptimizationKB() *optimizationKB {
	kb := &optimizationKB{
		patterns: make(map[string]*optimizationPattern),
	}

	// Pattern 1: nprobe tuning for IVF indices
	kb.patterns["nprobe"] = &optimizationPattern{
		parameter:   "nprobe",
		constraints: []string{"latency", "recall"},
		recommendations: map[string]*recommendedValue{
			"low":  {value: "8", rationale: "Fast search but lower recall"},
			"mid":  {value: "32", rationale: "Balanced performance"},
			"high": {value: "64", rationale: "Thorough search, higher recall"},
		},
	}

	// Pattern 2: GPU refinement toggle
	kb.patterns["gpu_refine"] = &optimizationPattern{
		parameter:   "gpu_refine",
		constraints: []string{"latency", "energy"},
		recommendations: map[string]*recommendedValue{
			"enabled":  {value: "true", rationale: "Faster but uses GPU"},
			"disabled": {value: "false", rationale: "CPU-only, lower power"},
		},
	}

	return kb
}

// SetWarpstoreClient sets the client for fetching live metrics.
func (e *OptimizationEngine) SetWarpstoreClient(client *WarpstoreClient) {
	e.warpstoreClient = client
}
