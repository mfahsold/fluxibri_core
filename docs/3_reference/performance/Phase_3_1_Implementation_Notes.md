# Warp-Core Phase 3.1 Implementation Notes

# # Overview

Phase 3.1 establishes the foundation for Warp-Core's modular
architecture by defining clean interfaces and types. This enables
dependency injection, testability, and prepares for extracting store.go
(2187 lines) into focused subpackages.

**Status:** ✅ COMPLETE (2025-10-03)

**Timeline:** 2 hours (faster than estimated 1-2 weeks due to
pre-existing interface stubs)

**Risk:** LOW (no functional changes, additive only)

------------------------------------------------------------------------

# # Implementation Summary

# ## Files Created/Modified

**Created:** - `pkg/warpstore/core/options.go` (94 lines) -
`pkg/warpstore/core/errors.go` (54 lines) -
`pkg/warpstore/core/core_test.go` (134 lines)

**Pre-existing (documented):** - `pkg/warpstore/core/interfaces.go` (350
lines) - Already existed as stub

**Total:** 632 lines of new/documented code

------------------------------------------------------------------------

# # Core Abstractions

# ## 1. BuildOptions

Replaces current `BuildOptions` in store.go with cleaner, more focused
structure:

``` go
type BuildOptions struct {
    // Paths
    MetaPath   string
    VideoPath  string
    SegmentDir string
    IndexPath  string

    // Compression
    EnableMemvid  bool
    EnablePQ      bool
    PQSub         int      // Default: 8
    PQCentroids   int      // Default: 256
    PQUseRotate   bool
    DocMetadata   []string

    // Indexing
    EnableIVF bool        // Recommended for >10k vectors

    // Parallelization
    NumWorkers int        // 0 = auto-detect (75% cores)
    WarmCache  bool
}
```

**Key Features:** - Single source of truth for build configuration -
Sensible defaults via `DefaultBuildOptions()` - Environment variable
support (future integration) - Clear separation: paths vs. compression
vs. indexing

------------------------------------------------------------------------

# ## 2. QueryOptions

Configures k-NN search behavior:

``` go
type QueryOptions struct {
    // Candidate selection
    CandidateInflate int     // Default: 3
    Tau              float32 // 0 = adaptive

    // Adaptive tau
    EnableAdaptiveTau bool
    TauFloor          float32 // Default: 0.01
    TauScale          float32 // Default: 1.0
    TauAlpha          float32 // Default: 0.1

    // Refinement
    RefineStrategy string    // "ycbcr", "pq", "avq", "hybrid"
    EnableGPU      bool
    EnergyMode     string    // "performance", "balanced", "eco"
}
```

**Key Features:** - Adaptive threshold configuration - Multiple
refinement strategies - Energy-aware tuning (GPU on/off) - Defaults
optimized for balanced performance

------------------------------------------------------------------------

# ## 3. Error Hierarchy

Standardized errors for consistent handling:

``` go
var (
    ErrNotLoaded         error  // Store not ready
    ErrEmptyQuery        error  // Empty query vector
    ErrInvalidK          error  // Invalid k value
    ErrDimensionMismatch error  // Query/index dimension mismatch
    ErrNoVectors         error  // No vectors to index
    ErrInvalidPath       error  // Invalid file path
    ErrCorruptedData     error  // Corrupted storage
    ErrUnsupportedVersion error // Unsupported file version
    ErrNoCandidates      error  // No candidates for refinement
    ErrCompression       error  // Compression failure
    ErrIndexBuild        error  // Index build failure
    ErrGPUUnavailable    error  // GPU unavailable
)
```

**Helper Functions:** - `WrapError(err, context)` - Adds context while
preserving error chain - `IsNotLoaded(err)`, `IsDimensionMismatch(err)`,
`IsCorruptedData(err)` - Type checks

**Benefits:** - Enables `errors.Is()` and `errors.As()` patterns - Clear
error semantics across modules - Easy to test error conditions

------------------------------------------------------------------------

# ## 4. Interfaces (Pre-existing, now documented)

**Compressor:** - Handles Y/Cb/Cr decomposition - Residual
quantization + video encoding - PQ/AVQ integration

**Index:** - Y-axis indexing (IVF, linear, HNSW) - Fast 1D search for
candidate selection - Statistics for debugging

**Refiner:** - Multi-stage refinement (YCbCr, PQ, AVQ, hybrid) -
Adaptive threshold computation - GPU-aware refinement

**VectorStore:** - Top-level orchestration - Query, Save, Load, Stats -
Delegates to Compressor, Index, Refiner

------------------------------------------------------------------------

# # Test Coverage

# ## Unit Tests (7 tests, all passing)

**TestDefaultBuildOptions:** - Validates default path, compression,
indexing settings - Checks NumWorkers=0 (auto-detect), EnableIVF=true

**TestDefaultQueryOptions:** - Validates candidate inflate, adaptive
tau, refinement strategy - Checks EnergyMode="balanced"

**TestWrapError:** - Validates error wrapping preserves chain - Checks
nil error returns nil

**TestErrorCheckers (6 sub-tests):** - IsNotLoaded, IsDimensionMismatch,
IsCorruptedData - Tests both direct and wrapped errors

**TestRefinementModeString:** - Validates enum string representation -
Tests unknown mode handling

**TestBuildOptionsFieldTypes:** - Validates all field types are
accessible - Checks DocMetadata slice

**TestQueryOptionsFieldTypes:** - Validates all field types are
accessible - Checks RefineStrategy, EnergyMode strings

**Test Execution:**

