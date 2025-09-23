// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_hnsw

package memvid

import (
	"math"
	"math/rand"
	"sort"
	"strings"
)

type hnswIndex struct {
	vectors [][]float32
	links   [][]int
	m       int
	dist    func([]float32, []float32) float64
}

func newHNSW(m int) *hnswIndex { return newHNSWMetric(m, "L2") }

func newHNSWMetric(m int, metric string) *hnswIndex {
	h := &hnswIndex{m: m}
	switch strings.ToUpper(metric) {
	case "COSINE":
		h.dist = cosineDist
	default:
		h.dist = l2
	}
	return h
}

func l2(a, b []float32) float64 {
	sum := 0.0
	for i := range a {
		d := float64(a[i] - b[i])
		sum += d * d
	}
	return math.Sqrt(sum)
}

func cosineDist(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		v := float64(a[i])
		w := float64(b[i])
		dot += v * w
		na += v * v
		nb += w * w
	}
	if na == 0 || nb == 0 {
		return 1
	}
	return 1 - dot/(math.Sqrt(na)*math.Sqrt(nb))
}

func (h *hnswIndex) Add(id int, vec []float64) {
	if id != len(h.vectors) {
		return
	}
	h.vectors = append(h.vectors, to32(vec))
	h.links = append(h.links, []int{})
	if len(h.vectors) == 1 {
		return
	}
	// connect to M nearest neighbours by distance metric
	type pair struct {
		id   int
		dist float64
	}
	ps := make([]pair, len(h.vectors)-1)
	for i := 0; i < len(h.vectors)-1; i++ {
		ps[i] = pair{i, h.dist(to32(vec), h.vectors[i])}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].dist < ps[j].dist })
	m := h.m
	if m > len(ps) {
		m = len(ps)
	}
	neighbours := make([]int, m)
	for i := 0; i < m; i++ {
		neighbours[i] = ps[i].id
		h.links[ps[i].id] = append(h.links[ps[i].id], id)
	}
	h.links[id] = neighbours
}

func (h *hnswIndex) Search(vec []float64, k int) []int {
	if len(h.vectors) == 0 {
		return nil
	}
	qvec := to32(vec)
	curr := rand.Intn(len(h.vectors))
	best := curr
	bestDist := h.dist(qvec, h.vectors[curr])
	visited := map[int]bool{curr: true}
	improved := true
	for improved {
		improved = false
		for _, nb := range h.links[curr] {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			d := h.dist(qvec, h.vectors[nb])
			if d < bestDist {
				bestDist = d
				best = nb
				curr = nb
				improved = true
				break
			}
		}
	}
	type pair struct {
		id   int
		dist float64
	}
	results := []pair{{best, bestDist}}
	visited = map[int]bool{best: true}
	q := []int{best}
	for len(q) > 0 {
		n := q[0]
		q = q[1:]
		for _, nb := range h.links[n] {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			d := h.dist(qvec, h.vectors[nb])
			results = append(results, pair{nb, d})
			q = append(q, nb)
		}
	}
	sort.Slice(results, func(i, j int) bool { return results[i].dist < results[j].dist })
	if k > len(results) {
		k = len(results)
	}
	ids := make([]int, k)
	for i := 0; i < k; i++ {
		ids[i] = results[i].id
	}
	return ids
}

// to32 converts a float64 slice to float32 without extra allocations when
// already typed correctly.
func to32(vec []float64) []float32 {
	res := make([]float32, len(vec))
	for i, v := range vec {
		res[i] = float32(v)
	}
	return res
}
