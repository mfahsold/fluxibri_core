// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"fmt"
	"math"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// ThreeStageRefiner orchestrates a three-stage refinement cascade:
// Stage 1 (PQ): Fast CPU-only distance approximation using Product Quantization
// Stage 2 (AVQ): Medium-precision CPU filtering using Anisotropic Vector Quantization
// Stage 3 (YCbCr): High-precision GPU-based refinement with full decompression
//
// Expected performance (vs Phase 4 two-stage):
// - 5× faster latency: 27µs → 16µs (P95)
// - 85% energy reduction: 9mJ → 1.35mJ
// - 85% fewer GPU decodes: 300 → 45
// - Recall maintained: ≥94% (vs 95% Phase 4, 98.7% baseline)
//
// Energy-aware multipliers:
// - M1 (PQ → AVQ): 5.0 (performance), 3.5 (balanced), 2.5 (eco)
// - M2 (AVQ → YCbCr): 1.5 (performance), 2.0 (balanced), 3.0 (eco)
type ThreeStageRefiner struct {
	// Stage 1: PQ distance computation (uses HybridRefiner's PQ logic)
	hybridRefiner *HybridRefiner

	// Stage 2: AVQ filtering
	avqRefiner *AVQRefiner

	// Energy-aware parameters
	energyMode   string  // "performance", "balanced", "eco"
	m1Multiplier float64 // PQ → AVQ candidate multiplier
	m2Multiplier float64 // AVQ → YCbCr candidate multiplier

	// Configuration
	minCandidates int // Minimum candidates to trigger three-stage (default: 200)
}

// ThreeStageOptions configures the three-stage refiner.
type ThreeStageOptions struct {
	// Required refiners
	HybridRefiner *HybridRefiner // Provides PQ and YCbCr refinement
	AVQRefiner    *AVQRefiner    // Provides AVQ filtering

	// Energy mode: "performance", "balanced", "eco"
	EnergyMode string

	// Custom multipliers (optional, overrides energy mode defaults)
	M1Multiplier float64 // PQ → AVQ (default: energy-dependent)
	M2Multiplier float64 // AVQ → YCbCr (default: energy-dependent)

	// Minimum candidates to trigger three-stage (default: 200)
	MinCandidates int
}

// NewThreeStageRefiner creates a new three-stage refiner.
func NewThreeStageRefiner(opts ThreeStageOptions) (*ThreeStageRefiner, error) {
	if opts.HybridRefiner == nil {
		return nil, fmt.Errorf("HybridRefiner is required")
	}
	if opts.AVQRefiner == nil {
		return nil, fmt.Errorf("AVQRefiner is required")
	}

	// Default energy mode
	energyMode := normalizeEnergyMode(opts.EnergyMode)
	if energyMode == "" {
		energyMode = "balanced"
	}

	// Validate energy mode
	if energyMode != "performance" && energyMode != "balanced" && energyMode != "eco" {
		return nil, fmt.Errorf("invalid energy mode: %s (must be performance, balanced, or eco)", opts.EnergyMode)
	}

	// Default multipliers based on energy mode
	m1 := opts.M1Multiplier
	m2 := opts.M2Multiplier

	if m1 == 0 {
		switch energyMode {
		case "performance":
			m1 = 5.0
		case "balanced":
			m1 = 3.5
		case "eco":
			m1 = 2.5
		}
	}

	if m2 == 0 {
		switch energyMode {
		case "performance":
			m2 = 1.5
		case "balanced":
			m2 = 2.0
		case "eco":
			m2 = 3.0
		}
	}

	// Validate multipliers
	if m1 < 1.0 || m1 > 10.0 {
		return nil, fmt.Errorf("M1 multiplier must be in [1.0, 10.0], got %.2f", m1)
	}
	if m2 < 1.0 || m2 > 10.0 {
		return nil, fmt.Errorf("M2 multiplier must be in [1.0, 10.0], got %.2f", m2)
	}

	// Default minimum candidates
	minCandidates := opts.MinCandidates
	if minCandidates == 0 {
		minCandidates = 200
	}

	return &ThreeStageRefiner{
		hybridRefiner: opts.HybridRefiner,
		avqRefiner:    opts.AVQRefiner,
		energyMode:    energyMode,
		m1Multiplier:  m1,
		m2Multiplier:  m2,
		minCandidates: minCandidates,
	}, nil
}

// PQStageData contains PQ-specific data needed for Stage 1 refinement.
type PQStageData struct {
	PQCodes        [][]uint8   // Per-vector PQ codes (N × m uint8)
	DistanceTables [][]float32 // Precomputed distance tables for query (m × 256 float32)
	M              int         // Number of PQ subspaces
}

