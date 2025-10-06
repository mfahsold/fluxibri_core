// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"container/heap"
	"fmt"
	"sort"
)

type pqScore struct {
	id   int
	dist float32
}

type pqScoreMaxHeap []pqScore

func (h pqScoreMaxHeap) Len() int { return len(h) }

func (h pqScoreMaxHeap) Less(i, j int) bool {
	if h[i].dist == h[j].dist {
		return h[i].id > h[j].id
	}
	return h[i].dist > h[j].dist
}

func (h pqScoreMaxHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *pqScoreMaxHeap) Push(x interface{}) {
	*h = append(*h, x.(pqScore))
}

func (h *pqScoreMaxHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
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

	if limit < 0 {
		limit = 0
	}

	capLimit := limit
	if capLimit == 0 || capLimit > len(candidateIDs) {
		capLimit = len(candidateIDs)
	}

	if capLimit == 0 {
		return []int{}, nil
	}

	h := make(pqScoreMaxHeap, 0, capLimit)

	for _, id := range candidateIDs {
		if id < 0 || id >= len(pqCodes) {
			continue
		}

		codes := pqCodes[id]
		if len(codes) != m {
			continue
		}

		var cutoff float32
		if len(h) == capLimit {
			cutoff = h[0].dist
		}
		dist, ok := fastScanAccumulate(codes, distanceTables, cutoff)
		if !ok {
			continue
		}

		if len(h) < capLimit {
			heap.Push(&h, pqScore{id: id, dist: dist})
			continue
		}

		// Replace worst element when the new candidate is better.
		top := h[0]
		if dist < top.dist || (dist == top.dist && id < top.id) {
			heap.Pop(&h)
			heap.Push(&h, pqScore{id: id, dist: dist})
		}
	}

	if len(h) == 0 {
		return nil, fmt.Errorf("no valid PQ candidates")
	}

	// Extract results and order by distance/id for deterministic output.
	selected := make([]pqScore, len(h))
	for idx := len(selected) - 1; idx >= 0; idx-- {
		selected[idx] = heap.Pop(&h).(pqScore)
	}

	sort.Slice(selected, func(i, j int) bool {
		if selected[i].dist == selected[j].dist {
			return selected[i].id < selected[j].id
		}
		return selected[i].dist < selected[j].dist
	})

	if limit == 0 || limit > len(selected) {
		limit = len(selected)
	}

	result := make([]int, limit)
	for i := 0; i < limit; i++ {
		result[i] = selected[i].id
	}
	return result, nil
}

// RankCandidatesByPQ is an exported wrapper so callers outside the query package
// can reuse the fast PQ scoring path without duplicating heap logic.
func RankCandidatesByPQ(candidateIDs []int, pqCodes [][]uint8, distanceTables [][]float32, m int, limit int) ([]int, error) {
	return rankCandidatesByPQ(candidateIDs, pqCodes, distanceTables, m, limit)
}
