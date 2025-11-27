# Warp-Core Phase 3 Modularization Strategy

# # Executive Summary

**Goal:** Refactor `store.go` (2186 lines, 61 functions) into clean,
testable subpackages.

**Timeline:** 4-8 weeks (Medium priority)

**Expected Benefits:** - **Maintainability:** Easier to understand and
modify - **Testability:** Isolated unit tests per component -
**Performance:** Clearer optimization boundaries - **Extensibility:**
Easier to add new compression/index methods

**Risk:** MEDIUM (large refactoring, potential for regressions)

------------------------------------------------------------------------

# # Current Architecture Analysis

# ## store.go Structure (2186 lines)

**Key Components Identified:**

1.  **Core Data Structures** (\~150 lines)
    - `Store` struct (96 fields)
    - `BuildOptions` struct
    - Config structs (yIndexConfig, etc.)
2.  **Compression Layer** (\~400 lines)
    - PCA projection (Y/Cb/Cr decomposition)
    - Residual quantization + video encoding
    - PQ/AVQ integration
3.  **Index Layer** (\~600 lines)
    - IVF index training + search
    - Y-index management
    - Context tree building
4.  **Query Path** (\~500 lines)
    - Query planning (IVF vs. linear)
    - Refinement (YCbCr, PQ, AVQ)
    - Adaptive threshold (tau)
5.  **Persistence** (\~300 lines)
    - Save/Load (GOB + memvid)
    - Video artifact management
    - Metadata serialization
6.  **Utilities** (\~236 lines)
    - Distance functions (now in simd/)
    - Vector normalization
    - Helpers (parseEnvInt, etc.)

**Dependencies:** - `pkg/warpstore/ivf/` - IVF index -
`pkg/warpstore/distance/simd/` - SIMD distance -
`pkg/warpstore/cache/` - LRU cache - `pkg/warpstore/metrics/` - Recall
metrics - `pkg/warpstore/core/` - Interfaces (empty stub)

------------------------------------------------------------------------

# # Proposed Modular Architecture

# ## Target Package Structure

    pkg/warpstore/
    ├── core/                    # Core interfaces & types
    │   ├── interfaces.go        # Store, Compressor, Index, Refiner
    │   ├── options.go           # BuildOptions, QueryOptions
    │   └── errors.go            # Custom errors
    │
    ├── compress/                # Compression layer
    │   ├── pca.go              # PCA Y/Cb/Cr decomposition
    │   ├── residual.go         # Residual quantization
    │   ├── pq.go               # Product Quantization wrapper
    │   ├── avq.go              # Anisotropic VQ wrapper
    │   └── video.go            # Video encoding/decoding
    │
    ├── index/                   # Index layer
    │   ├── yindex.go           # Y-axis index (IVF/linear)
    │   ├── ivf_wrapper.go      # IVF integration
    │   ├── context_tree.go     # Context tree wrapper
    │   └── builder.go          # Index construction
    │
    ├── query/                   # Query execution
    │   ├── planner.go          # Query planning (IVF vs. linear)
    │   ├── refiner.go          # Multi-stage refinement
    │   ├── adaptive.go         # Adaptive threshold (tau)
    │   └── executor.go         # Query execution engine
    │
    ├── persist/                 # Persistence layer
    │   ├── serializer.go       # GOB serialization
    │   ├── video_artifacts.go  # Memvid artifact management
    │   └── metadata.go         # Metadata handling
    │
    ├── store.go                 # Facade (orchestrates subpackages)
    ├── config.go                # Configuration (already done, OPT-06)
    ├── ivf_config.go            # IVF config (already done, OPT-07)
    │
    └── testdata/                # Dataset loaders (already done)
        ├── sift1m.go
        ├── glove.go
        └── fashion_mnist.go

------------------------------------------------------------------------

# # Migration Strategy

# ## Phase 3.1: Interfaces & Core Types (Week 1-2)

**Goal:** Define clean interfaces without breaking existing code

**Tasks:** 1. **Create `core/interfaces.go`:**

``` go
package core

// Compressor compresses vectors into Y/Cb/Cr + residuals
type Compressor interface {
    Compress(vectors [][]float32) (*CompressedData, error)
    Decompress(data *CompressedData, idx int) ([]float32, error)
}

// Index manages Y-axis index for fast k-NN search
type Index interface {
    Build(yValues []float32, opts *IndexOptions) error
    Search(queryY float32, k int) ([]int, error)
}

// Refiner refines candidate results with full vectors
type Refiner interface {
    Refine(query []float32, candidates []int, k int) ([]int, error)
}

// Store orchestrates Compressor + Index + Refiner
type Store interface {
    Query(query []float32, k int) ([]int, error)
    Save(path string) error
    Load(path string) error
}
```

