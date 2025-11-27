# Warp-Core SIMD Integration Audit

# # Executive Summary

**Status:** SIMD distance functions already implemented and integrated
in key hot paths (WARP-1, OPT-01).

**Current Coverage:** - ✅ **PQ Distance Computation**
(`online_pq.go`) - SIMD enabled - ✅ **AVQ Asymmetric Distance**
(`avq.go`) - SIMD enabled - ✅ **IVF Centroid Search** (`ivf/ivf.go`) -
SIMD enabled - ⏳ **Residual Video Decode** (`residual_video.go`) -
Opportunity - ⏳ **Batch Refinement** (Phase 4) - Future work

**SIMD Backend:** Runtime-adaptive (AVX-512/AVX2/NEON/Generic) -
**Location:** `pkg/warpstore/distance/simd/` - **Support:** x86_64
(AVX2/AVX-512), ARM64 (NEON), Generic fallback

------------------------------------------------------------------------

# # Current SIMD Integration

# ## ✅ Online Product Quantization (OPT-01)

**File:** `pkg/warpstore/online_pq.go` **Function:**
`l2DistanceSquared()` **Lines:** \~200-210

**Before:**

``` go
func l2DistanceSquared(a, b []float32) float32 {
    var sum float32
    for i := range a {
        diff := a[i] - b[i]
        sum += diff * diff
    }
    return sum
}
```

**After (Phase 1, OPT-01):**

``` go
func l2DistanceSquared(a, b []float32) float32 {
    return simd.EuclideanDistance(a, b)
}
```

**Impact:** 8-16× speedup on AVX2/AVX-512, 4× on NEON

------------------------------------------------------------------------

# ## ✅ Anisotropic Vector Quantization (OPT-01)

**File:** `pkg/warpstore/avq.go` **Function:** `AsymmetricDistance()`
**Lines:** \~150-170

**Integration:**

``` go
func (avq *AnisotropicVQ) AsymmetricDistance(query []float32, code []uint8) float32 {
    // Dequantize code → approximate vector
    approx := getVectorBuffer(avq.dims) // OPT-04: From pool
    defer putVectorBuffer(approx)

    for i := range approx {
        approx[i] = avq.scale[i] * float32(code[i])
    }

    // SIMD distance computation
    return simd.EuclideanDistance(query, approx)
}
```

**Impact:** Critical for PQ refinement (used in Phase 4 hybrid)

------------------------------------------------------------------------

# ## ✅ IVF Centroid Search (OPT-01)

**File:** `pkg/warpstore/ivf/ivf.go` **Function:**
`findNearestCentroid()`, `initializeCentroidsKMeansPlusPlus()`
**Lines:** \~130-140, \~100-110

**Integration:**

``` go
func (ivf *IVFIndex) findNearestCentroid(vec []float32) int {
    minDist := float32(math.MaxFloat32)
    nearest := 0
    for i, centroid := range ivf.centroids {
        dist := simd.EuclideanDistance(vec, centroid) // SIMD enabled
        if dist < minDist {
            minDist = dist
            nearest = i
        }
    }
    return nearest
}
```

**Impact:** - K-means++ initialization: 2-3× faster - Assignment step:
8-10× faster (combined with OPT-09 parallelization)

------------------------------------------------------------------------

# # Opportunities for Further SIMD Integration

# ## ⏳ Residual Video Decode Path

**File:** `pkg/warpstore/residual_video.go` **Function:**
`decodeResiduals()` **Current Status:** Sequential decode

**Opportunity:**

``` go
// Current: Sequential pixel-by-pixel decode
for i, frame := range frames {
    for j, pixel := range frame.Y {
        residuals[i][j] = float32(pixel) / 255.0 - mean
    }
}

// SIMD Opportunity: Batch decode + normalize
func decodeBatch(pixels []uint8, mean float32) []float32 {
    return simd.U8ToF32Normalize(pixels, mean, 255.0)
}
```

**Expected Impact:** 2-4× faster decode (marginal, decode not a
bottleneck)

**Priority:** LOW (Phase 3+ if residual decode becomes bottleneck)

------------------------------------------------------------------------

# ## ⏳ Batch PQ Refinement (Phase 4)

**File:** Phase 4 implementation (not yet created) **Function:**
Two-stage PQ→YCbCr refinement

**Planned SIMD:**

