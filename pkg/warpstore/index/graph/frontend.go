// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package graph

import (
	"fmt"
	"math"
)

// Frontend prototypes a graph-based ANN front-end. The current implementation is
// intentionally simple: it stores vectors in-memory and performs linear scans.
// This scaffolding lets us plug in an actual HNSW or DiskANN backend in a
// follow-up without changing the store integration points.
type Frontend struct {
	dims    int
	vectors [][]float32
	ids     []int
	built   bool
}

// NewFrontend creates a new prototype front-end.
func NewFrontend(dims int) (*Frontend, error) {
	if dims <= 0 {
		return nil, fmt.Errorf("graph frontend: dims must be positive")
	}
	return &Frontend{dims: dims}, nil
}

// Build ingests the provided vectors. It copies references so callers retain
// ownership of the input slice.
func (f *Frontend) Build(vectors [][]float32, ids []int) error {
	if f == nil {
		return fmt.Errorf("graph frontend: nil receiver")
	}
	if len(vectors) == 0 {
		return fmt.Errorf("graph frontend: no vectors provided")
	}
	if len(vectors) != len(ids) {
		return fmt.Errorf("graph frontend: id count mismatch (vectors=%d ids=%d)", len(vectors), len(ids))
	}
	for i, vec := range vectors {
		if len(vec) != f.dims {
			return fmt.Errorf("graph frontend: vector %d dimension mismatch (got %d want %d)", i, len(vec), f.dims)
		}
		if ids[i] < 0 {
			return fmt.Errorf("graph frontend: negative id %d", ids[i])
		}
	}
	f.vectors = vectors
	f.ids = ids
	f.built = true
	return nil
}

// Search returns the k nearest vectors by squared L2 distance. The linear scan
// keeps the prototype simple and will be replaced with an actual HNSW/DiskANN
// integration in a follow-up patch.
func (f *Frontend) Search(query []float32, k int) ([]int, []float32, error) {
	if f == nil {
		return nil, nil, fmt.Errorf("graph frontend: nil receiver")
	}
	if !f.built {
		return nil, nil, fmt.Errorf("graph frontend: index not built")
	}
	if len(query) != f.dims {
		return nil, nil, fmt.Errorf("graph frontend: query dimension mismatch (got %d want %d)", len(query), f.dims)
	}
	if k <= 0 {
		return nil, nil, fmt.Errorf("graph frontend: invalid k %d", k)
	}
	if k > len(f.vectors) {
		k = len(f.vectors)
	}
	scores := make([]candidate, len(f.vectors))
	for i, vec := range f.vectors {
		var dist float32
		for d := 0; d < f.dims; d++ {
			delta := vec[d] - query[d]
			dist += delta * delta
		}
		scores[i] = candidate{id: f.ids[i], distance: dist}
	}
	// Partial selection (nth_element)
	selectK(scores, k)
	resultIDs := make([]int, k)
	resultDists := make([]float32, k)
	for i := 0; i < k; i++ {
		resultIDs[i] = scores[i].id
		resultDists[i] = scores[i].distance
	}
	return resultIDs, resultDists, nil
}

func selectK(data []candidate, k int) {
	if k >= len(data) {
		return
	}
	quickSelect(data, 0, len(data)-1, k)
}

func quickSelect(data []candidate, left, right, k int) {
	if left >= right {
		return
	}
	pivot := partition(data, left, right)
	if k < pivot {
		quickSelect(data, left, pivot-1, k)
	} else if k > pivot {
		quickSelect(data, pivot+1, right, k)
	}
}

func partition(data []candidate, left, right int) int {
	pivot := data[right].distance
	i := left
	for j := left; j < right; j++ {
		if data[j].distance < pivot || (math.IsNaN(float64(data[j].distance)) && !math.IsNaN(float64(pivot))) {
			data[i], data[j] = data[j], data[i]
			i++
		}
	}
	data[i], data[right] = data[right], data[i]
	return i
}

type candidate struct {
	id       int
	distance float32
}