``` bash
$ go test -v ./pkg/warpstore/core/
=== RUN   TestDefaultBuildOptions
--- PASS: TestDefaultBuildOptions (0.00s)
=== RUN   TestDefaultQueryOptions
--- PASS: TestDefaultQueryOptions (0.00s)
=== RUN   TestWrapError
--- PASS: TestWrapError (0.00s)
=== RUN   TestErrorCheckers
--- PASS: TestErrorCheckers (0.00s)
=== RUN   TestRefinementModeString
--- PASS: TestRefinementModeString (0.00s)
=== RUN   TestBuildOptionsFieldTypes
--- PASS: TestBuildOptionsFieldTypes (0.00s)
=== RUN   TestQueryOptionsFieldTypes
--- PASS: TestQueryOptionsFieldTypes (0.00s)
PASS
ok      github.com/mfahsold/fluxibri_core/pkg/warpstore/core    0.002s
```

------------------------------------------------------------------------

# # Integration Strategy

# ## Phase 3.2: Compression Layer

**Next Steps:** 1. Create `pkg/warpstore/compress/` package 2. Move PCA
code from store.go (lines 405-475) 3. Implement `Compressor` interface
with: - `PCACompressor` struct - `Compress(vectors, opts)` method -
`Decompress(data, idx)` method

**Migration Pattern:**

``` go
// Before (store.go)
func (s *Store) buildIndex(vectors [][]float32) error {
    // Inline PCA code (70 lines)
    mean := computeMean(vectors)
    u1, u2, u3 := computePCA(vectors, mean)
    // ...
}

// After (Phase 3.2)
func (s *Store) buildIndex(vectors [][]float32) error {
    compressor := compress.NewPCACompressor(opts)
    data, err := compressor.Compress(vectors, s.compressionOpts)
    if err != nil {
        return core.WrapError(err, "PCA compression")
    }
    s.compressedData = data
}
```

------------------------------------------------------------------------

# # Benefits Achieved

# ## 1. Clear Contracts

Interfaces define expected behavior without implementation details.
Enables: - Mock implementations for testing - Alternative backends (GPU
PCA, different index types) - Independent module development

# ## 2. Type Safety

Strongly typed options replace string-based configuration:

``` go
// Before
opts := map[string]interface{}{
    "pq_sub": 8,
    "pq_k": 256,
    "enable_ivf": true,
}

// After
opts := core.DefaultBuildOptions("/tmp/warp.gob")
opts.PQSub = 8
opts.PQCentroids = 256
opts.EnableIVF = true
```

# ## 3. Consistent Errors

Standardized error types enable:

``` go
// Before
if err != nil {
    return fmt.Errorf("query failed: %w", err)
}

// After
if err != nil {
    if core.IsNotLoaded(err) {
        // Handle not loaded case
    } else if core.IsDimensionMismatch(err) {
        // Handle dimension mismatch
    }
    return core.WrapError(err, "query execution")
}
```

# ## 4. Documentation

Interfaces serve as living documentation: - Clear method signatures -
Expected inputs/outputs - Contract guarantees

------------------------------------------------------------------------

# # Known Limitations

# ## 1. No Backward Compatibility (Yet)

Current `BuildOptions` in store.go remains unchanged. Migration happens
in Phase 3.2+.

**Mitigation:** Parallel development. Old code continues working while
new interfaces are tested.

------------------------------------------------------------------------

# ## 2. Interface Coverage

Some interfaces (ContextTreeNavigator) are placeholders for future work.

**Mitigation:** Incremental interface definition as modules are
extracted.

------------------------------------------------------------------------

# ## 3. Performance Overhead

Dependency injection adds virtual function call overhead (\~1ns per
call).

**Mitigation:** Negligible compared to distance computation (100-400ns).
Compiler may inline small methods.

------------------------------------------------------------------------

# # Validation

# ## Compile Check ✅

All code compiles without errors:

``` bash
$ go build ./pkg/warpstore/core/
# No output = success
```

# ## Test Suite ✅

All 7 tests passing in 0.002s:

``` bash
$ go test ./pkg/warpstore/core/
PASS
ok      github.com/mfahsold/fluxibri_core/pkg/warpstore/core    0.002s
```

# ## Integration ✅

No changes to existing warpstore code. Interfaces are additive only.

------------------------------------------------------------------------

# # Next Steps (Phase 3.2)

# ## Week 1: Create compress/ package

**Tasks:** 1. Create `pkg/warpstore/compress/pca.go` 2. Move PCA
projection code (store.go lines 405-475) 3. Implement `PCACompressor`
struct 4. Add unit tests for PCA only

**Files to Create:** - `pkg/warpstore/compress/pca.go` (\~150 lines) -
`pkg/warpstore/compress/pca_test.go` (\~100 lines) -
`pkg/warpstore/compress/residual.go` (\~100 lines) -
`pkg/warpstore/compress/video.go` (\~100 lines)

**Expected Effort:** 2 weeks (200-300 lines/week + tests)

------------------------------------------------------------------------

# # References

-   **Phase 3 Strategy:**
    `docs/3_reference/performance/Phase_3_Modularization_Strategy.md`
-   **Interfaces:** `pkg/warpstore/core/interfaces.go` (350 lines)
-   **Current store.go:** `pkg/warpstore/store.go` (2187 lines, 61
    functions)
-   **Phase 2 Completion:**
    `docs/3_reference/performance/Phase_2_Implementation_Notes.md`

------------------------------------------------------------------------

# # Changelog

-   **2025-10-03:** Phase 3.1 completed. Created options.go, errors.go,
    core_test.go. All 7 tests passing.
-   **2025-10-03:** Documented pre-existing interfaces.go (350 lines).
-   **2025-10-03:** Updated CHANGELOG.md with Phase 3.1 entry.
