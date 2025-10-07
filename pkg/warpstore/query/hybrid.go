// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

// HybridRefiner implements two-stage PQ → YCbCr refinement for improved performance.
// Stage 1: Fast PQ filtering (CPU-only) reduces candidate set
// Stage 2: Precise YCbCr refinement (GPU decodes) on filtered candidates
//
// Expected gains: 3× faster, 70% fewer GPU decodes, maintains ≥93% recall.
type HybridRefiner struct {
	refiner                *Refiner
	intermediateMultiplier float64 // N = k × multiplier (default: 3.0)
	customMultiplier       bool    // true when caller overrides default multiplier
	minCandidatesForHybrid int     // Skip hybrid if candidates < this (default: 100)
}

// NewHybridRefiner creates a hybrid refiner with default parameters.
func NewHybridRefiner() *HybridRefiner {
	return &HybridRefiner{
		refiner:                NewRefiner("ycbcr"),
		intermediateMultiplier: 3.0, // Retrieve 3× intermediate candidates
		minCandidatesForHybrid: 100, // Skip hybrid for < 100 candidates
	}
}

// SetIntermediateMultiplier configures how many intermediate candidates to retrieve.
// N = k × multiplier. Higher values improve recall but reduce savings.
// Recommended range: 2.0-4.0.
func (h *HybridRefiner) SetIntermediateMultiplier(multiplier float64) {
	if multiplier < 1.0 {
		multiplier = 1.0
	}
	h.intermediateMultiplier = multiplier
	h.customMultiplier = true
}

// SetMinCandidatesForHybrid sets the threshold below which hybrid refinement is skipped.
// For small candidate sets, single-stage YCbCr is faster than two-stage overhead.
func (h *HybridRefiner) SetMinCandidatesForHybrid(min int) {
	if min < 0 {
		min = 0
	}
	h.minCandidatesForHybrid = min
}

// computeIntermediateSize calculates how many candidates to pass to stage 2.
// Adapts based on energy mode for better efficiency.

func (h *HybridRefiner) computeIntermediateSize(candidateCount, k int, profile energy.Profile) int {
	multiplier := h.intermediateMultiplier
	if multiplier <= 0 {
		multiplier = 3.0
	}

	if !h.customMultiplier {
		multiplier = profile.HybridMultiplier(multiplier)
	}

	// Calculate intermediate size
	intermediate := int(float64(k) * multiplier)

	// Ensure we have at least k candidates (but not more than available)
	if intermediate < k {
		intermediate = k
	}

	// Cap at candidate count
	if intermediate > candidateCount {
		intermediate = candidateCount
	}

	return intermediate
}

// RefineHybridPQ performs two-stage PQ → YCbCr refinement.
// This is the main entry point for hybrid refinement.
//
// Parameters:
//   - queryY, queryCb, queryCr: Query components
//   - candidateIDs: Initial candidate set (from IVF or Y-index)
//   - indexY: Y-component values for all vectors
//   - cbcrPairs: Cb/Cr pairs (for stage 2, fetched lazily)
//   - pqCodes: PQ codes for all vectors (for stage 1)
//   - distanceTables: Pre-computed PQ distance tables
//   - m: Number of PQ subspaces
//   - useCb, useCr: Whether to use Cb/Cr components
//   - k: Final result size
//   - profile: Energy profile controlling intermediate size and PQ-only switch
//
// Returns top-k refined IDs or error.
func (h *HybridRefiner) RefineHybridPQ(
	queryY, queryCb, queryCr float32,
	candidateIDs []int,
	indexY []float32,
	cbcrPairs map[int][2]float32,
	pqCodes [][]uint8,
	distanceTables [][]float32,
	m int,
	useCb, useCr bool,
	k int,
	profile energy.Profile,
) ([]int, error) {
	if len(candidateIDs) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "no candidates for hybrid refinement")
	}
	if k <= 0 {
		return nil, core.WrapError(core.ErrInvalidK, "k must be positive")
	}

	// Skip hybrid for small candidate sets (overhead not worth it)
	if len(candidateIDs) < h.minCandidatesForHybrid {
		return h.refiner.RefineYCbCr(queryY, queryCb, queryCr, candidateIDs, indexY, cbcrPairs, useCb, useCr, k)
	}

	// Compute intermediate size
	intermediateSize := h.computeIntermediateSize(len(candidateIDs), k, profile)

	// Stage 1: PQ filtering (cheap CPU-only)
	intermediateCandidates, err := h.RefinePQStage(candidateIDs, pqCodes, distanceTables, m, intermediateSize)
	if err != nil {
		// Fallback to direct YCbCr if PQ fails
		return h.refiner.RefineYCbCr(queryY, queryCb, queryCr, candidateIDs, indexY, cbcrPairs, useCb, useCr, k)
	}

	// Stage 2: YCbCr refinement on filtered candidates (expensive GPU decodes)
	return h.refiner.RefineYCbCr(queryY, queryCb, queryCr, intermediateCandidates, indexY, cbcrPairs, useCb, useCr, k)
}

