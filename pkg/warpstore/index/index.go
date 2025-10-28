// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package index provides Y-index management for Warp-Core vector retrieval.
// This package encapsulates learned, IVF-based, and linear index strategies
// for efficient 1D Y-component search, serving as the first stage of the
// two-stage retrieval pipeline.
package index

import (
	"math"
	"sort"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

const (
	defaultLearnedMaxError     = 1024
	defaultLearnedSearchWindow = 2048
)

// YIndex is the interface for 1D Y-component indexing strategies.
// The Y-index enables fast candidate selection based on the dominant
// principal component, reducing search space before Cb/Cr refinement.
type YIndex interface {
	// Search returns the k nearest neighbor IDs based on Y-component distance.
	Search(target float32, k int) []int

	// Stats returns statistics about the index structure.
	Stats() IndexStats
}

// SearchOptions allows callers to hint per-query adjustments such as dynamic
// window sizes or probe counts. Implementations can ignore fields they do not
// understand while maintaining backwards-compatible behaviour.
type SearchOptions struct {
	Window int // Soft cap for learned index search window (<=0 retains default)
	NProbe int // Override nProbe for quantised indexes (<=0 retains default)
}

// AdaptiveSearcher is implemented by indexes that honour per-query search
// hints provided via SearchOptions.
type AdaptiveSearcher interface {
	SearchWithOptions(target float32, k int, opts SearchOptions) []int
}

// IndexStats captures metrics about index structure and performance.
type IndexStats struct {
	Mode          string        // "linear", "learned", or "quantised"
	NumVectors    int           // Total vectors indexed
	NumClusters   int           // Number of IVF clusters (0 for linear/learned)
	NProbe        int           // Number of clusters probed per query (0 for linear/learned)
	AvgCluster    float64       // Average cluster size (IVF only)
	MinCluster    int           // Smallest cluster size (IVF only)
	MaxCluster    int           // Largest cluster size (IVF only)
	MaxClusterPct float64       // Largest cluster size as fraction of corpus (IVF only)
	HeavyClusters []ClusterSkew // Clusters exceeding alert threshold (sorted desc)
	NumAnchors    int           // Learned index anchor count (0 otherwise)
	MaxError      int           // Learned index positional error bound (0 otherwise)
	SearchWindow  int           // Learned index base window size (0 otherwise)
	AdaptiveStats *AdaptiveEpsilonStats
}

// linearYIndex implements simple sorted-array search for small datasets.
// Efficient for N < 10,000 where binary search + linear scan is faster
// than IVF overhead.
type linearYIndex struct {
	sortedY   []float32 // Y-values in ascending order
	sortedIDs []int     // Corresponding vector IDs
}

// quantisedYIndex implements IVF-based search for large datasets.
// Uses k-means clustering (8 iterations) to partition Y-space into
// NList clusters, then probes NProbe nearest clusters per query.
type quantisedYIndex struct {
	centroids []float32       // IVF cluster centroids
	members   [][]int         // Vector IDs per cluster
	idToValue map[int]float32 // Reverse lookup: ID → Y-value
	nprobe    int             // Number of clusters to probe
	maxPct    float64
	heavy     []ClusterSkew
}

// Config encapsulates Y-index construction parameters.
// Use NewConfig() for safe defaults, then override as needed.
type ClusterSkew struct {
	Cluster  int     // Index of the cluster (0-based)
	Size     int     // Absolute number of vectors in the cluster
	Fraction float64 // Fraction of total vectors contained in the cluster
}

type Config struct {
	Mode                  string  // "linear", "learned", or "quantised" (auto-select if empty)
	NList                 int     // IVF clusters (default: sqrt(N))
	NProbe                int     // Clusters to probe (default: sqrt(NList))
	MaxError              int     // Learned index positional error bound (default: 1024)
	SearchWindow          int     // Learned index base window span (default: 2048)
	SnapshotPath          string  // Path to persisted Y-index snapshot (optional)
	HeavyClusterThreshold float64 // Fractional threshold (0..1) for skew warnings (default: 0.05)
	HeavyClusterTop       int     // Number of heavy clusters to surface (default: 3)
	AdaptiveEpsilon       bool    // Enable adaptive epsilon tuning for learned indexes
}

// NewConfig returns a Config with safe defaults for the given dataset size.
// Uses centralized IVF parameter computation logic (OPT-07 from Phase 1.4).
func NewConfig(size int) *Config {
	if size < 10000 {
		return &Config{
			Mode:                  "linear",
			MaxError:              defaultLearnedMaxError,
			SearchWindow:          defaultLearnedSearchWindow,
			HeavyClusterThreshold: 0.05,
			HeavyClusterTop:       3,
			AdaptiveEpsilon:       true,
		}
	}
	// Use heuristic from OPT-07: NList ≈ sqrt(N)
	nlist := int(math.Sqrt(float64(size)))
	if nlist < 8 {
		nlist = 8
	}
	if nlist > 4096 {
		nlist = 4096
	}
	nprobe := int(math.Ceil(math.Sqrt(float64(nlist))))
	if nprobe < 1 {
		nprobe = 1
	}
	if nprobe > nlist {
		nprobe = nlist
	}
	return &Config{
		Mode:                  "quantised",
		NList:                 nlist,
		NProbe:                nprobe,
		MaxError:              defaultLearnedMaxError,
		SearchWindow:          defaultLearnedSearchWindow,
		HeavyClusterThreshold: 0.05,
		HeavyClusterTop:       3,
		AdaptiveEpsilon:       true,
	}
}

// Build constructs a Y-index from the given Y-values and vector IDs.
// Returns an error if inputs are invalid or mismatched.
func Build(yValues []float32, ids []int, cfg *Config) (YIndex, error) {
	if len(yValues) == 0 {
		return nil, core.WrapError(core.ErrNoVectors, "no Y-values provided")
	}
	if len(yValues) != len(ids) {
		return nil, core.WrapError(core.ErrDimensionMismatch,
			"Y-values and IDs length mismatch")
	}

	if cfg == nil {
		cfg = NewConfig(len(yValues))
	}

	if cfg.MaxError <= 0 {
		cfg.MaxError = defaultLearnedMaxError
	}
	if cfg.SearchWindow <= 0 {
		cfg.SearchWindow = defaultLearnedSearchWindow
	}

	mode := strings.ToLower(cfg.Mode)
	if mode == "" || mode == "auto" {
		if len(yValues) < 10000 {
			mode = "linear"
		} else {
			mode = "quantised"
		}
	}

	switch mode {
	case "linear":
		return buildLinearYIndex(yValues, ids), nil
	case "learned", "radix", "radixspline", "pgm":
		return buildLearnedYIndex(yValues, ids, cfg.MaxError, cfg.SearchWindow, cfg.SnapshotPath, cfg.AdaptiveEpsilon), nil
	case "quantised", "ivf", "pq", "ivfpq":
		if cfg.NList <= 1 || len(yValues) < cfg.NList {
			// Fall back to linear for degenerate cases
			return buildLinearYIndex(yValues, ids), nil
		}
		return buildQuantisedYIndex(yValues, ids, cfg), nil
	default:
		return nil, core.WrapError(core.ErrIndexBuild,
			"unknown index mode: "+cfg.Mode)
	}
}

func sortYValues(yValues []float32, ids []int) ([]float32, []int) {
	type pair struct {
		y  float32
		id int
	}
	pairs := make([]pair, len(yValues))
	for i := range yValues {
		pairs[i] = pair{y: yValues[i], id: ids[i]}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].y == pairs[j].y {
			return pairs[i].id < pairs[j].id
		}
		return pairs[i].y < pairs[j].y
	})

	sortedY := make([]float32, len(pairs))
	sortedIDs := make([]int, len(pairs))
	for i, p := range pairs {
		sortedY[i] = p.y
		sortedIDs[i] = p.id
	}
	return sortedY, sortedIDs
}

