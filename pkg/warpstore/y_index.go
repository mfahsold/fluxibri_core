// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"math"
	"sort"
)

type yIndex interface {
	Search(target float32, k int) []int
}

type quantisedYIndex struct {
	centroids []float32
	members   [][]int
	idToValue map[int]float32
	nprobe    int
}

func buildQuantisedYIndex(values []float32, ids []int, nlist, nprobe int) *quantisedYIndex {
	if len(values) == 0 || nlist <= 1 {
		return nil
	}
	if nlist > len(values) {
		nlist = len(values)
	}
	if nlist <= 1 {
		return nil
	}
	if nprobe <= 0 {
		nprobe = int(math.Ceil(math.Sqrt(float64(nlist))))
		if nprobe <= 0 {
			nprobe = 1
		}
	}
	minVal, maxVal := values[0], values[0]
	for _, v := range values {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	centroids := make([]float64, nlist)
	step := float64(maxVal-minVal) / float64(nlist)
	if step == 0 {
		step = 1
	}
	for i := range centroids {
		centroids[i] = float64(minVal) + step*float64(i) + step/2
	}
	assignments := make([]int, len(values))
	for iter := 0; iter < 8; iter++ {
		moved := false
		for i, v := range values {
			closest := 0
			best := math.Abs(float64(v) - centroids[0])
			for c := 1; c < len(centroids); c++ {
				dist := math.Abs(float64(v) - centroids[c])
				if dist < best {
					best = dist
					closest = c
				}
			}
			if assignments[i] != closest {
				assignments[i] = closest
				moved = true
			}
		}
		sums := make([]float64, len(centroids))
		counts := make([]int, len(centroids))
		for i, cluster := range assignments {
			sums[cluster] += float64(values[i])
			counts[cluster]++
		}
		for c := range centroids {
			if counts[c] == 0 {
				centroids[c] = float64(values[c%len(values)])
				continue
			}
			centroids[c] = sums[c] / float64(counts[c])
		}
		if !moved {
			break
		}
	}
	memberLists := make([][]int, len(centroids))
	idToValue := make(map[int]float32, len(ids))
	for i, cluster := range assignments {
		memberLists[cluster] = append(memberLists[cluster], ids[i])
		idToValue[ids[i]] = values[i]
	}
	floatCentroids := make([]float32, len(centroids))
	for i, c := range centroids {
		floatCentroids[i] = float32(c)
	}
	return &quantisedYIndex{
		centroids: floatCentroids,
		members:   memberLists,
		idToValue: idToValue,
		nprobe:    nprobe,
	}
}

func (q *quantisedYIndex) Search(target float32, k int) []int {
	if q == nil {
		return nil
	}
	type centroidDist struct {
		idx  int
		dist float32
	}
	cds := make([]centroidDist, len(q.centroids))
	for i, c := range q.centroids {
		cds[i] = centroidDist{idx: i, dist: float32(math.Abs(float64(c - target)))}
	}
	sort.Slice(cds, func(i, j int) bool { return cds[i].dist < cds[j].dist })
	nprobe := q.nprobe
	if nprobe <= 0 || nprobe > len(cds) {
		nprobe = len(cds)
	}
	type candidate struct {
		id   int
		dist float32
	}
	candidates := make([]candidate, 0, k*q.nprobe)
	for i := 0; i < nprobe; i++ {
		clusterIdx := cds[i].idx
		for _, id := range q.members[clusterIdx] {
			val, ok := q.idToValue[id]
			if !ok {
				continue
			}
			dist := float32(math.Abs(float64(val - target)))
			candidates = append(candidates, candidate{id: id, dist: dist})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].dist == candidates[j].dist {
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].dist < candidates[j].dist
	})
	if k > len(candidates) {
		k = len(candidates)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = candidates[i].id
	}
	return out
}
