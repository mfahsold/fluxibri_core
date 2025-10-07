// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package graph

import (
	"fmt"
	"math"
	"sort"
)

const (
	modeLinear = "linear"
	modeHNSW   = "hnsw"
)

// Options configure the graph front-end implementation.
type Options struct {
	Mode               string
	HNSWM              int
	HNSWEfSearch       int
	HNSWEfConstruction int
	HNSWSeed           int64
}

// Frontend provides an ANN front-end that can be backed by different graph
// implementations (linear scan, HNSW, etc.). The struct remains small so the
// store can embed it without incurring third-party dependencies.
type Frontend struct {
	dims    int
	mode    string
	opts    Options
	vectors [][]float32
	ids     []int
	hnsw    *hnswIndex
	built   bool
}

// NewFrontend creates a new front-end with the provided options.
func NewFrontend(dims int, opts Options) (*Frontend, error) {
	if dims <= 0 {
		return nil, fmt.Errorf("graph frontend: dims must be positive")
	}
	if opts.Mode == "" {
		opts.Mode = modeLinear
	}
	switch opts.Mode {
	case modeLinear, modeHNSW:
	default:
		return nil, fmt.Errorf("graph frontend: unsupported mode %q", opts.Mode)
	}
	if opts.HNSWM <= 0 {
		opts.HNSWM = 16
	}
	if opts.HNSWEfConstruction <= 0 {
		opts.HNSWEfConstruction = 200
	}
	if opts.HNSWEfSearch <= 0 {
		opts.HNSWEfSearch = 64
	}
	return &Frontend{dims: dims, mode: opts.Mode, opts: opts}, nil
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
	if f.mode == modeHNSW {
		hnsw, err := newHNSWIndex(f.dims, f.opts)
		if err != nil {
			return err
		}
		for i := range vectors {
			if err := hnsw.Add(ids[i], vectors[i]); err != nil {
				return err
			}
		}
		f.hnsw = hnsw
	}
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
	switch f.mode {
	case modeHNSW:
		return f.searchHNSW(query, k)
	default:
		return f.searchLinear(query, k)
	}
}

func (f *Frontend) searchLinear(query []float32, k int) ([]int, []float32, error) {
	n := len(f.vectors)
	if k > n {
		k = n
	}
	scores := make([]candidate, n)
	for i, vec := range f.vectors {
		var dist float32
		for d := 0; d < f.dims; d++ {
			delta := vec[d] - query[d]
			dist += delta * delta
		}
		scores[i] = candidate{id: f.ids[i], distance: dist}
	}
	selectK(scores, k)
	resultIDs := make([]int, k)
	resultDists := make([]float32, k)
	for i := 0; i < k; i++ {
		resultIDs[i] = scores[i].id
		resultDists[i] = scores[i].distance
	}
	return resultIDs, resultDists, nil
}

func (f *Frontend) searchHNSW(query []float32, k int) ([]int, []float32, error) {
	if f.hnsw == nil {
		return nil, nil, fmt.Errorf("graph frontend: hnsw index not initialised")
	}
	ef := f.opts.HNSWEfSearch
	if twok := k * 2; twok > ef {
		ef = twok
	}
	results := f.hnsw.Search(query, ef, k)
	if len(results) == 0 {
		return nil, nil, fmt.Errorf("graph frontend: hnsw search returned no candidates")
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].distance < results[j].distance
	})
	if len(results) > k {
		results = results[:k]
	}
	outIDs := make([]int, len(results))
	outDists := make([]float32, len(results))
	for i, res := range results {
		outIDs[i] = res.id
		outDists[i] = res.distance
	}
	return outIDs, outDists, nil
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

type hnswCandidate struct {
	id       int
	distance float32
}
