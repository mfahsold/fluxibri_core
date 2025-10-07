// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package graph

import (
	"container/heap"
	"errors"
	"math"
	"math/rand"
	"sort"
	"time"
)

type hnswPoint struct {
	id  int
	vec []float32
}

type hnswIndex struct {
	dims           int
	m              int
	efConstruction int
	baseEfSearch   int
	points         []hnswPoint
	neighbors      [][]int
	entry          int
	rng            *rand.Rand
}

func newHNSWIndex(dims int, opts Options) (*hnswIndex, error) {
	if dims <= 0 {
		return nil, errors.New("hnsw: dimensions must be positive")
	}
	source := rand.NewSource(opts.HNSWSeed)
	if opts.HNSWSeed == 0 {
		source = rand.NewSource(time.Now().UnixNano())
	}
	return &hnswIndex{
		dims:           dims,
		m:              opts.HNSWM,
		efConstruction: opts.HNSWEfConstruction,
		baseEfSearch:   opts.HNSWEfSearch,
		points:         make([]hnswPoint, 0, 1024),
		neighbors:      make([][]int, 0, 1024),
		entry:          -1,
		rng:            rand.New(source),
	}, nil
}

func (h *hnswIndex) Add(id int, vec []float32) error {
	if len(vec) != h.dims {
		return errors.New("hnsw: vector dimension mismatch")
	}
	idx := len(h.points)
	pointCopy := make([]float32, len(vec))
	copy(pointCopy, vec)
	h.points = append(h.points, hnswPoint{id: id, vec: pointCopy})
	h.neighbors = append(h.neighbors, make([]int, 0, h.m))

	if idx == 0 {
		h.entry = 0
		return nil
	}

	ef := h.efConstruction
	candidates := h.searchInternal(pointCopy, ef)
	if len(candidates) == 0 {
		// Fallback: connect to entry directly to avoid isolation
		h.connect(idx, h.entry)
		return nil
	}
	if len(candidates) > h.m {
		candidates = candidates[:h.m]
	}

	for _, cand := range candidates {
		h.connect(idx, cand.index)
	}

	// Occasionally update the entry point to diversify search paths.
	if h.rng.Intn(8) == 0 {
		h.entry = idx
	}
	return nil
}

func (h *hnswIndex) Search(vec []float32, ef int, k int) []hnswCandidate {
	if len(h.points) == 0 {
		return nil
	}
	if len(vec) != h.dims {
		return nil
	}
	if ef <= 0 {
		ef = h.baseEfSearch
	}
	if ef < k {
		ef = k
	}
	results := h.searchInternal(vec, ef)
	if len(results) == 0 {
		return nil
	}
	if len(results) > k {
		results = results[:k]
	}
	out := make([]hnswCandidate, len(results))
	for i, r := range results {
		out[i] = hnswCandidate{
			id:       h.points[r.index].id,
			distance: r.distance,
		}
	}
	return out
}

func (h *hnswIndex) connect(a, b int) {
	if a == b {
		return
	}
	if !h.hasNeighbor(a, b) {
		h.neighbors[a] = append(h.neighbors[a], b)
		if len(h.neighbors[a]) > h.m {
			h.pruneNeighbors(a)
		}
	}
	if !h.hasNeighbor(b, a) {
		h.neighbors[b] = append(h.neighbors[b], a)
		if len(h.neighbors[b]) > h.m {
			h.pruneNeighbors(b)
		}
	}
}

func (h *hnswIndex) pruneNeighbors(node int) {
	nbrs := h.neighbors[node]
	type neighborDist struct {
		index int
		dist  float32
	}
	buf := make([]neighborDist, len(nbrs))
	for i, idx := range nbrs {
		buf[i] = neighborDist{
			index: idx,
			dist:  h.distance(h.points[node].vec, h.points[idx].vec),
		}
	}
	sort.Slice(buf, func(i, j int) bool { return buf[i].dist < buf[j].dist })
	if len(buf) > h.m {
		buf = buf[:h.m]
	}
	out := make([]int, len(buf))
	for i, nd := range buf {
		out[i] = nd.index
	}
	h.neighbors[node] = out
}

func (h *hnswIndex) hasNeighbor(node, candidate int) bool {
	for _, nb := range h.neighbors[node] {
		if nb == candidate {
			return true
		}
	}
	return false
}

type searchCandidate struct {
	index    int
	distance float32
}

type candidateMinHeap []searchCandidate

func (h candidateMinHeap) Len() int            { return len(h) }
func (h candidateMinHeap) Less(i, j int) bool  { return h[i].distance < h[j].distance }
func (h candidateMinHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *candidateMinHeap) Push(x interface{}) { *h = append(*h, x.(searchCandidate)) }
func (h *candidateMinHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type candidateMaxHeap []searchCandidate

func (h candidateMaxHeap) Len() int            { return len(h) }
func (h candidateMaxHeap) Less(i, j int) bool  { return h[i].distance > h[j].distance }
func (h candidateMaxHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *candidateMaxHeap) Push(x interface{}) { *h = append(*h, x.(searchCandidate)) }
func (h *candidateMaxHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

func (h candidateMaxHeap) Peek() searchCandidate {
	if len(h) == 0 {
		return searchCandidate{}
	}
	return h[0]
}

func (h *candidateMaxHeap) Items() []searchCandidate {
	items := make([]searchCandidate, len(*h))
	copy(items, *h)
	return items
}

func (h *hnswIndex) searchInternal(vec []float32, ef int) []searchCandidate {
	if len(h.points) == 0 {
		return nil
	}
	entry := h.entry
	if entry < 0 || entry >= len(h.points) {
		entry = 0
	}

	visited := make(map[int]struct{})
	candidates := &candidateMinHeap{}
	results := &candidateMaxHeap{}

	distEntry := h.distance(vec, h.points[entry].vec)
	heap.Push(candidates, searchCandidate{index: entry, distance: distEntry})
	heap.Push(results, searchCandidate{index: entry, distance: distEntry})
	visited[entry] = struct{}{}

	for candidates.Len() > 0 {
		current := heap.Pop(candidates).(searchCandidate)
		worst := results.Peek()
		if current.distance > worst.distance {
			break
		}
		for _, nb := range h.neighbors[current.index] {
			if _, ok := visited[nb]; ok {
				continue
			}
			visited[nb] = struct{}{}
			d := h.distance(vec, h.points[nb].vec)
			if results.Len() < ef || d < results.Peek().distance {
				heap.Push(candidates, searchCandidate{index: nb, distance: d})
				heap.Push(results, searchCandidate{index: nb, distance: d})
				if results.Len() > ef {
					heap.Pop(results)
				}
			}
		}
	}

	items := results.Items()
	sort.Slice(items, func(i, j int) bool { return items[i].distance < items[j].distance })
	return items
}

func (h *hnswIndex) distance(a, b []float32) float32 {
	var sum float32
	for i := 0; i < h.dims; i++ {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	if math.IsNaN(float64(sum)) {
		return float32(math.Inf(1))
	}
	return sum
}