2.  **Move BuildOptions → `core/options.go`**
3.  **Create custom errors → `core/errors.go`**

**Validation:** No functional changes, existing tests pass ✅

------------------------------------------------------------------------

# ## Phase 3.2: Extract Compression Layer (Week 3-4)

**Goal:** Move PCA/residual/video code out of store.go

**Tasks:** 1. **Create `compress/pca.go`:** - Move PCA projection code
(lines 405-475 of store.go) - Implement `PCACompressor` struct - Add
unit tests for PCA only

2.  **Create `compress/residual.go`:**
    - Move residual quantization (lines 476-520)
    - Implement `ResidualQuantizer` struct
3.  **Create `compress/video.go`:**
    - Move video encoding/decoding (lines 521-600)
    - Wrapper around `pkg/memvid`
4.  **Update store.go:**
    - Replace inline code with `compressor.Compress()`
    - Keep Store as orchestrator

**Validation:** - Unit tests for each compress/ module - Integration
test: Build + Query still works - Performance test: No regression in
build time

------------------------------------------------------------------------

# ## Phase 3.3: Extract Index Layer (Week 5-6)

**Goal:** Clean separation of Y-index management

**Tasks:** 1. **Create `index/yindex.go`:** - Move IVF wrapper (lines
605-650) - Move context tree integration (lines 651-700) - Implement
`YIndex` interface

2.  **Create `index/builder.go`:**
    - Move index construction logic
    - Parallel building (already done in store.go)
3.  **Update store.go:**
    - Replace inline code with `index.Build()`
    - Keep Store as orchestrator

**Validation:** - Unit tests for index/ modules - IVF tests still pass -
Build time unchanged (parallel logic preserved)

------------------------------------------------------------------------

# ## Phase 3.4: Extract Query Layer (Week 7)

**Goal:** Separate query planning from execution

**Tasks:** 1. **Create `query/planner.go`:** - Move query planning (IVF
vs. linear decision) - Adaptive threshold logic

2.  **Create `query/refiner.go`:**
    - Move refinement logic (PQ, AVQ, YCbCr)
    - Two-stage refinement (Phase 4 prep)
3.  **Create `query/executor.go`:**
    - Orchestrate planner + refiner
    - Metrics collection
4.  **Update store.go:**
    - Delegate to `query.Execute()`

**Validation:** - Query tests pass - QPS unchanged (parallelization
preserved) - Recall@10 \>0.90

------------------------------------------------------------------------

# ## Phase 3.5: Extract Persistence Layer (Week 8)

**Goal:** Clean serialization abstractions

**Tasks:** 1. **Create `persist/serializer.go`:** - Move GOB save/load
logic - Version handling

2.  **Create `persist/video_artifacts.go`:**
    - Move memvid artifact management
    - Cleanup logic
3.  **Update store.go:**
    - Delegate to `persist.Save()` / `persist.Load()`

**Validation:** - Save/Load tests pass - Backward compatibility with old
.gob files

------------------------------------------------------------------------

# ## Phase 3.6: Final Cleanup (Week 8+)

**Goal:** Slim store.go to pure orchestration

**Final store.go structure (\~300 lines):**

``` go
package warpstore

import (
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/compress"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/index"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
    "github.com/mfahsold/fluxibri_core/pkg/warpstore/persist"
)

type Store struct {
    compressor compress.Compressor
    index      index.Index
    refiner    query.Refiner
    persister  persist.Persister
    cfg        *Config
}

func BuildWithOptions(opts *BuildOptions, embeds [][]float32) (*Store, error) {
    // Orchestrate:
    // 1. compressor.Compress(embeds)
    // 2. index.Build(yValues)
    // 3. refiner.Init(compressed)
    // 4. return &Store{...}
}

func (s *Store) Query(query []float32, k int) ([]int, error) {
    // Delegate to query.Execute(s, query, k)
}

func (s *Store) Save(path string) error {
    // Delegate to persister.Save(s, path)
}

func (s *Store) Load(path string) error {
    // Delegate to persister.Load(path)
}
```

------------------------------------------------------------------------

# # Testing Strategy

# ## Per-Module Tests

**compress/ tests:** - PCA projection accuracy (Y/Cb/Cr variance) -
Residual reconstruction error - Video encode/decode round-trip

**index/ tests:** - IVF centroid quality (k-means convergence) - Context
tree structure - Search correctness (brute force validation)

