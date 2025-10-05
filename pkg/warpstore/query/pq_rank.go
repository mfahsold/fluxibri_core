// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"fmt"
	"sort"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
)

type pqScore struct {
	id   int
	dist float32
}

// rankCandidatesByPQ scores candidates using PQ distance tables and returns the
// top-N candidate IDs sorted by increasing distance (tie-breaking by ID).
func rankCandidatesByPQ(candidateIDs []int, pqCodes [][]uint8, distanceTables [][]float32, m int, limit int) ([]int, error) {
	if pqCodes == nil || distanceTables == nil {
		return nil, fmt.Errorf("PQ data not available")
	}
	if m <= 0 {
		return nil, fmt.Errorf("invalid PQ configuration: subspace count must be positive")
	}
	if len(distanceTables) != m {
		return nil, fmt.Errorf("distance tables length mismatch: got %d, want %d", len(distanceTables), m)
	}

	scored := make([]pqScore, 0, len(candidateIDs))
	values := make([]float32, m)
	ones := onesVector(m)
	for _, id := range candidateIDs {
		if id < 0 || id >= len(pqCodes) {
			continue
		}

		codes := pqCodes[id]
		if len(codes) != m {
			continue
		}

		valid := true
		for i := 0; i < m; i++ {
			centroid := int(codes[i])
			if centroid < 0 || centroid >= len(distanceTables[i]) {
				valid = false
				break
			}
			values[i] = distanceTables[i][centroid]
		}

		if !valid {
			continue
		}

		dist := simd.DotProduct(values, ones)
		scored = append(scored, pqScore{id: id, dist: dist})
	}

	if len(scored) == 0 {
		return nil, fmt.Errorf("no valid PQ candidates")
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].dist == scored[j].dist {
			return scored[i].id < scored[j].id
		}
		return scored[i].dist < scored[j].dist
	})

	if limit < 0 {
		limit = 0
	}
	if limit == 0 {
		return []int{}, nil
	}
	if limit > len(scored) {
		limit = len(scored)
	}

	result := make([]int, limit)
	for i := 0; i < limit; i++ {
		result[i] = scored[i].id
	}
	return result, nil
}

// onesVector returns a cached slice of length n filled with 1.0 values. The returned
// slice must be treated as read-only.
func onesVector(n int) []float32 {
	if n <= 0 {
		return nil
	}
	if v, ok := onesCache.Load(n); ok {
		return v.([]float32)
	}
	ones := make([]float32, n)
	for i := range ones {
		ones[i] = 1.0
	}
	onesCache.Store(n, ones)
	return ones
}

var onesCache sync.Map