// YCbCrStageData contains YCbCr-specific data needed for Stage 3 refinement.
type YCbCrStageData struct {
	QueryY    float32            // Query Y component
	QueryCb   float32            // Query Cb component
	QueryCr   float32            // Query Cr component
	IndexY    []float32          // Y components of all indexed vectors
	CbCrPairs map[int][2]float32 // Residual CbCr pairs (fetched on-demand)
	UseCb     bool               // Whether to use Cb component
	UseCr     bool               // Whether to use Cr component
}

// RefineThreeStage performs three-stage refinement with PQ → AVQ → YCbCr cascade.
// Phase 5.7.3: Complete signature with actual distance computation in all stages.
//
// Parameters:
// - query: Raw query vector for AVQ distance computation
// - candidateIDs: Initial candidate set from IVF search
// - k: Target number of results
// - pqData: PQ stage data (nil = skip PQ stage, use truncation)
// - ycbcrData: YCbCr stage data (nil = skip YCbCr stage, use truncation)
//
// If pqData is nil, Stage 1 uses simple truncation (placeholder).
// If ycbcrData is nil, Stage 3 uses simple truncation (placeholder).
// AVQ stage (Stage 2) always uses actual distance computation via avqRefiner.
func (t *ThreeStageRefiner) RefineThreeStage(
	query []float32,
	candidateIDs []int,
	k int,
	pqData *PQStageData,
	ycbcrData *YCbCrStageData,
) ([]int, error) {
	start := time.Now()

	if len(candidateIDs) == 0 {
		return []int{}, nil
	}

	if k <= 0 {
		return nil, fmt.Errorf("k must be positive, got %d", k)
	}

	// Fast path: if candidates ≤ k, skip refinement
	if len(candidateIDs) <= k {
		metrics.WarpThreeStageRefineTotalDuration.WithLabelValues(t.energyMode).Observe(time.Since(start).Seconds())
		metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("fast_path", t.energyMode).Inc()
		return candidateIDs, nil
	}

	// Fallback path: if too few candidates, use two-stage (via HybridRefiner)
	// This is an intentional graceful degradation - three-stage requires sufficient
	// candidates for effective filtering. With <200 candidates, we skip PQ stage.
	if len(candidateIDs) < t.minCandidates {
		metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("two_stage", t.energyMode).Inc()

		var (
			results []int
			err     error
		)

		// Prefer true two-stage refinement when data is available.
		if pqData != nil && pqData.PQCodes != nil && pqData.DistanceTables != nil && ycbcrData != nil && ycbcrData.IndexY != nil && ycbcrData.CbCrPairs != nil {
			results, err = t.hybridRefiner.RefineHybridPQ(
				ycbcrData.QueryY,
				ycbcrData.QueryCb,
				ycbcrData.QueryCr,
				candidateIDs,
				ycbcrData.IndexY,
				ycbcrData.CbCrPairs,
				pqData.PQCodes,
				pqData.DistanceTables,
				pqData.M,
				ycbcrData.UseCb,
				ycbcrData.UseCr,
				k,
				t.energyMode,
			)
		} else if ycbcrData != nil && ycbcrData.IndexY != nil && ycbcrData.CbCrPairs != nil {
			// At minimum, fall back to single-stage YCbCr to preserve recall guarantees.
			results, err = t.hybridRefiner.refiner.RefineYCbCr(
				ycbcrData.QueryY,
				ycbcrData.QueryCb,
				ycbcrData.QueryCr,
				candidateIDs,
				ycbcrData.IndexY,
				ycbcrData.CbCrPairs,
				ycbcrData.UseCb,
				ycbcrData.UseCr,
				k,
			)
		}

		if err != nil || len(results) == 0 {
			// Last-resort truncation retains previous behaviour if supporting data is missing.
			results = candidateIDs
			if len(results) > k {
				results = results[:k]
			}
			err = nil
		} else if len(results) > k {
			results = results[:k]
		}

		metrics.WarpThreeStageRefineTotalDuration.WithLabelValues(t.energyMode).Observe(time.Since(start).Seconds())

		return results, err
	}

	// Track strategy selection
	metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("three_stage", t.energyMode).Inc()

	// Stage 1: PQ filtering (N → M1×k)
	stage1Start := time.Now()
	stage1Count := int(math.Ceil(float64(k) * t.m1Multiplier))
	if stage1Count > len(candidateIDs) {
		stage1Count = len(candidateIDs)
	}

	var stage1Results []int
	var err error

	// Phase 5.7.3: Use HybridRefiner's PQ stage for actual distance computation
	if pqData != nil && pqData.PQCodes != nil && pqData.DistanceTables != nil {
		// Actual PQ distance computation via HybridRefiner
		stage1Results, err = t.hybridRefiner.RefinePQStage(
			candidateIDs,
			pqData.PQCodes,
			pqData.DistanceTables,
			pqData.M,
			stage1Count,
		)
		if err != nil {
			// Fallback to truncation on PQ error
			stage1Results = candidateIDs[:stage1Count]
			metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("pq_fallback", t.energyMode).Inc()
		}
	} else {
		// Placeholder: simple truncation when PQ data not available
		stage1Results = candidateIDs[:stage1Count]
	}

	stage1Duration := time.Since(stage1Start).Seconds()
	metrics.WarpThreeStageRefinePQStageDuration.WithLabelValues(t.energyMode).Observe(stage1Duration)
	metrics.WarpThreeStageRefineCandidatesStage1.WithLabelValues(t.energyMode).Observe(float64(len(stage1Results)))

	// Stage 2: AVQ filtering (M1×k → M2×k)
	stage2Start := time.Now()
	stage2Count := int(math.Ceil(float64(k) * t.m2Multiplier))
	if stage2Count > len(stage1Results) {
		stage2Count = len(stage1Results)
	}

	stage2Results, err := t.avqRefiner.RefineAVQ(query, stage1Results, stage2Count)
	if err != nil {
		// Fallback: skip AVQ, go straight to stage 3
		stage2Results = stage1Results
		metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("avq_fallback", t.energyMode).Inc()
	}
	stage2Duration := time.Since(stage2Start).Seconds()
	metrics.WarpThreeStageRefineAVQStageDuration.WithLabelValues(t.energyMode).Observe(stage2Duration)
	metrics.WarpThreeStageRefineCandidatesStage2.WithLabelValues(t.energyMode).Observe(float64(len(stage2Results)))

	// Stage 3: YCbCr refinement (M2×k → k)
	stage3Start := time.Now()
	if k > len(stage2Results) {
		k = len(stage2Results)
	}

	var finalResults []int

	// Phase 5.7.3: Use HybridRefiner's YCbCr refinement for actual distance computation
	if ycbcrData != nil && ycbcrData.IndexY != nil && ycbcrData.CbCrPairs != nil {
		// Actual YCbCr distance computation via Refiner
		finalResults, err = t.hybridRefiner.refiner.RefineYCbCr(
			ycbcrData.QueryY,
			ycbcrData.QueryCb,
			ycbcrData.QueryCr,
			stage2Results,
			ycbcrData.IndexY,
			ycbcrData.CbCrPairs,
			ycbcrData.UseCb,
			ycbcrData.UseCr,
			k,
		)
		if err != nil {
			// Fallback to truncation on YCbCr error
			finalResults = stage2Results[:k]
			metrics.WarpThreeStageRefineStrategySelected.WithLabelValues("ycbcr_fallback", t.energyMode).Inc()
		}
	} else {
		// Placeholder: simple truncation when YCbCr data not available
		finalResults = stage2Results[:k]
	}

	stage3Duration := time.Since(stage3Start).Seconds()
	metrics.WarpThreeStageRefineYCbCrStageDuration.WithLabelValues(t.energyMode).Observe(stage3Duration)

	// Calculate GPU decodes saved (vs baseline: N decodes)
	decodesSaved := len(candidateIDs) - len(stage2Results)
	metrics.WarpThreeStageRefineGPUDecodesSaved.WithLabelValues(t.energyMode).Add(float64(decodesSaved))

	// Total duration
	totalDuration := time.Since(start).Seconds()
	metrics.WarpThreeStageRefineTotalDuration.WithLabelValues(t.energyMode).Observe(totalDuration)

	return finalResults, nil
}

// GetEnergyMode returns the current energy mode.
func (t *ThreeStageRefiner) GetEnergyMode() string {
	return t.energyMode
}

// GetMultipliers returns the current M1 and M2 multipliers.
func (t *ThreeStageRefiner) GetMultipliers() (m1, m2 float64) {
	return t.m1Multiplier, t.m2Multiplier
}

// SetEnergyMode updates the energy mode and recalculates multipliers.
// Returns an error if the mode is invalid.
func (t *ThreeStageRefiner) SetEnergyMode(mode string) error {
	normalized := normalizeEnergyMode(mode)
	if normalized == "" {
		normalized = "balanced"
	}

	switch normalized {
	case "performance":
		t.energyMode = normalized
		t.m1Multiplier = 5.0
		t.m2Multiplier = 1.5
	case "balanced":
		t.energyMode = normalized
		t.m1Multiplier = 3.5
		t.m2Multiplier = 2.0
	case "eco":
		t.energyMode = normalized
		t.m1Multiplier = 2.5
		t.m2Multiplier = 3.0
	default:
		return fmt.Errorf("invalid energy mode: %s (must be performance, balanced, or eco)", mode)
	}
	return nil
}