// buildLinearYIndex constructs a sorted-array index for small datasets.
func buildLinearYIndex(yValues []float32, ids []int) *linearYIndex {
	sortedY, sortedIDs := sortYValues(yValues, ids)
	return &linearYIndex{
		sortedY:   sortedY,
		sortedIDs: sortedIDs,
	}
}

// buildQuantisedYIndex constructs an IVF index using k-means clustering.
func buildQuantisedYIndex(yValues []float32, ids []int, cfg *Config) *quantisedYIndex {
	nlist := cfg.NList
	nprobe := cfg.NProbe
	if len(yValues) == 0 || nlist <= 1 {
		return nil
	}
	if nlist > len(yValues) {
		nlist = len(yValues)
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

	// Initialize centroids using uniform spacing
	minVal, maxVal := yValues[0], yValues[0]
	for _, v := range yValues {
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

	// k-means: 8 iterations (empirically sufficient for 1D)
	assignments := make([]int, len(yValues))
	for iter := 0; iter < 8; iter++ {
		moved := false
		// Assignment step
		for i, v := range yValues {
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

		// Update step
		sums := make([]float64, len(centroids))
		counts := make([]int, len(centroids))
		for i, cluster := range assignments {
			sums[cluster] += float64(yValues[i])
			counts[cluster]++
		}
		for c := range centroids {
			if counts[c] == 0 {
				// Empty cluster: reinitialize with a data point
				centroids[c] = float64(yValues[c%len(yValues)])
				continue
			}
			centroids[c] = sums[c] / float64(counts[c])
		}

		if !moved {
			break // Converged
		}
	}

	// Build inverted index: cluster → [vector IDs]
	memberLists := make([][]int, len(centroids))
	idToValue := make(map[int]float32, len(ids))
	for i, cluster := range assignments {
		memberLists[cluster] = append(memberLists[cluster], ids[i])
		idToValue[ids[i]] = yValues[i]
	}

	total := len(ids)
	threshold := cfg.HeavyClusterThreshold
	if threshold <= 0 {
		threshold = 0.05
	}
	top := cfg.HeavyClusterTop
	if top <= 0 {
		top = 3
	}
	heavy := make([]ClusterSkew, 0)
	maxPct := 0.0
	for clusterIdx, members := range memberLists {
		sz := len(members)
		if total == 0 {
			continue
		}
		pct := float64(sz) / float64(total)
		if pct > maxPct {
			maxPct = pct
		}
		if pct >= threshold {
			heavy = append(heavy, ClusterSkew{Cluster: clusterIdx, Size: sz, Fraction: pct})
		}
	}
	if len(heavy) > 1 {
		sort.Slice(heavy, func(i, j int) bool {
			return heavy[i].Fraction > heavy[j].Fraction
		})
	}
	if len(heavy) > top {
		heavy = heavy[:top]
	}

	// Convert centroids to float32
	floatCentroids := make([]float32, len(centroids))
	for i, c := range centroids {
		floatCentroids[i] = float32(c)
	}

	return &quantisedYIndex{
		centroids: floatCentroids,
		members:   memberLists,
		idToValue: idToValue,
		nprobe:    nprobe,
		maxPct:    maxPct,
		heavy:     heavy,
	}
}

// ========================================
// linearYIndex implementation
// ========================================

func (l *linearYIndex) Search(target float32, k int) []int {
	if l == nil || len(l.sortedY) == 0 || k <= 0 {
		return nil
	}

	n := len(l.sortedY)
	if k > n {
		k = n
	}

	// Binary search to find insertion point
	pos := sort.Search(n, func(i int) bool {
		return l.sortedY[i] >= target
	})

	// Expand bidirectionally from pos
	res := make([]int, 0, k)
	left := pos - 1
	right := pos

	for len(res) < k {
		if left < 0 && right >= n {
			break
		}

		diffLeft := float32(math.MaxFloat32)
		if left >= 0 {
			diffLeft = target - l.sortedY[left]
			if diffLeft < 0 {
				diffLeft = -diffLeft
			}
		}

		diffRight := float32(math.MaxFloat32)
		if right < n {
			diffRight = l.sortedY[right] - target
			if diffRight < 0 {
				diffRight = -diffRight
			}
		}

		// Pick closer side
		if diffLeft <= diffRight {
			if left >= 0 {
				res = append(res, l.sortedIDs[left])
				left--
			} else if right < n {
				res = append(res, l.sortedIDs[right])
				right++
			} else {
				break
			}
		} else {
			if right < n {
				res = append(res, l.sortedIDs[right])
				right++
			} else if left >= 0 {
				res = append(res, l.sortedIDs[left])
				left--
			} else {
				break
			}
		}
	}

	return res
}

func (l *linearYIndex) Stats() IndexStats {
	if l == nil {
		return IndexStats{Mode: "linear"}
	}
	return IndexStats{
		Mode:       "linear",
		NumVectors: len(l.sortedY),
	}
}

func (l *linearYIndex) SearchWithOptions(target float32, k int, _ SearchOptions) []int {
	return l.Search(target, k)
}

// ========================================
// quantisedYIndex implementation
// ========================================

func (q *quantisedYIndex) Search(target float32, k int) []int {
	return q.searchWithOptions(target, k, SearchOptions{})
}

func (q *quantisedYIndex) SearchWithOptions(target float32, k int, opts SearchOptions) []int {
	return q.searchWithOptions(target, k, opts)
}

func (q *quantisedYIndex) searchWithOptions(target float32, k int, opts SearchOptions) []int {
	if q == nil {
		return nil
	}

	// Find NProbe nearest centroids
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
	if opts.NProbe > 0 && opts.NProbe <= len(cds) {
		nprobe = opts.NProbe
	}

	// Gather candidates from probed clusters
	type candidate struct {
		id   int
		dist float32
	}
	candidates := make([]candidate, 0, k*nprobe)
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

	// Sort by distance, then by ID for stability
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].dist == candidates[j].dist {
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].dist < candidates[j].dist
	})

	// Return top-k IDs
	if k > len(candidates) {
		k = len(candidates)
	}
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = candidates[i].id
	}
	return out
}

func (q *quantisedYIndex) Stats() IndexStats {
	if q == nil {
		return IndexStats{Mode: "quantised"}
	}

	total := 0
	minCluster := math.MaxInt32
	maxCluster := 0
	for _, members := range q.members {
		sz := len(members)
		total += sz
		if sz < minCluster {
			minCluster = sz
		}
		if sz > maxCluster {
			maxCluster = sz
		}
	}

	avgCluster := 0.0
	if len(q.members) > 0 {
		avgCluster = float64(total) / float64(len(q.members))
	}
	if minCluster == math.MaxInt32 {
		minCluster = 0
	}
	heavy := make([]ClusterSkew, len(q.heavy))
	copy(heavy, q.heavy)

	return IndexStats{
		Mode:          "quantised",
		NumVectors:    total,
		NumClusters:   len(q.centroids),
		NProbe:        q.nprobe,
		AvgCluster:    avgCluster,
		MinCluster:    minCluster,
		MaxCluster:    maxCluster,
		MaxClusterPct: q.maxPct,
		HeavyClusters: heavy,
	}
}
