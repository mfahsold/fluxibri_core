// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"fmt"
	"sort"
)

// AVQRefiner performs refinement using Anisotropic Vector Quantization (AVQ).
// AVQ uses per-dimension scaling (1/√variance) for better reconstruction accuracy
// than isotropic quantization, while maintaining 4× compression (float32 → uint8).
//
// Stage 2 of three-stage refinement: filters candidates using CPU-only AVQ distance
// estimation before expensive GPU YCbCr refinement.
//
// Cost: ~0.02µs per candidate (CPU-only, no GPU)
// Accuracy: Better than PQ, worse than full YCbCr
type AVQRefiner struct {
	avqCodes [][]uint8 // Per-vector AVQ codes (D dimensions, uint8 quantized)
	mean     []float32 // Per-dimension mean (D dimensions)
	scale    []float32 // Per-dimension scale: 1/√variance (D dimensions)
	dim      int       // Vector dimensionality
}

// NewAVQRefiner creates a new AVQ refiner with the given codes, mean, and scale.
//
// Parameters:
//   - avqCodes: Per-vector AVQ codes (N vectors × D dimensions, uint8)
//   - mean: Per-dimension mean values (D dimensions)
//   - scale: Per-dimension scale factors: 1/√variance (D dimensions)
//
// Returns error if data is inconsistent (nil codes, mismatched dimensions).
func NewAVQRefiner(avqCodes [][]uint8, mean, scale []float32) (*AVQRefiner, error) {
	if avqCodes == nil || len(avqCodes) == 0 {
		return nil, fmt.Errorf("avq codes cannot be nil or empty")
	}
	if mean == nil || scale == nil {
		return nil, fmt.Errorf("mean and scale cannot be nil")
	}
	if len(mean) != len(scale) {
		return nil, fmt.Errorf("mean and scale dimensions mismatch: %d vs %d", len(mean), len(scale))
	}

	dim := len(mean)
	if dim == 0 {
		return nil, fmt.Errorf("dimensionality cannot be zero")
	}

	// Validate all codes have correct dimensionality
	for i, codes := range avqCodes {
		if len(codes) != dim {
			return nil, fmt.Errorf("avq code %d has wrong dimension: expected %d, got %d", i, dim, len(codes))
		}
	}

	return &AVQRefiner{
		avqCodes: avqCodes,
		mean:     mean,
		scale:    scale,
		dim:      dim,
	}, nil
}

// RefineAVQ filters candidates using AVQ distance estimation.
//
// Algorithm:
//  1. For each candidate ID:
//     - Dequantize AVQ codes: value[d] = scale[d] × uint8[d] + mean[d]
//     - Compute Euclidean distance to query
//  2. Sort by distance (ascending)
//  3. Return top-k candidate IDs
//
// Parameters:
//   - query: Query vector (D dimensions, float32)
//   - candidateIDs: Candidate vector IDs to refine
//   - k: Number of results to return
//
// Returns top-k candidate IDs sorted by AVQ distance (ascending).
// Returns error if query dimension mismatch or k invalid.
func (a *AVQRefiner) RefineAVQ(query []float32, candidateIDs []int, k int) ([]int, error) {
	if a == nil {
		return nil, fmt.Errorf("nil AVQRefiner")
	}
	if len(query) != a.dim {
		return nil, fmt.Errorf("query dimension mismatch: expected %d, got %d", a.dim, len(query))
	}
	if k <= 0 {
		return nil, fmt.Errorf("k must be positive, got %d", k)
	}
	if len(candidateIDs) == 0 {
		return nil, nil // Empty input → empty output
	}

	// Compute AVQ distances for all candidates
	type pair struct {
		id   int
		dist float32 // squared distance
	}
	scored := make([]pair, 0, len(candidateIDs))

	for _, id := range candidateIDs {
		if id < 0 || id >= len(a.avqCodes) {
			continue // Skip invalid IDs
		}

		// Compute asymmetric distance (query in float32, candidate dequantized from uint8)
		dist := a.asymmetricDistance(query, id)
		scored = append(scored, pair{id: id, dist: dist})
	}

	if len(scored) == 0 {
		return nil, fmt.Errorf("no valid candidates after AVQ filtering")
	}

	// Sort by distance (ascending)
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id // Tie-break by ID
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

// asymmetricDistance computes Euclidean distance between query (float32) and
// dequantized candidate (uint8 → float32).
//
// Formula: dist² = Σ(query[d] - dequantized[d])² (squared Euclidean distance)
// Dequantization: dequantized[d] = scale[d] × uint8[d] + mean[d]
//
// Cost: O(D) - one pass through dimensions
func (a *AVQRefiner) asymmetricDistance(query []float32, candidateID int) float32 {
	codes := a.avqCodes[candidateID]
	var sum float64 = 0.0

	for d := 0; d < a.dim; d++ {
		// Dequantize: scale × uint8 + mean
		dequantized := a.scale[d]*float32(codes[d]) + a.mean[d]

		// Squared difference
		diff := query[d] - dequantized
		sum += float64(diff * diff)
	}

	return float32(sum)
}

// Dequantize converts uint8 AVQ codes back to float32 vector.
//
// Formula: value[d] = scale[d] × uint8[d] + mean[d]
//
// This is used for debugging/testing. In practice, asymmetricDistance()
// dequantizes inline during distance computation for efficiency.
func (a *AVQRefiner) Dequantize(id int) ([]float32, error) {
	if a == nil {
		return nil, fmt.Errorf("nil AVQRefiner")
	}
	if id < 0 || id >= len(a.avqCodes) {
		return nil, fmt.Errorf("id out of bounds: %d (max: %d)", id, len(a.avqCodes)-1)
	}

	codes := a.avqCodes[id]
	result := make([]float32, a.dim)

	for d := 0; d < a.dim; d++ {
		result[d] = a.scale[d]*float32(codes[d]) + a.mean[d]
	}

	return result, nil
}

// Dim returns the dimensionality of vectors handled by this refiner.
func (a *AVQRefiner) Dim() int {
	if a == nil {
		return 0
	}
	return a.dim
}

// Count returns the number of vectors indexed by this refiner.
func (a *AVQRefiner) Count() int {
	if a == nil {
		return 0
	}
	return len(a.avqCodes)
}
