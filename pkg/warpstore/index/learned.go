// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"math"
	"sort"
)

type learnedAnchor struct {
	key float32
	pos int
}

type learnedYIndex struct {
	sortedY      []float32
	sortedIDs    []int
	anchors      []learnedAnchor
	maxError     int
	searchWindow int
}

func buildLearnedYIndex(yValues []float32, ids []int, maxError, searchWindow int) *learnedYIndex {
	n := len(yValues)
	if n == 0 {
		return nil
	}

	if maxError <= 0 {
		maxError = defaultLearnedMaxError
	}
	if searchWindow <= 0 {
		searchWindow = defaultLearnedSearchWindow
	}

	// Single element (or degenerate) falls back to simple linear behaviour.
	if n == 1 {
		sortedY, sortedIDs := sortYValues(yValues, ids)
		anchors := []learnedAnchor{{key: sortedY[0], pos: 0}}
		return &learnedYIndex{
			sortedY:      sortedY,
			sortedIDs:    sortedIDs,
			anchors:      anchors,
			maxError:     maxError,
			searchWindow: searchWindow,
		}
	}

	sortedY, sortedIDs := sortYValues(yValues, ids)
	anchors := buildLearnedAnchors(sortedY, maxError)
	if len(anchors) == 0 {
		anchors = []learnedAnchor{{key: sortedY[0], pos: 0}, {key: sortedY[len(sortedY)-1], pos: len(sortedY) - 1}}
	}

	return &learnedYIndex{
		sortedY:      sortedY,
		sortedIDs:    sortedIDs,
		anchors:      anchors,
		maxError:     maxError,
		searchWindow: searchWindow,
	}
}

func buildLearnedAnchors(sortedY []float32, maxError int) []learnedAnchor {
	n := len(sortedY)
	if n == 0 {
		return nil
	}
	anchors := make([]learnedAnchor, 0, max(2, n/(maxError+1)+2))
	anchors = append(anchors, learnedAnchor{key: sortedY[0], pos: 0})

	startIdx := 0
	startKey := float64(sortedY[0])
	minSlope := math.Inf(-1)
	maxSlope := math.Inf(1)

	for i := 1; i < n; i++ {
		key := float64(sortedY[i])
		pos := float64(i)
		deltaKey := key - startKey
		if deltaKey == 0 {
			continue
		}

		low := (pos - float64(startIdx) - float64(maxError)) / deltaKey
		high := (pos - float64(startIdx) + float64(maxError)) / deltaKey
		if low > minSlope {
			minSlope = low
		}
		if high < maxSlope {
			maxSlope = high
		}

		if minSlope > maxSlope {
			prev := i - 1
			anchors = append(anchors, learnedAnchor{key: sortedY[prev], pos: prev})
			startIdx = prev
			startKey = float64(sortedY[prev])
			minSlope = math.Inf(-1)
			maxSlope = math.Inf(1)
			i = prev
			continue
		}
	}

	last := n - 1
	if anchors[len(anchors)-1].pos != last {
		anchors = append(anchors, learnedAnchor{key: sortedY[last], pos: last})
	}
	return anchors
}

func (l *learnedYIndex) Search(target float32, k int) []int {
	if l == nil || k <= 0 {
		return nil
	}
	n := len(l.sortedY)
	if n == 0 {
		return nil
	}
	if k > n {
		k = n
	}

	pos := l.predictPosition(target)
	window := l.searchWindow
	if window <= 0 {
		window = defaultLearnedSearchWindow
	}
	if window < l.maxError*2 {
		window = l.maxError * 2
	}
	if window < k {
		window = k
	}

	lo := pos - window
	hi := pos + window
	if lo < 0 {
		lo = 0
	}
	if hi > n {
		hi = n
	}

	for hi-lo < k && (lo > 0 || hi < n) {
		if lo > 0 {
			lo--
		}
		if hi < n {
			hi++
		}
		if lo == 0 && hi == n {
			break
		}
	}

	type candidate struct {
		id   int
		dist float32
	}
	candidates := make([]candidate, hi-lo)
	for i := lo; i < hi; i++ {
		diff := target - l.sortedY[i]
		if diff < 0 {
			diff = -diff
		}
		candidates[i-lo] = candidate{id: l.sortedIDs[i], dist: diff}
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

func (l *learnedYIndex) predictPosition(target float32) int {
	if l == nil || len(l.sortedY) == 0 {
		return 0
	}
	anchors := l.anchors
	if len(anchors) == 0 {
		return 0
	}
	if len(anchors) == 1 {
		return anchors[0].pos
	}

	if target <= anchors[0].key {
		return anchors[0].pos
	}
	last := anchors[len(anchors)-1]
	if target >= last.key {
		return last.pos
	}

	idx := sort.Search(len(anchors), func(i int) bool {
		return anchors[i].key >= target
	})
	if idx == 0 {
		return anchors[0].pos
	}
	if idx >= len(anchors) {
		return last.pos
	}

	left := anchors[idx-1]
	right := anchors[idx]
	if right.key == left.key {
		return left.pos
	}

	slope := float64(right.pos-left.pos) / float64(right.key-left.key)
	predicted := float64(left.pos) + slope*float64(target-left.key)
	pos := int(math.Round(predicted))
	if pos < 0 {
		pos = 0
	}
	n := len(l.sortedY)
	if pos >= n {
		pos = n - 1
	}
	return pos
}

func (l *learnedYIndex) Stats() IndexStats {
	if l == nil {
		return IndexStats{Mode: "learned"}
	}
	return IndexStats{
		Mode:         "learned",
		NumVectors:   len(l.sortedY),
		NumAnchors:   len(l.anchors),
		MaxError:     l.maxError,
		SearchWindow: l.searchWindow,
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
