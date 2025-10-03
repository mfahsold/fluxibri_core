// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore - IVF parameter computation
// Phase 1.4: Centralize nList/nProbe calculation logic

package warpstore

import (
	"math"
)

// IVFParams holds IVF clustering parameters.
type IVFParams struct {
	NList  int // Number of clusters (Voronoi cells)
	NProbe int // Number of clusters to search during query
}

// ComputeIVFParams calculates optimal IVF parameters for a given corpus size.
//
// Default formulas (if no env overrides):
//   - nList ≈ 4×√N (bounded [100, 8000])
//   - nProbe ≈ max(32, nList/8)
//
// Environment variable overrides (from LoadConfig):
//   - WARP_Y_INDEX_NLIST: Force specific nList
//   - WARP_Y_INDEX_NPROBE: Force specific nProbe
//
// The 4× multiplier on √N comes from empirical tuning:
//   - Original: nList = √N (FAISS default)
//   - Optimized: nList = 4×√N for better Recall@100 (0.27 → 0.99)
//   - See: docs/technical/performance/Warp_Recall_Optimization_Results.md
//
// Bounds rationale:
//   - Min 100: Below this, IVF overhead exceeds linear scan benefits
//   - Max 8000: Above this, diminishing returns + memory overhead
//   - For N < 10k: Linear scan is faster (IVF disabled in caller)
//
// Examples:
//   - N =     10k → nList =  400, nProbe =  50
//   - N =    100k → nList = 1265, nProbe = 158
//   - N =      1M → nList = 4000, nProbe = 500
//   - N =     10M → nList = 8000 (capped), nProbe = 1000
func ComputeIVFParams(n int, cfg *Config) IVFParams {
	// Check for explicit overrides first
	if cfg.YIndexNList > 0 {
		nlist := cfg.YIndexNList
		nprobe := cfg.YIndexNProbe
		if nprobe <= 0 {
			// User specified nList but not nProbe, compute default
			nprobe = computeNProbe(nlist)
		}
		return IVFParams{NList: nlist, NProbe: nprobe}
	}

	// Auto-compute using default formula
	nlist := int(4 * math.Sqrt(float64(n)))

	// Apply bounds
	if nlist < 100 {
		nlist = 100
	}
	if nlist > 8000 {
		nlist = 8000
	}

	// Compute nProbe
	nprobe := cfg.YIndexNProbe
	if nprobe <= 0 {
		nprobe = computeNProbe(nlist)
	}

	return IVFParams{NList: nlist, NProbe: nprobe}
}

// computeNProbe calculates default nProbe for a given nList.
// Formula: nProbe = max(32, nList/8)
// Rationale:
//   - Minimum 32: Ensures reasonable recall even for small nList
//   - nList/8: Search 12.5% of clusters (balance Recall vs Speed)
//   - Capped at nList: Can't search more clusters than exist
func computeNProbe(nlist int) int {
	nprobe := nlist / 8
	if nprobe < 32 {
		nprobe = 32
	}
	if nprobe > nlist {
		nprobe = nlist
	}
	return nprobe
}

// ShouldUseIVF returns whether IVF indexing should be enabled.
// IVF overhead only pays off for N >= 10,000 vectors.
// Below that threshold, linear scan is faster.
func ShouldUseIVF(n int) bool {
	return n >= 10000
}

// IVFStats provides diagnostic information about IVF configuration.
type IVFStats struct {
	CorpusSize      int     // Number of vectors
	NList           int     // Number of clusters
	NProbe          int     // Clusters searched per query
	SearchRatio     float64 // nProbe/nList (% of clusters searched)
	AvgClusterSize  float64 // N/nList (expected vectors per cluster)
	SearchSetSize   float64 // nProbe × AvgClusterSize (expected candidates)
	ConfigSource    string  // "auto" or "env override"
	IVFEnabled      bool    // Whether IVF is active
	OptimizationTip string  // Suggestion for further tuning
}

// ComputeIVFStats generates diagnostic statistics for IVF configuration.
func ComputeIVFStats(n int, params IVFParams, cfg *Config) IVFStats {
	stats := IVFStats{
		CorpusSize:     n,
		NList:          params.NList,
		NProbe:         params.NProbe,
		SearchRatio:    float64(params.NProbe) / float64(params.NList),
		AvgClusterSize: float64(n) / float64(params.NList),
		IVFEnabled:     ShouldUseIVF(n),
	}

	stats.SearchSetSize = float64(params.NProbe) * stats.AvgClusterSize

	// Determine config source
	if cfg.YIndexNList > 0 {
		stats.ConfigSource = "env override (WARP_Y_INDEX_NLIST)"
	} else {
		stats.ConfigSource = "auto (4×√N)"
	}

	// Optimization tip
	if stats.SearchRatio < 0.05 {
		stats.OptimizationTip = "Very low search ratio (<5%). Consider increasing WARP_Y_INDEX_NPROBE for better recall."
	} else if stats.SearchRatio > 0.3 {
		stats.OptimizationTip = "High search ratio (>30%). Consider decreasing WARP_Y_INDEX_NPROBE for faster queries."
	} else if stats.AvgClusterSize < 10 {
		stats.OptimizationTip = "Very small clusters (<10 vectors). Consider decreasing WARP_Y_INDEX_NLIST."
	} else if stats.AvgClusterSize > 5000 {
		stats.OptimizationTip = "Very large clusters (>5000 vectors). Consider increasing WARP_Y_INDEX_NLIST."
	} else {
		stats.OptimizationTip = "Configuration looks reasonable."
	}

	return stats
}
