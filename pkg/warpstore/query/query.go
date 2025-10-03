// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authorspackage query

//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package query provides query planning and refinement logic for Warp-Core retrieval.
// This package implements the two-stage search pipeline: coarse candidate selection
// (Y-component) followed by precise refinement (full Y+Cb+Cr or PQ).
package query

import (
	"fmt"
	"math"
	"sort"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

// Planner encapsulates query planning decisions (IVF vs. linear, refinement strategy).
type Planner struct {
	useIVF              bool
	candidateMultiplier int
	refineMode          string // "ycbcr", "pq", or "auto"
}

// NewPlanner creates a query planner with the given configuration.
func NewPlanner(useIVF bool, candidateMultiplier int, refineMode string) *Planner {
	if candidateMultiplier <= 0 {
		candidateMultiplier = 10 // Default from OPT-06
	}
	if refineMode == "" {
		refineMode = "auto"
	}
	return &Planner{
		useIVF:              useIVF,
		candidateMultiplier: candidateMultiplier,
		refineMode:          refineMode,
	}
}

// CandidateCount returns the number of candidates to retrieve for refinement.
func (p *Planner) CandidateCount(k int) int {
	return k * p.candidateMultiplier
}

// ShouldUseIVF returns whether to use IVF for this query.
func (p *Planner) ShouldUseIVF() bool {
	return p.useIVF
}

// RefineMode returns the refinement strategy.
func (p *Planner) RefineMode() string {
	return p.refineMode
}

// Refiner performs distance-based refinement on candidate vectors.
type Refiner struct {
	// mode determines refinement strategy: "y", "ycbcr", "pq"
	mode string
}

// NewRefiner creates a refiner with the specified mode.
func NewRefiner(mode string) *Refiner {
	if mode == "" {
		mode = "ycbcr"
	}
	return &Refiner{mode: mode}
}

// RefineYOnly re-ranks candidates by Y-component distance only.
// Used when Cb/Cr data is unavailable (fast but less accurate).
func (r *Refiner) RefineYOnly(queryY float32, candidateIDs []int, indexY []float32, k int) ([]int, error) {
	if len(candidateIDs) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "no candidates to refine")
	}
	if k <= 0 {
		return nil, core.WrapError(core.ErrInvalidK, "k must be positive")
	}

	type pair struct {
		id   int
		dist float32
	}

	scored := make([]pair, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if id < 0 || id >= len(indexY) {
			continue // Skip invalid IDs
		}
		dy := indexY[id] - queryY
		scored = append(scored, pair{id: id, dist: dy * dy})
	}

	if len(scored) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "all candidates invalid")
	}

	// Sort by distance
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id // Stable sort
		}
		return scored[i].dist < scored[j].dist
	})

	// Return top-k
	if k > len(scored) {
		k = len(scored)
	}
	result := make([]int, k)
	for i := 0; i < k; i++ {
		result[i] = scored[i].id
	}
	return result, nil
}

// RefineYCbCr re-ranks candidates by full Y+Cb+Cr distance.
// This is the primary refinement mode for Warp-Core.
func (r *Refiner) RefineYCbCr(
	queryY, queryCb, queryCr float32,
	candidateIDs []int,
	indexY []float32,
	cbcrPairs map[int][2]float32,
	useCb, useCr bool,
	k int,
) ([]int, error) {
	if len(candidateIDs) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "no candidates to refine")
	}
	if k <= 0 {
		return nil, core.WrapError(core.ErrInvalidK, "k must be positive")
	}

	type pair struct {
		id   int
		dist float64
	}

	scored := make([]pair, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if id < 0 || id >= len(indexY) {
			continue
		}

		// Y distance
		dy := indexY[id] - queryY
		d2 := float64(dy * dy)

		// Add Cb/Cr distance if available
		if (useCb || useCr) && cbcrPairs != nil {
			pairCbCr, ok := cbcrPairs[id]
			if ok {
				if useCb {
					dcb := pairCbCr[0] - queryCb
					d2 += float64(dcb * dcb)
				}
				if useCr {
					dcr := pairCbCr[1] - queryCr
					d2 += float64(dcr * dcr)
				}
			}
		}

		scored = append(scored, pair{id: id, dist: d2})
	}

	if len(scored) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "all candidates invalid")
	}

	// Sort by distance
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id
		}
		return scored[i].dist < scored[j].dist
	})

	// Return top-k
	if k > len(scored) {
		k = len(scored)
	}
	result := make([]int, k)
	for i := 0; i < k; i++ {
		result[i] = scored[i].id
	}
	return result, nil
}

