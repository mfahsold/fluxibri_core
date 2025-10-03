// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"fmt"
	"sort"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

// HybridRefiner implements two-stage PQ → YCbCr refinement for improved performance.
// Stage 1: Fast PQ filtering (CPU-only) reduces candidate set
// Stage 2: Precise YCbCr refinement (GPU decodes) on filtered candidates
//
// Expected gains: 3× faster, 70% fewer GPU decodes, maintains ≥93% recall.
type HybridRefiner struct {
	refiner                *Refiner
	intermediateMultiplier float64 // N = k × multiplier (default: 3.0)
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
func (h *HybridRefiner) computeIntermediateSize(candidateCount, k int, energyMode string) int {
	multiplier := h.intermediateMultiplier

	// Adjust multiplier based on energy mode
	switch energyMode {
	case "performance":
		multiplier = 3.5 // More candidates for best recall
	case "eco", "battery", "low", "powersave":
		multiplier = 2.0 // Fewer GPU decodes
	case "balanced", "":
		multiplier = 3.0 // Default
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
//   - energyMode: Current energy mode (affects intermediate size)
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
	energyMode string,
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
	intermediateSize := h.computeIntermediateSize(len(candidateIDs), k, energyMode)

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
	if pqCodes == nil || distanceTables == nil {
		return nil, fmt.Errorf("PQ data not available")
	}

	type pair struct {
		id   int
		dist float32
	}

	scored := make([]pair, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if id < 0 || id >= len(pqCodes) {
			continue
		}

		codes := pqCodes[id]
		if len(codes) != m {
			continue
		}

		// Compute PQ distance using distance tables
		var dist float32
		valid := true
		for i := 0; i < m; i++ {
			centroid := int(codes[i])
			if centroid < 0 || centroid >= len(distanceTables[i]) {
				valid = false
				break
			}
			dist += distanceTables[i][centroid]
		}

		if !valid {
			continue
		}

		scored = append(scored, pair{id: id, dist: dist})
	}

	if len(scored) == 0 {
		return nil, fmt.Errorf("no valid PQ candidates")
	}

	// Sort by PQ distance
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id // Stable sort
		}
		return scored[i].dist < scored[j].dist
	})

	// Return top-N
	if N > len(scored) {
		N = len(scored)
	}
	result := make([]int, N)
	for i := 0; i < N; i++ {
		result[i] = scored[i].id
	}

	return result, nil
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
)

// SelectStrategy chooses the best refinement strategy based on context.
// Updated in Phase 5.7 to recognize StrategyThreeStage when AVQ data available.
func SelectStrategy(candidateCount, k int, energyMode string, hasPQ, hasAVQ bool) RefineStrategy {
	// Phase 5.7: Three-stage refinement (PQ → AVQ → YCbCr) when both PQ and AVQ available
	if hasPQ && hasAVQ && candidateCount >= 200 {
		// Three-stage is beneficial for larger candidate sets
		return StrategyThreeStage
	}

	// No PQ available → must use YCbCr
	if !hasPQ {
		return StrategyYCbCr
	}

	// Too few candidates → hybrid overhead not worth it
	if candidateCount < 100 {
		return StrategyYCbCr
	}

	// Eco mode with many candidates → try PQ-only (skip GPU entirely)
	switch energyMode {
	case "eco", "battery", "low", "powersave":
		if candidateCount > 1000 {
			return StrategyPQOnly // Aggressively save energy
		}
		return StrategyHybrid // Still use hybrid for moderate sets

	case "performance":
		return StrategyHybrid // Always use hybrid for best speed

	default: // balanced
		return StrategyHybrid // Default: balanced hybrid
	}
}