``` go
// Stage 1: Fast PQ filter (top 10k → 1k candidates)
func batchPQDistance(query []float32, codes [][]uint8, pq *OnlinePQ) []float32 {
    distances := make([]float32, len(codes))

    // SIMD batch distance computation
    for i, code := range codes {
        distances[i] = pq.AsymmetricDistance(query, code) // Already SIMD
    }

    return distances
}

// Stage 2: Precise YCbCr refinement (top 1k → final k)
func batchYCbCrRefine(query []float32, candidates []int, store *Store) []float32 {
    distances := make([]float32, len(candidates))

    // SIMD batch refinement
    for i, idx := range candidates {
        vec := store.reconstructVector(idx) // Decompress
        distances[i] = simd.EuclideanDistance(query, vec)
    }

    return distances
}
```

**Expected Impact:** 3-5× faster refinement (Phase 4 target)

**Priority:** HIGH (Phase 4 implementation)

------------------------------------------------------------------------

# # SIMD Backend Architecture

# ## Runtime Detection

**File:** `pkg/warpstore/distance/simd/detect.go`

``` go
var backend string

func init() {
    backend = detectSIMD()
}

func detectSIMD() string {
    switch runtime.GOARCH {
    case "amd64":
        if hasAVX512() {
            return "avx512"
        } else if hasAVX2() {
            return "avx2"
        }
        return "generic"

    case "arm64":
        return "neon" // Always available on ARM64

    default:
        return "generic"
    }
}
```

# ## Implementation Files

    pkg/warpstore/distance/simd/
    ├── distance.go          # Generic interface
    ├── euclidean_generic.go # Fallback (pure Go)
    ├── euclidean_amd64.go   # AVX2/AVX-512 (assembly)
    ├── euclidean_arm64.go   # NEON (assembly)
    └── detect.go            # Runtime detection

# ## Performance Characteristics

  Backend       Throughput         Latency   Notes
  ------------- ------------------ --------- ------------------
  **AVX-512**   16× floats/cycle   39ns      Best x86_64
  **AVX2**      8× floats/cycle    75ns      Common x86_64
  **NEON**      4× floats/cycle    182ns     ARM64 (observed)
  **Generic**   1× float/cycle     \~400ns   Fallback

*Measured on: x86_64 (AMD Ryzen), ARM64 (Apple M1/similar)*

------------------------------------------------------------------------

# # Validation & Testing

# ## Unit Tests

``` bash
# SIMD correctness
go test -v ./pkg/warpstore/distance/simd/

# Integration tests
go test -v ./pkg/warpstore/ -run=TestSIMDIntegration
```

# ## Benchmarks

``` bash
# SIMD distance functions
go test -bench=BenchmarkEuclideanDistance ./pkg/warpstore/distance/simd/

# End-to-end impact
go test -bench=BenchmarkWarpSIFT1M_Baseline ./tests/
```

# ## Performance Regression Detection

**Metrics to track:** - Distance computation latency (should decrease
with SIMD) - Query QPS (should increase with SIMD) - Recall@10 (should
stay constant \>0.90)

**Automated checks:**

``` bash
# Before/after comparison
make benchmark-simd
```

------------------------------------------------------------------------

# # Phase 2.3 Recommendation

**Status:** SIMD already well-integrated in critical paths ✅

**Remaining Work:** 1. ⏳ Residual video decode (LOW priority - not a
bottleneck) 2. ⏳ Batch refinement (HIGH priority - Phase 4
implementation)

**Recommendation:** **DEFER Phase 2.3 to Phase 4**

**Rationale:** - Current SIMD coverage is excellent (PQ, AVQ, IVF all
enabled) - Remaining opportunities are either low-impact (residual
decode) or future work (Phase 4 hybrid) - Better to focus on Phase 3
(modularization) to prepare for Phase 4

------------------------------------------------------------------------

# # References

-   **SIMD Implementation:** `pkg/warpstore/distance/simd/` (Phase 1,
    OPT-01)
-   **Intel Intrinsics Guide:**
    https://www.intel.com/content/www/us/en/docs/intrinsics-guide/
-   **ARM NEON Guide:**
    https://developer.arm.com/architectures/instruction-sets/intrinsics/
-   **Phase 1 Notes:**
    `docs/3_reference/performance/Optimization_Quick_Reference.md`

------------------------------------------------------------------------

# # Changelog

-   **2025-10-03:** Created SIMD audit document (Phase 2.3 analysis)
-   **2025-10-03:** Recommendation: Defer remaining SIMD work to Phase 4