**query/ tests:** - Planner decision logic (IVF vs. linear) - Refiner
correctness (exact distance match) - Adaptive threshold convergence

**persist/ tests:** - Save/Load round-trip - Version compatibility -
Error handling (corrupted files)

# ## Integration Tests

**Full pipeline:**

``` bash
go test -v ./pkg/warpstore/ -run=TestBuildAndQuery
go test -v ./pkg/warpstore/ -run=TestSaveLoad
```

**Recall validation:**

``` bash
go test -v ./tests/ -run=TestWarpRecallImprovement
```

# ## Performance Regression Tests

**Benchmarks:**

``` bash
# Before modularization
go test -bench=BenchmarkWarpBuild_Parallelization -benchtime=1x ./tests/ > before.txt

# After modularization
go test -bench=BenchmarkWarpBuild_Parallelization -benchtime=1x ./tests/ > after.txt

# Compare
benchcmp before.txt after.txt
```

**Acceptance Criteria:** - Build time: \<5% regression - Query QPS: \<5%
regression - Recall@10: Unchanged (\>0.90) - Memory: Unchanged

------------------------------------------------------------------------

# # Risk Mitigation

# ## High-Risk Areas

1.  **Parallel Code:**
    - Risk: Breaking parallelization during refactor
    - Mitigation: Extract parallel logic into dedicated helpers first
    - Validation: Build benchmark shows no regression
2.  **IVF Training:**
    - Risk: Breaking k-means convergence
    - Mitigation: Preserve exact logic, add unit tests
    - Validation: IVF tests + recall tests pass
3.  **Serialization:**
    - Risk: Breaking backward compatibility
    - Mitigation: Keep version tags, test old .gob files
    - Validation: Load tests with v1.0 files

# ## Rollback Plan

**Per-phase rollback:** - Each phase is a separate PR with feature
flag - If regression detected, disable feature flag - Roll back PR if
unfixable

**Feature flags:**

``` go
// Enable modular architecture (default: false until Phase 3.6)
if os.Getenv("WARP_USE_MODULAR") == "1" {
    return NewModularStore(opts, embeds)
} else {
    return NewLegacyStore(opts, embeds)
}
```

------------------------------------------------------------------------

# # Success Metrics

# ## Code Quality

**Before (store.go monolith):** - 2186 lines, 61 functions - Cyclomatic
complexity: \~150 - Test coverage: \~70%

**After (modular):** - store.go: \<300 lines (orchestrator) - Average
module: 200-400 lines - Cyclomatic complexity: \<20 per module - Test
coverage: \>85%

# ## Performance

**No regression allowed:** - Build time: ±5% - Query QPS: ±5% -
Recall@10: Unchanged - Memory: ±5%

# ## Maintainability

**Improved:** - Clear module boundaries - Isolated testing - Easier to
add new compression/index methods - Prepare for Phase 4 (hybrid
refinement)

------------------------------------------------------------------------

# # Phase 4 Preparation

**Modularization enables:** 1. **Hybrid Refinement:** Easy to add
`compress/hybrid.go` 2. **Multiple Index Types:** IVF, HNSW, PGM-Index
3. **Pluggable Compression:** PQ, AVQ, LSQ, OPQ 4. **A/B Testing:**
Compare strategies with feature flags

**Phase 4 will leverage:** - `query/refiner.go` for two-stage PQ→YCbCr -
`compress/` for new compression methods - `index/` for alternative
indexes

------------------------------------------------------------------------

# # Timeline Summary

  Phase   Duration    Deliverable             Risk
  ------- ----------- ----------------------- --------
  3.1     1-2 weeks   Interfaces defined      LOW
  3.2     2 weeks     Compression extracted   MEDIUM
  3.3     2 weeks     Index extracted         MEDIUM
  3.4     1 week      Query extracted         HIGH
  3.5     1 week      Persistence extracted   LOW
  3.6     1+ week     Final cleanup           LOW

**Total:** 4-8 weeks depending on validation thoroughness

------------------------------------------------------------------------

# # References

-   **Current store.go:** 2186 lines, 61 functions
-   **Phase 1+2 docs:** Config (OPT-06), IVF params (OPT-07), Parallel
    k-means (OPT-09)
-   **Phase 4 plan:** `Warp_Core_Optimization_Plan.md` (Hybrid
    refinement)

------------------------------------------------------------------------

# # Changelog

-   **2025-10-03:** Created Phase 3 modularization strategy
-   **2025-10-03:** Analyzed store.go structure (2186 lines, 61
    functions)
-   **2025-10-03:** Defined 6-phase migration plan with risk mitigation