// RefinePQStage performs stage 1: PQ distance filtering.
// Returns top-N candidates by PQ distance (CPU-only, no GPU decodes).
// Exported for use by ThreeStageRefiner in Phase 5.7.3.
func (h *HybridRefiner) RefinePQStage(
	candidateIDs []int,
	pqCodes [][]uint8,
	distanceTables [][]float32,
	m int,
	N int,
) ([]int, error) {
	return rankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, N)
}

// RefineYCbCrFallback provides a direct YCbCr refinement path.
// Used when PQ is unavailable or hybrid is not beneficial.
func (h *HybridRefiner) RefineYCbCrFallback(
	queryY, queryCb, queryCr float32,
	candidateIDs []int,
	indexY []float32,
	cbcrPairs map[int][2]float32,
	useCb, useCr bool,
	k int,
) ([]int, error) {
	return h.refiner.RefineYCbCr(queryY, queryCb, queryCr, candidateIDs, indexY, cbcrPairs, useCb, useCr, k)
}

// RefineStrategy determines which refinement strategy to use.
type RefineStrategy int

const (
	// StrategyYCbCr: Direct YCbCr refinement (single-stage, all GPU decodes)
	StrategyYCbCr RefineStrategy = iota

	// StrategyHybrid: Two-stage PQ → YCbCr (reduces GPU decodes)
	StrategyHybrid

	// StrategyPQOnly: PQ-only refinement (no GPU, lower recall)
	StrategyPQOnly

	// StrategyThreeStage: Three-stage PQ → AVQ → YCbCr (Phase 5, max energy savings)
	StrategyThreeStage

	// StrategyExact: Full-vector exact refinement using persisted raw embeddings.
	StrategyExact
)

const (
	defaultExactCandidateCutoff = 128
	defaultExactKThreshold      = 32
)

// ExactStrategyConfig tunes when the planner prefers full-vector reranking.
type ExactStrategyConfig struct {
	MaxCandidates int
	MaxK          int
}

func (cfg ExactStrategyConfig) allowExact(candidateCount, k int) bool {
	if candidateCount <= 0 {
		return false
	}
	cutoff := defaultExactCandidateCutoff
	if cfg.MaxCandidates > 0 {
		cutoff = cfg.MaxCandidates
	}
	if candidateCount > cutoff {
		return false
	}
	kLimit := defaultExactKThreshold
	if cfg.MaxK > 0 {
		kLimit = cfg.MaxK
	}
	return k <= kLimit
}

// SelectStrategy chooses the best refinement strategy based on context.
// Updated in Phase 5.7 to recognize StrategyThreeStage when AVQ data available.
// Phase 6 prototype: add StrategyExact when raw vectors are present.
func SelectStrategy(candidateCount, k int, profile energy.Profile, hasPQ, hasAVQ, hasExact bool, mode string, exactCfg ExactStrategyConfig) RefineStrategy {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "exact" {
		if hasExact {
			return StrategyExact
		}
		return StrategyYCbCr
	}

	// Phase 5.7: Three-stage refinement (PQ → AVQ → YCbCr) when both PQ and AVQ available
	if hasPQ && hasAVQ && candidateCount >= 200 {
		// Three-stage is beneficial for larger candidate sets
		return StrategyThreeStage
	}

	// Prefer exact refinement for small candidate sets when raw vectors exist.
	if hasExact && exactCfg.allowExact(candidateCount, k) {
		return StrategyExact
	}

	// No PQ available → must use YCbCr
	if !hasPQ {
		return StrategyYCbCr
	}

	// Too few candidates → hybrid overhead not worth it
	if candidateCount < 100 {
		return StrategyYCbCr
	}

	if profile.ShouldUsePQOnly(candidateCount) {
		return StrategyPQOnly
	}

	// Default to hybrid for all remaining profiles; performance keeps GPU active
	return StrategyHybrid
}