// RefinePQ re-ranks candidates using Product Quantization distance tables.
// Fast approximate refinement for large-scale retrieval (Phase 4 prep).
func (r *Refiner) RefinePQ(
	candidateIDs []int,
	pqCodes [][]uint8,
	distanceTables [][]float32,
	m int, // Number of subspaces
	k int,
) ([]int, error) {
	if len(candidateIDs) == 0 {
		return nil, core.WrapError(core.ErrNoCandidates, "no candidates to refine")
	}
	if k <= 0 {
		return nil, core.WrapError(core.ErrInvalidK, "k must be positive")
	}
	if len(distanceTables) != m {
		return nil, fmt.Errorf("distance tables length mismatch: got %d, want %d", len(distanceTables), m)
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

		// Compute PQ distance: sum of table lookups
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
		return nil, core.WrapError(core.ErrNoCandidates, "no valid PQ candidates")
	}

	// Sort by distance
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id
		}
		return scored[i].dist < scored[j].dist
	})

	// Return top-k
	if k > len(scored) {
		k = len(scored)
	}
	result := make([]int, k)
	for i := 0; i < k; i++ {
		result[i] = scored[i].id
	}
	return result, nil
}

// AdaptiveThreshold computes a dynamic refinement threshold (τ) based on
// candidate distance distribution. Uses exponential moving average (EMA)
// with energy-aware scaling.
type AdaptiveThreshold struct {
	floor        float32 // Minimum threshold
	scale        float32 // Stddev multiplier
	alpha        float32 // EMA smoothing factor (0-1)
	current      float32 // Current threshold value
	energyFactor float32 // Energy mode scaling (0.88-1.12)
}

// NewAdaptiveThreshold creates an adaptive threshold with the given parameters.
func NewAdaptiveThreshold(floor, scale, alpha float32) *AdaptiveThreshold {
	if alpha <= 0 || alpha > 1 {
		alpha = 0.3 // Default from OPT-11
	}
	if floor <= 0 {
		floor = 0.05
	}
	return &AdaptiveThreshold{
		floor:        floor,
		scale:        scale,
		alpha:        alpha,
		current:      floor,
		energyFactor: 1.0, // Neutral
	}
}

// SetEnergyMode adjusts the energy scaling factor based on power profile.
func (a *AdaptiveThreshold) SetEnergyMode(mode string) {
	switch mode {
	case "performance":
		a.energyFactor = 0.88 // Tighter threshold (more refinement)
	case "eco", "battery", "low", "powersave":
		a.energyFactor = 1.12 // Looser threshold (less refinement)
	default:
		a.energyFactor = 1.0 // Balanced
	}
}

// Update computes a new threshold based on candidate distances.
// Returns the updated threshold value.
func (a *AdaptiveThreshold) Update(distances []float32, queryResidual float32) float32 {
	if len(distances) == 0 {
		return a.floor
	}

	// Compute mean and stddev
	n := float64(len(distances))
	var sum, sumsq, maxVal float64
	for _, d := range distances {
		val := float64(d)
		sum += val
		sumsq += val * val
		if val > maxVal {
			maxVal = val
		}
	}

	mean := sum / n
	variance := sumsq/n - mean*mean
	if variance < 0 {
		variance = 0
	}
	std := math.Sqrt(variance + 1e-9)

	// Compute dynamic threshold
	base := mean + float64(queryResidual)
	dynamic := base + float64(a.scale)*std

	// Clamp to reasonable range
	upper := maxVal + float64(queryResidual) + std
	if upper > 0 && dynamic > upper {
		dynamic = upper
	}

	// Apply energy scaling
	dynamic *= float64(a.energyFactor)

	// Apply floor
	if dynamic < float64(a.floor) {
		dynamic = float64(a.floor)
	}

	// Exponential moving average (EMA)
	prev := float64(a.current)
	if prev <= 0 {
		prev = float64(a.floor)
	}

	newTau := (1-float64(a.alpha))*prev + float64(a.alpha)*dynamic

	// Limit rate of change (±35% or 0.02, whichever is larger)
	deltaLimit := math.Max(prev*0.35, 0.02)
	diff := newTau - prev
	if diff > deltaLimit {
		newTau = prev + deltaLimit
	} else if diff < -deltaLimit {
		newTau = prev - deltaLimit
	}

	// Final floor check
	if newTau < float64(a.floor) {
		newTau = float64(a.floor)
	}

	a.current = float32(newTau)
	return a.current
}

// Current returns the current threshold value.
func (a *AdaptiveThreshold) Current() float32 {
	return a.current
}

// Reset resets the threshold to the floor value.
func (a *AdaptiveThreshold) Reset() {
	a.current = a.floor
}
