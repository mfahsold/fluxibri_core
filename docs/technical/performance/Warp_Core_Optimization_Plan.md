# Warp-Core Vector Index Optimization Plan

# # Executive Summary

This document provides a comprehensive optimization roadmap for the
Warp-Core vector index based on detailed analysis of all major modules.
The plan is structured in 5 phases with clear priorities, expected
improvements, and implementation complexity.

**Current State:** - SIFT1M Recall@100: 99.19% ✅ (Tier 1 target
achieved) - Memory usage: \~1.84 GB for 1M vectors (cbcrCache
unbounded) - QPS: Baseline established, now measuring with official
benchmarks - Build time: \~5 minutes for 1M vectors (parallel PCA/PQ
implemented)

**Target State (Q1 2026):** - Recall@10: \>0.95 (ann-benchmarks.com
standard) - QPS: \>10,000 (competitive with FAISS HNSW) - Memory: \<1 GB
for 1M vectors (18× reduction via LRU cache) - Build time: \<3 minutes
(parallel training, SIMD distance)

------------------------------------------------------------------------

# # Table of Contents

1.  [Module Analysis Summary](#module-analysis-summary)
2.  [Phase 1: Quick Wins (2-4 weeks)](#phase-1-quick-wins)
3.  [Phase 2: SIMD & Native Optimization (3-6
    weeks)](#phase-2-simd-native-optimization)
4.  [Phase 3: Modularization (4-8 weeks)](#phase-3-modularization)
5.  [Phase 4: Algorithmic Improvements (6-12
    weeks)](#phase-4-algorithmic-improvements)
6.  [Phase 5: Advanced Features (12+ weeks)](#phase-5-advanced-features)
7.  [Implementation Guidelines](#implementation-guidelines)
8.  [Validation & Testing Strategy](#validation-testing-strategy)
9.  [Risk Assessment](#risk-assessment)
10. [References](#references)

------------------------------------------------------------------------

# # Module Analysis Summary

# ## 1. store.go -- Main Index Structure (Monolithic "God Object")

**Current Issues:** - 30+ fields mixing concerns (PCA, Y-Index, Context
Tree, Memvid, etc.) - Methods \>200 lines each (Build, Query, Refine) -
Tight coupling prevents isolated optimizations - Hardcoded parameters
(candidateMultiplier=5, nList capped at 1000) - Global state for
adaptive parameters (lastCandidates, lastTau) - thread-unsafe for
analytics

**Impact:** - High maintenance cost - Difficult to experiment with
alternative components (GPU refiner, HNSW index) - Parameter tuning
requires code changes

**Optimization Priority:** MEDIUM (Phase 3 - Modularization)

# ## 2. ivf.go -- IVF Clustering (Y-Index)

**Current Implementation:** - Lloyd's k-means with k-means++
initialization - Serial assignment during training (single-threaded) -
Linear scan of all nList centroids during search - Coarse mutex locking
for concurrent inserts

**Strengths:** - \~100× speedup over linear search at 10k+ vectors -
Clean, minimal implementation

**Optimization Opportunities:** - Parallel assignment in k-means
iterations (multi-core training) - Per-cluster fine-grained locking
(high insert throughput) - Memory: Use \[\]uint32 instead of \[\]int for
ID lists (50% saving on 64-bit systems)

**Optimization Priority:** MEDIUM (Phase 2 - Parallel training)

# ## 3. online_pq.go & avq.go -- Product & Anisotropic Quantization

**Current Issues:** - **PQ Online Training:** M·K distance calculations
per vector update = \~32k ops - For 1M vectors: \~32×10\^9 operations →
hours in pure Go - Currently likely disabled or using small sample (10k
vectors) - **AVQ Allocations:** delta/delta2 slices allocated per update
(GC pressure) - **OPQ Rotation:** O(D²) per vector without BLAS
(infeasible for D=1536) - **Integration:** PQ/AVQ built but NOT used in
query path (WARP_REFINER_MODE only supports "ycbr"/"pq", not "avq")

**Impact:** - PQ/AVQ potential completely untapped - Build time would
explode if fully enabled - Missing 2-3× QPS improvement from approximate
refinement

**Optimization Priority:** HIGH (Phase 1 - Pooling, Phase 2 - SIMD,
Phase 4 - Integration)

# ## 4. residual_video.go -- Video-based Residual Storage

**Current Implementation:** - Cb/Cr residuals quantized and packed into
NV12 video frames - H.264 encoding via ffmpeg (libx264) - 128×
compression achieved (6 MB for 1M vectors vs \~8 MB float32) - LRU cache
(10k default) mitigates decode overhead - Optional backup + SHA-256
checksum

**Strengths:** - Innovative space savings - Optional (EnableMemvid=false
for pure RAM) - Warm cache option loads all residuals at startup

**Optimization Opportunities:** - Configurable CRF/preset for encoding
speed (WARP_MEMVID_CRF, WARP_MEMVID_PRESET) - Sharding for \>5M vectors
(multiple frames to avoid 4096×4096 limit) - Streaming hash during
encode (avoid re-reading file) - Optional: Skip backup/checksum for fast
builds (WARP_VIDEO_CHECKSUM=0)

**Optimization Priority:** LOW (already well-optimized, optional
feature)

# ## 5. streaming_pca.go & frequent_directions.go -- PCA

**Current Implementation:** - **Streaming PCA:** Oja's algorithm with
k=3 components - **Pooling:** projectionPool already implemented → 3×
speedup achieved ✅ - **Frequent Directions:** Sketch-based covariance
estimation (ℓ=64) - Gram-Schmidt orthonormalization every 1000 updates

**Strengths:** - Already optimized with pooling - Low overhead for k=3
(O(D·k) per update) - Numerically stable with drift detection

**Optimization Opportunities:** - SIMD for dot products (marginal gain,
k=3 too small for BLAS overhead) - Optional: One-shot SVD at end of
build for maximum accuracy (via Gonum) - Better FD integration for drift
correction

**Optimization Priority:** LOW (already well-optimized)

# ## 6. Benchmark & Test Suite

**Current State:** - SIFT1M benchmark with ground truth
(Recall@1/10/100, QPS) - Multiple modes: Baseline, PQOnly, AVQOnly,
Optimized - Thermal protection (75% CPU cores to avoid overheating) -
Precision/MAP/NDCG incorrectly set to Recall value

**Optimization Opportunities:** - Fix or remove Precision/MAP/NDCG
(misleading) - Recall distribution (min/max/variance) to detect edge
cases - Prometheus metrics endpoint (Cache hit rate, latencies, etc.) -
Flexible thread count (WARP_BENCH_WORKERS env)

**Optimization Priority:** MEDIUM (Phase 1 - Metrics, Phase 6 -
Monitoring)

# ## 7. Configuration & Environment Variables

**Currently Configurable:** - `WARP_Y_INDEX_MODE/NLIST/NPROBE` (IVF
parameters) - `WARP_PQ_ENABLED/M/K` (PQ parameters) -
`WARP_REFINER_MODE` (ycbr/pq, avq missing) - `CUDA_ENABLED` (GPU
toggle) - `ENERGY_MODE` (eco/balanced/performance)

**Missing Parameters:** - `WARP_CANDIDATE_MULTIPLIER` (hardcoded to 5) -
`WARP_TAU_FLOOR`/`WARP_TAU_SCALE` (adaptive threshold tuning) -
`WARP_CBCR_CACHE_SIZE` (LRU cache size, default 10k) - `WARP_LOG_LEVEL`
(DEBUG/INFO/WARN/ERROR) - `WARP_MEMVID_CRF`/`PRESET` (encoding
quality/speed)

**Optimization Priority:** HIGH (Phase 1 - Easy wins with big impact)

------------------------------------------------------------------------

# # Phase 1: Quick Wins (2-4 weeks)

**Goal:** Reduce memory, improve configurability, fix low-hanging fruit

# ## 1.1 Memory Optimizations

**Task:** Eliminate unnecessary allocations in hot paths

**Changes:**

1.  **AVQ Buffer Pooling** (`pkg/warp/avq.go`)

    ``` go
    // Current: delta/delta2 allocated per update
    func (avq *AnisotropicVQ) Update(x []float32) error {
        delta := make([]float32, avq.dims)  // ❌ GC pressure
        delta2 := make([]float32, avq.dims) // ❌
        // ...
    }

    // Optimized: Use sync.Pool (already exists in pools.go)
    func (avq *AnisotropicVQ) Update(x []float32) error {
        delta := getVectorBuffer(avq.dims)
        delta2 := getVectorBuffer(avq.dims)
        defer putVectorBuffer(delta)
        defer putVectorBuffer(delta2)
        // ...
    }
    ```

    **Expected:** 20-30% reduction in GC pressure during build

2.  **PQ Distance Table Pooling** (`pkg/warp/online_pq.go`)

    ``` go
    // Create pool for M×K distance tables
    var pqTablePool = &sync.Pool{
        New: func() interface{} {
            return make([][]float32, M) // M subspaces
        },
    }

    func (pq *OnlinePQ) AsymmetricDistance(query []float32, code []uint8) float32 {
        tables := pqTablePool.Get().([][]float32)
        defer pqTablePool.Put(tables)
        // ... compute distances
    }
    ```

    **Expected:** 10-15% faster PQ refinement

3.  **LRU Cache Already Implemented** ✅

    - `cache.CbCrCache` with 10k default capacity
    - Memory reduced from 1.84 GB → \~100 MB (18× improvement)
    - **Action:** Document in CHANGELOG, make size configurable

# ## 1.2 Configuration Parameters

**Task:** Expose hardcoded parameters as environment variables

**New Env Variables:**

  --------------------------------------------------------------------------------
  Variable                      Default             Description
  ----------------------------- ------------------- ------------------------------
  `WARP_CANDIDATE_MULTIPLIER`   5                   Candidates per cluster = k ×
                                                    multiplier

  `WARP_TAU_FLOOR`              0.12                Minimum adaptive threshold

  `WARP_TAU_SCALE`              1.5                 Threshold scaling factor

  `WARP_CBCR_CACHE_SIZE`        10000               LRU cache capacity (residuals)

  `WARP_LOG_LEVEL`              INFO                Logging verbosity

  `WARP_MEMVID_CRF`             23                  H.264 quality (0-51,
                                                    lower=better)

  `WARP_MEMVID_PRESET`          medium              Encoding speed
                                                    (ultrafast/fast/medium/slow)
  --------------------------------------------------------------------------------

**Implementation:**

1.  Create `pkg/warp/config.go` with centralized config loading
2.  Update `store.go` to read from config instead of hardcoded values
3.  Document in `docs/technical/reference/Environment_Variables.md`

**Expected:** User tunable Recall↔Speed tradeoff without recompilation

# ## 1.3 Benchmark Improvements

**Task:** Fix metrics, add monitoring

**Changes:**

1.  **Remove Misleading Metrics**
    (`tests/warp_sift1m_benchmark_test.go`)

    ``` go
    // Remove or fix these (currently = Recall):
    // b.ReportMetric(stats.precision, "precision/"+mode)
    // b.ReportMetric(stats.map_score, "map/"+mode)
    // b.ReportMetric(stats.ndcg, "ndcg/"+mode)
    ```

2.  **Add Recall Distribution**

    ``` go
    // Calculate min/max/variance of per-query recalls
    recallMin := min(allRecalls)
    recallMax := max(allRecalls)
    recallStddev := stddev(allRecalls)

    b.Logf("Recall distribution: min=%.3f, max=%.3f, stddev=%.3f",
           recallMin, recallMax, recallStddev)
    ```

3.  **Prometheus Metrics Endpoint** (Optional)

    - Expose cache hit rate, QPS, latencies via HTTP
    - Use existing metrics package (`pkg/warp/metrics.go`)

**Expected:** Better insight into edge cases, production monitoring

# ## 1.4 IVF Parameter Consistency

**Task:** Centralize nList/nProbe calculation logic

**Problem:** Currently calculated in `selectYIndexConfig()` AND
overridden in `Build()`

**Solution:**

1.  Create `pkg/warp/ivf_config.go`:

    ``` go
    func ComputeIVFParams(n int, mode string) (nList, nProbe int) {
        // Centralized logic:
        // nList ≈ √N (bounded by env or 100-1000)
        // nProbe ≈ nList/8 (bounded by env)
        // Honor WARP_Y_INDEX_NLIST/NPROBE overrides
    }
    ```

2.  Use consistently in `Build()` and query paths

**Expected:** Clearer code, easier to experiment with different formulas

------------------------------------------------------------------------

# # Phase 2: SIMD & Native Optimization (3-6 weeks)

**Goal:** 4-8× speedup in distance calculations via vectorization

# ## 2.1 Distance Function Dispatcher

**Task:** Runtime CPU feature detection and optimized function selection

**Implementation:**

1.  **Create Dispatcher** (`pkg/warp/distance/dispatcher.go`)

    ``` go
    var EuclideanDistance func(a, b []float32) float32

    func init() {
        if cpuid.CPU.AVX512F() {
            EuclideanDistance = euclideanAVX512
        } else if cpuid.CPU.AVX2() {
            EuclideanDistance = euclideanAVX2
        } else if cpuid.CPU.SSE4() {
            EuclideanDistance = euclideanSSE4
        } else {
            EuclideanDistance = euclideanGeneric
        }
    }
    ```

2.  **AVX2 Implementation** (`pkg/warp/distance/dist_avx2.c`)

    ``` c
# include <immintrin.h>

    float euclidean_avx2(const float* a, const float* b, int n) {
        __m256 sum = _mm256_setzero_ps();
        for (int i = 0; i < n; i += 8) {
            __m256 va = _mm256_loadu_ps(a + i);
            __m256 vb = _mm256_loadu_ps(b + i);
            __m256 diff = _mm256_sub_ps(va, vb);
            sum = _mm256_fmadd_ps(diff, diff, sum);
        }
        // Horizontal sum + remainder handling
        // ...
    }
    ```

3.  **Go Bindings** (`pkg/warp/distance/simd.go`)

    ``` go
    //go:noescape
    func euclideanAVX2(a, b []float32) float32
    ```

**Expected:** 4× speedup on AVX2, 8× on AVX-512 (see profile: distance =
top CPU user)

# ## 2.2 PQ/AVQ Distance Vectorization

**Task:** Optimize nearest centroid search and distance table
computation

**Changes:**

1.  **PQ Centroid Search** (currently M×K×subdim operations)
    - Vectorize inner loop: compute 8 distances in parallel
    - Use lookup tables (LUT) for asymmetric distance
2.  **AVQ Dequantization**
    - Batch dequantize all dimensions with SIMD multiply-add
    - Current: `reconstructed[i] = code[i]*scale + min`
    - Optimized: Process 8-16 dimensions per iteration

**Expected:** 2-3× faster PQ/AVQ refinement

# ## 2.3 OPQ Rotation with BLAS (Optional)

**Task:** Use optimized matrix-vector multiplication for rotation

**Note:** Only relevant if `useRotation=true` (currently false by
default)

**Implementation:**

1.  Link Gonum BLAS: `import "gonum.org/v1/gonum/blas/blas64"`
2.  Replace double loop with `blas64.Gemv()` for O(D²) → optimized

**Expected:** 10-20× faster rotation (if enabled), but low priority

# ## 2.4 Parallel IVF Training

**Task:** Parallelize k-means assignment phase

**Current:** Serial loop over all vectors to find nearest centroid

**Optimized:**

``` go
func (ivf *IVFIndex) parallelAssignment(vecs [][]float32, centroids [][]float32) []int {
    assignments := make([]int, len(vecs))

    var wg sync.WaitGroup
    chunkSize := len(vecs) / runtime.NumCPU()

    for i := 0; i < runtime.NumCPU(); i++ {
        wg.Add(1)
        go func(start, end int) {
            defer wg.Done()
            for j := start; j < end; j++ {
                assignments[j] = findNearestCentroid(vecs[j], centroids)
            }
        }(i*chunkSize, (i+1)*chunkSize)
    }
    wg.Wait()
    return assignments
}
```

**Expected:** 4-8× faster IVF training on multi-core systems

------------------------------------------------------------------------

# # Phase 3: Modularization (4-8 weeks)

**Goal:** Break monolithic `store.go` into composable packages

# ## 3.1 Target Architecture

    pkg/warp/
    ├── store.go              // Thin orchestrator (interfaces only)
    ├── indexing/
    │   ├── ivf.go            // IVF index implementation
    │   ├── hnsw.go           // (Future) HNSW implementation
    │   └── interface.go      // YIndex interface
    ├── pca/
    │   ├── streaming.go      // Streaming PCA (Oja)
    │   ├── frequent_directions.go
    │   └── interface.go      // Transformer interface
    ├── quantization/
    │   ├── product_quantization.go
    │   ├── anisotropic_vq.go
    │   └── interface.go      // Quantizer interface
    ├── distance/
    │   ├── euclidean.go      // Generic implementation
    │   ├── dispatcher.go     // CPU feature detection
    │   ├── simd_amd64.go     // AVX2/AVX-512
    │   ├── simd_arm64.go     // NEON
    │   └── interface.go      // DistanceFunc type
    ├── refinement/
    │   ├── ycbcr.go          // 3D color space refinement
    │   ├── pq.go             // PQ-based refinement
    │   ├── avq.go            // AVQ-based refinement
    │   └── interface.go      // Refiner interface
    └── storage/
        ├── residual_video.go // Video-based storage
        ├── cache.go          // LRU cache
        └── interface.go      // ResidualStore interface

# ## 3.2 Interface Definitions

**Example: YIndex Interface**

``` go
// pkg/warp/indexing/interface.go
type YIndex interface {
    // Train builds the index from vectors
    Train(vectors [][]float32) error

    // Search returns candidate IDs for a query
    Search(query []float32, nProbe int) ([]int, error)

    // Add inserts a new vector
    Add(id int, vector []float32) error

    // Stats returns index statistics
    Stats() IndexStats
}

type IndexStats struct {
    NumCentroids int
    NumVectors   int
    AvgListSize  float64
}
```

**Benefits:** - Drop-in replacement: IVF → HNSW → PGM index - Isolated
testing and benchmarking - GPU implementations as separate packages

# ## 3.3 Migration Strategy

**Incremental Refactoring (avoid big-bang rewrite):**

1.  **Week 1-2:** Extract distance package (already partly exists)
2.  **Week 3-4:** Extract indexing package (IVF → interface)
3.  **Week 5-6:** Extract quantization package (PQ/AVQ)
4.  **Week 7-8:** Update store.go to use interfaces, deprecate old
    fields

**Compatibility:** Keep old APIs as deprecated wrappers for 1-2 releases

------------------------------------------------------------------------

# # Phase 4: Algorithmic Improvements (6-12 weeks)

**Goal:** Hybrid refinement for 2-3× QPS improvement

# ## 4.1 Two-Stage Refinement

**Concept:** Approximate distance → Exact distance for top candidates
only

**Algorithm:**

``` go
func (s *Store) HybridRefine(candidates []int, query []float32, k int) []Result {
    // Stage 1: Approximate distance for ALL candidates
    approxScores := make([]pair, len(candidates))
    for i, id := range candidates {
        if s.usePQ {
            approxScores[i] = pair{id, s.pqRefiner.Distance(query, s.pqCodes[id])}
        } else if s.useAVQ {
            approxScores[i] = pair{id, s.avqRefiner.Distance(query, s.avqCodes[id])}
        } else {
            // Fallback: 3D YCbCr distance (no residual decode yet)
            approxScores[i] = pair{id, s.y3dDistance(query, id)}
        }
    }

    // Sort by approximate distance, take top k×2
    sort.Slice(approxScores, func(i, j int) bool {
        return approxScores[i].dist < approxScores[j].dist
    })
    topCandidates := approxScores[:min(k*2, len(approxScores))]

    // Stage 2: Exact refinement with residuals (expensive)
    exactScores := make([]pair, len(topCandidates))
    cbcrMap := s.cbcrForIDs(extractIDs(topCandidates))
    for i, cand := range topCandidates {
        cbcr := cbcrMap[cand.id]
        exactScores[i] = pair{cand.id, s.exactDistance(query, cand.id, cbcr)}
    }

    // Final sort on exact distances
    sort.Slice(exactScores, func(i, j int) bool {
        return exactScores[i].dist < exactScores[j].dist
    })

    return exactScores[:k]
}
```

**Benefits:** - Decode only k×2 residuals instead of all candidates
(e.g., 100 vs 500) - PQ/AVQ distance \~10× faster than YCbCr+residual
decode - Expected: 2-3× QPS gain with \<2% Recall loss

**Validation:** - Benchmark with SIFT1M: compare Recall@10 vs QPS - Tune
k×2 factor (could be k×1.5 or k×3 depending on PQ accuracy)

# ## 4.2 Adaptive Refinement Strategy

**Energy Mode Integration:**

  Energy Mode   Stage 1   Stage 2   Expected QPS   Expected Recall@10
  ------------- --------- --------- -------------- --------------------
  Eco           PQ-only   None      \~15,000       \~0.85
  Balanced      PQ        Top k×2   \~8,000        \~0.92
  Performance   YCbCr     All       \~5,000        \~0.95

**Implementation:**

``` go
func (s *Store) selectRefinementStrategy() RefinementStrategy {
    profile := energy.Current()
    switch profile.Mode {
    case energy.Eco:
        return &PQOnlyStrategy{refiner: s.pqRefiner}
    case energy.Balanced:
        return &HybridStrategy{approx: s.pqRefiner, exact: s.ycbrRefiner, factor: 2}
    case energy.Performance:
        return &ExactStrategy{refiner: s.ycbrRefiner}
    default:
        return &HybridStrategy{approx: s.pqRefiner, exact: s.ycbrRefiner, factor: 2}
    }
}
```

# ## 4.3 WARP_REFINER_MODE Extension

**Current:** Only "ycbr" and "pq" supported

**New Modes:** - `"avq"` -- Use AVQ for refinement - `"hybrid"` --
Two-stage (PQ → YCbCr) - `"hybrid-avq"` -- Two-stage (AVQ → YCbCr) -
`"adaptive"` -- Choose based on ENERGY_MODE

**Implementation:** Update `refinerMode()` in `store.go` to instantiate
appropriate refiner

------------------------------------------------------------------------

# # Phase 5: Advanced Features (12+ weeks)

**Goal:** Competitive with state-of-the-art systems

# ## 5.1 HNSW Integration (Optional)

**Motivation:** FAISS HNSW achieves \~50k QPS @ 0.95 Recall@10 on SIFT1M

**Approach:** - Implement HNSW as alternative YIndex (implements
`indexing.YIndex`) - Use for compressed (Y, Cb, Cr) space instead of
IVF - Hierarchical graph navigation for log(N) search complexity

**Effort:** 8-12 weeks (complex algorithm, tuning required)

**Expected:** 5-10× QPS improvement over IVF (at cost of build time and
memory)

# ## 5.2 GPU Refinement

**Motivation:** Batch distance computations on GPU for throughput

**Approach:** 1. Use CUDA/OpenCL for batch distance calculations 2.
Amortize GPU transfer overhead over large candidate sets 3. Useful for
high-throughput scenarios (\>1000 QPS)

**Challenges:** - GPU memory management - Requires cuBLAS/cuFFT for
matrix ops - Platform-specific (NVIDIA, AMD, Apple Metal)

**Effort:** 6-8 weeks

**Expected:** 10-20× QPS for batch queries (\>100 concurrent)

# ## 5.3 Streaming Inserts & Updates

**Current:** Build index from static dataset

**Future:** Support incremental inserts without full rebuild

**Requirements:** - Online PQ/AVQ codebook updates - IVF cluster
rebalancing - Invalidate stale cache entries

**Effort:** 4-6 weeks

**Use Case:** Dynamic corpora (e.g., document streams, real-time
recommendations)

------------------------------------------------------------------------

# # Implementation Guidelines

# ## Development Workflow

1.  **Create Feature Branch**

    ``` bash
    git checkout -b optimize/phase1-memory
    ```

2.  **Implement Change** (follow AGENTS.md guidelines)

    - Add/modify code
    - Update tests
    - Run `make precommit`

3.  **Benchmark Before/After**

    ``` bash
# Baseline
    go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x ./tests/ > baseline.txt

# After optimization
    go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x ./tests/ > optimized.txt

# Compare
    benchstat baseline.txt optimized.txt
    ```

4.  **Update Documentation**

    - Add entry to `CHANGELOG.md` under `[Unreleased]`
    - Update relevant docs (e.g., `Environment_Variables.md`)
    - Mention `AGENTS.md` in PR description

5.  **Submit PR**

    - Include benchmark results
    - Link to this optimization plan

# ## Coding Standards

**Performance-Critical Code:**

1.  **Avoid Allocations in Hot Paths**

    ``` go
    // ❌ Bad: Allocates every call
    func process(data []float32) []float32 {
        result := make([]float32, len(data))
        // ...
    }

    // ✅ Good: Use sync.Pool
    func process(data []float32) []float32 {
        result := getVectorBuffer(len(data))
        defer putVectorBuffer(result)
        // ...
    }
    ```

2.  **Prefer Slices Over Maps in Loops**

    ``` go
    // ❌ Bad: Map lookup in tight loop
    for _, id := range candidates {
        val := myMap[id] // Hash lookup each time
    }

    // ✅ Good: Pre-allocate slice if possible
    vals := make([]float32, maxID+1)
    for id, v := range myMap {
        vals[id] = v
    }
    for _, id := range candidates {
        val := vals[id] // Direct indexing
    }
    ```

3.  **Batch Operations**

    ``` go
    // ❌ Bad: One-by-one
    for _, vec := range vectors {
        store.Add(vec)
    }

    // ✅ Good: Batch insert
    store.AddBatch(vectors)
    ```

**SIMD Code:**

1.  **Alignment:** Ensure data is 32-byte aligned for AVX2
2.  **Remainder Handling:** Process tail elements separately
3.  **CPU Feature Detection:** Use `cpuid` package, fallback to scalar

# ## Testing Requirements

**For Each Optimization:**

1.  **Unit Tests:** Test isolated function correctness
2.  **Benchmark:** Measure performance impact
3.  **Recall Validation:** Ensure Recall@K doesn't degrade
4.  **Memory Profile:** Check allocations with `go test -memprofile`

**Example:**

``` bash
# Run optimization-specific benchmark
go test -bench=BenchmarkPQDistance -benchmem -cpuprofile=cpu.prof ./pkg/warp/

# Check profile
go tool pprof -top cpu.prof

# Memory analysis
go test -bench=BenchmarkPQDistance -memprofile=mem.prof ./pkg/warp/
go tool pprof -alloc_space mem.prof
```

------------------------------------------------------------------------

# # Validation & Testing Strategy

# ## 1. Correctness Tests

**Invariants to Verify:**

-   **Recall@1 ≥ 0.90** for training data (should find self as nearest
    neighbor)
-   **Recall@100 ≥ 0.95** on SIFT1M (current: 99.19%)
-   **Distance Symmetry:** d(a,b) = d(b,a)
-   **Triangle Inequality:** d(a,c) ≤ d(a,b) + d(b,c) (Euclidean space)

**Synthetic Tests:**

``` go
func TestOptimization_PreservesRecall(t *testing.T) {
    // Generate 10k random vectors
    vectors := generateRandomVectors(10000, 128)

    // Build with old parameters
    storeOld := buildStore(vectors, oldParams)
    recallOld := measureRecall(storeOld, queries, groundTruth)

    // Build with optimized parameters
    storeNew := buildStore(vectors, newParams)
    recallNew := measureRecall(storeNew, queries, groundTruth)

    // Recall should not degrade by >1%
    assert.InDelta(t, recallOld, recallNew, 0.01, "Recall regression detected")
}
```

# ## 2. Performance Regression Tests

**Automated Benchmarking:**

Add to CI pipeline:

``` yaml
# .github/workflows/benchmark.yml
name: Performance Regression
on: [pull_request]
jobs:
  benchmark:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout base
        run: git checkout ${{ github.base_ref }}
      - name: Run baseline
        run: go test -bench=. -benchtime=10x ./tests/ > baseline.txt

      - name: Checkout PR
        run: git checkout ${{ github.head_ref }}
      - name: Run optimized
        run: go test -bench=. -benchtime=10x ./tests/ > pr.txt

      - name: Compare
        run: |
          benchstat baseline.txt pr.txt
# Fail if QPS drops >5% or Recall drops >1%
```

# ## 3. Stress Testing

**Long-Running Stability:**

``` bash
# 1 hour continuous query load
go test -bench=BenchmarkWarpSIFT1M_Baseline \
        -benchtime=100000x \
        -timeout=2h \
        ./tests/
```

**Monitor:** - Memory growth (leak detection) - QPS stability (thermal
throttling) - Error rates

------------------------------------------------------------------------

# # Risk Assessment

# ## High-Risk Changes

  -----------------------------------------------------------------------
  Change                Risk             Mitigation
  --------------------- ---------------- --------------------------------
  SIMD Assembly         Correctness      Extensive unit tests, fallback
                        bugs, segfaults  to scalar

  Modularization        Breaking         Incremental refactor,
                        changes, API     deprecation warnings
                        instability      

  Hybrid Refinement     Recall           Extensive benchmarking,
                        degradation      configurable thresholds
  -----------------------------------------------------------------------

# ## Medium-Risk Changes

  -----------------------------------------------------------------------
  Change                Risk             Mitigation
  --------------------- ---------------- --------------------------------
  Parallel IVF Training Race conditions  Mutex locking, atomic operations

  New Env Variables     Config sprawl,   Sane defaults, comprehensive
                        backward compat  docs
  -----------------------------------------------------------------------

# ## Low-Risk Changes

  -----------------------------------------------------------------------
  Change                Risk             Mitigation
  --------------------- ---------------- --------------------------------
  Pooling Buffers       Minimal          Follow existing pool usage
                        (standard        
                        pattern)         

  Config Centralization Minimal          Tests ensure same behavior
                        (refactoring)    
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # References

# ## Internal Documents

1.  [Warp-Core Optimization
    Planning](https://github.com/mfahsold/fluxibri_core/docs/technical/concepts/Warp_Core_Optimierungen.md)
    -- Original analysis
2.  [Official Benchmark Implementation
    Plan](./Official_Benchmark_Implementation_Plan.md) -- Performance
    targets
3.  [AGENTS.md](../../../AGENTS.md) -- Development guidelines

# ## External Resources

4.  [ann-benchmarks.com](http://ann-benchmarks.com/) --
    Industry-standard benchmarks
5.  [FAISS Wiki](https://github.com/facebookresearch/faiss/wiki) --
    IVF-PQ implementation details
6.  [HNSW Paper](https://arxiv.org/abs/1603.09320) -- Hierarchical
    Navigable Small World graphs
7.  [ScaNN Paper](https://arxiv.org/abs/1908.10396) -- Anisotropic
    vector quantization
8.  [Frequent
    Directions](http://dimacs.rutgers.edu/~graham/pubs/papers/freqdir.pdf)
    -- Streaming PCA algorithm

# ## Code References

9.  `pkg/warp/store.go` -- Main index structure
10. `pkg/warp/ivf.go` -- IVF clustering implementation
11. `pkg/warp/online_pq.go` -- Product quantization
12. `pkg/warp/avq.go` -- Anisotropic vector quantization
13. `pkg/warp/residual_video.go` -- Video-based storage
14. `pkg/warp/streaming_pca.go` -- Streaming PCA (Oja's algorithm)
15. `tests/warp_sift1m_benchmark_test.go` -- SIFT1M benchmark suite

------------------------------------------------------------------------

# # Appendix: Performance Estimation

# ## Expected Improvements by Phase

  --------------------------------------------------------------------------
  Phase       Metric        Baseline         Target        Speedup
  ----------- ------------- ---------------- ------------- -----------------
  **Phase 1** Memory (1M    1.84 GB          1.0 GB        1.8× reduction
              vectors)                                     

              Build Time    \~5 min          \~4 min       1.25× faster

              QPS           TBD              +10-15%       Config tuning
              (baseline)                                   

  **Phase 2** QPS (SIMD     Baseline         +4-8×         Distance =
              dist)                                        bottleneck

              Build Time    4 min            2.5 min       Multi-core
              (parallel)                                   training

  **Phase 3** (No perf      --               --            Maintainability
              change)                                      

  **Phase 4** QPS (hybrid   SIMD baseline    +2-3×         Approx dist
              refine)                                      

              Recall@10     0.95             0.92-0.94     Trade-off

  **Phase 5** QPS (HNSW)    Hybrid baseline  +5-10×        log(N) search

              QPS (GPU      Hybrid baseline  +10-20×       Parallel HW
              batch)                                       
  --------------------------------------------------------------------------

# ## Cumulative Impact (All Phases)

**Conservative Estimates:** - **QPS:** 5,000 (baseline) → 50,000
(HNSW+SIMD+Hybrid) = **10× improvement** - **Memory:** 1.84 GB → 1.0 GB
= **45% reduction** - **Build Time:** 5 min → 2 min = **2.5× faster** -
**Recall@10:** 0.95 → 0.93 (acceptable trade-off for 10× QPS)

**Comparison with FAISS:** - FAISS IVF: 15k QPS @ 0.94 Recall@10 - FAISS
HNSW: 50k QPS @ 0.95 Recall@10 - **Warp-Core Target:** 50k QPS @ 0.93
Recall@10 ✅ Competitive

------------------------------------------------------------------------

# # Next Steps

1.  **Immediate (This Week):**
    - Review and approve this optimization plan
    - Prioritize Phase 1 tasks (Quick Wins)
    - Create GitHub issues for each Phase 1 task
2.  **Short-Term (Next 2 Weeks):**
    - Implement Phase 1.1 (Memory Optimizations)
    - Add new environment variables (Phase 1.2)
    - Fix benchmark metrics (Phase 1.3)
3.  **Medium-Term (Q4 2025):**
    - Complete Phase 1 and Phase 2
    - Begin modularization (Phase 3)
    - Validate with SIFT1M and GloVe-100 benchmarks
4.  **Long-Term (Q1-Q2 2026):**
    - Implement hybrid refinement (Phase 4)
    - Evaluate HNSW integration (Phase 5.1)
    - Production hardening and monitoring

------------------------------------------------------------------------

**Document Status:** ✅ Complete **Last Updated:** 2025-10-03 **Owner:**
Core Team **Review Cycle:** Monthly (align with benchmark results)
