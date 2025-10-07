// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package core

// BuildOptions configures Warp-Core index construction.
// This will eventually replace BuildOptions in store.go as part of Phase 3.2+.
type BuildOptions struct {
	// Paths
	MetaPath   string // GOB metadata file path
	VideoPath  string // Memvid video artifact path
	SegmentDir string // Segment storage directory
	IndexPath  string // Y-index file path

	// Compression
	EnableMemvid bool     // Enable video-based residual encoding
	EnablePQ     bool     // Enable Product Quantization
	PQSub        int      // Number of PQ subvectors (default: 16)
	PQCentroids  int      // Centroids per subvector (default: 256)
	PQUseRotate  bool     // Enable OPQ (Optimized PQ)
	DocMetadata  []string // Human-readable document names

	// Indexing
	EnableIVF bool // Enable IVF index (recommended for >10k vectors)

	// Parallelization
	NumWorkers int  // Parallel workers (0 = auto-detect 75% cores)
	WarmCache  bool // Pre-warm cache after build
}

// QueryOptions configures k-NN search behavior.
type QueryOptions struct {
	// Candidate selection
	CandidateInflate int     // Fetch N× candidates before refinement (default: 3)
	Tau              float32 // Y-distance threshold (0 = adaptive)

	// Adaptive tau
	EnableAdaptiveTau bool    // Enable dynamic tau adjustment
	TauFloor          float32 // Minimum tau (prevents over-pruning)
	TauScale          float32 // Multiplier for adaptive tau (default: 1.0)
	TauAlpha          float32 // Exponential smoothing factor (default: 0.1)

	// Refinement
	RefineStrategy string // "ycbcr", "pq", "avq", "hybrid"
	EnableGPU      bool   // Enable GPU refinement (if available)
	EnergyMode     string // "performance", "balanced", "eco"
}

// CompressionOptions configures the compression pipeline (Phase 3.2).
type CompressionOptions struct {
	EnableMemvid  bool
	EnablePQ      bool
	PQSubvectors  int
	PQCentroids   int
	PQUseRotation bool
	NumWorkers    int
}

// IndexOptions configures index construction (Phase 3.3).
type IndexOptions struct {
	Type        string // "ivf", "linear", "hnsw" (future)
	IVFClusters int    // nList (4×√N recommended)
	IVFProbe    int    // nProbe (higher = better recall)
	NumWorkers  int    // Parallel workers
}

// SearchOptions configures k-NN search (Phase 3.4).
type SearchOptions struct {
	CandidateInflate  int
	Tau               float32
	EnableAdaptiveTau bool
	TauFloor          float32
	TauScale          float32
}

// RefineOptions configures refinement (Phase 3.4).
type RefineOptions struct {
	Strategy   string // "ycbcr", "pq", "avq", "hybrid"
	EnableGPU  bool
	EnergyMode string
}

// DefaultBuildOptions returns sensible defaults for index construction.
func DefaultBuildOptions(metaPath string) BuildOptions {
	return BuildOptions{
		MetaPath:     metaPath,
		EnableMemvid: true,
		EnableIVF:    true,
		EnablePQ:     false,
		PQSub:        16,
		PQCentroids:  256,
		PQUseRotate:  false,
		NumWorkers:   0, // Auto-detect
		WarmCache:    false,
	}
}

// DefaultQueryOptions returns sensible defaults for k-NN search.
func DefaultQueryOptions() QueryOptions {
	return QueryOptions{
		CandidateInflate:  3,
		Tau:               0, // Adaptive
		EnableAdaptiveTau: true,
		TauFloor:          0.01,
		TauScale:          1.0,
		TauAlpha:          0.1,
		RefineStrategy:    "ycbcr",
		EnableGPU:         false,
		EnergyMode:        "balanced",
	}
}
