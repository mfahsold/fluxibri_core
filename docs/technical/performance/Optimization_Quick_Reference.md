# Warp-Core Optimization -- Implementation Quick Reference

> **Vollständiger Plan:**
> [Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)
> **Executive Summary:**
> [Optimization_Roadmap_Summary.md](./Optimization_Roadmap_Summary.md)

# # 📋 Quick Links

-   **Roadmap:** 5 Phasen, Timeline, erwartete Verbesserungen
-   **Code-Analyse:** Hotspots, aktuelle Probleme,
    Verbesserungspotenzial
-   **Validation:** Test-Strategie, CI/CD Integration, Metriken

------------------------------------------------------------------------

# # 🔥 Top Priorities (Start Now)

# ## 1. AVQ Buffer-Pooling (2-3 Tage)

**Problem:** `delta`/`delta2` bei jedem Update alloziert → GC-Druck

**File:** `pkg/warp/avq.go`

**Current Code:**

``` go
func (avq *AnisotropicVQ) Update(x []float32) error {
    delta := make([]float32, avq.dims)   // ❌ Allocation
    delta2 := make([]float32, avq.dims)  // ❌ Allocation
    // ...
}
```

**Fixed Code:**

``` go
func (avq *AnisotropicVQ) Update(x []float32) error {
    delta := getVectorBuffer(avq.dims)   // ✅ From pool
    delta2 := getVectorBuffer(avq.dims)  // ✅ From pool
    defer putVectorBuffer(delta)
    defer putVectorBuffer(delta2)
    // ...
}
```

**Existing Pool:** `pkg/warpstore/pools.go` bereits vorhanden,
`MaxDims=4096`

**Expected:** 20-30% weniger GC-Druck während Build

------------------------------------------------------------------------

# ## 2. PQ Distance Table Pooling (Implementiert)

**Status:** In Phase 5 abgeschlossen (`pkg/warpstore/pools.go`)

**Aktuelle Implementierung:**

``` go
var pqTablePool = sync.Pool{
    New: func() interface{} {
        table := make([][]float32, 32)
        for i := range table {
            table[i] = make([]float32, 256)
        }
        return table
    },
}

func getPQTable(m, k int) [][]float32 {
    table := pqTablePool.Get().([][]float32)
    if len(table) < m {
        fresh := make([][]float32, m)
        for i := range fresh {
            fresh[i] = make([]float32, k)
        }
        return fresh
    }
    sliced := table[:m]
    for i := 0; i < m; i++ {
        if len(sliced[i]) < k {
            sliced[i] = make([]float32, k)
        }
        sliced[i] = sliced[i][:k]
    }
    return sliced
}

func putPQTable(table [][]float32) {
    if len(table) <= 32 {
        pqTablePool.Put(table)
    }
}
```

**Verwendung:**

``` go
func (pq *OnlinePQ) AsymmetricDistance(query []float32, code []uint8) float32 {
    tables := getPQTable(pq.M, pq.K)
    defer putPQTable(tables)
    // ... compute distances mit tables[m][k]
}
```

**Auswirkung:** 10-15 % schnelleres PQ-Refinement, wenn die
Distanztabellen aus dem Pool wiederverwendet werden.

------------------------------------------------------------------------

# ## 3. Env-Variablen hinzufügen (1 Tag)

**File:** Neu erstellen `pkg/warp/config.go`

**Template:**

``` go
package warp

import (
    "os"
    "strconv"
)

type Config struct {
    CandidateMultiplier int // Base IVF fan-out; runtime scales it with the active energy mode
    TauFloor            float64
    TauScale            float64
    CbCrCacheSize       int
    LogLevel            string
    MemvidCRF           int
    MemvidPreset        string
}

func LoadConfig() *Config {
    return &Config{
        CandidateMultiplier: getEnvInt("WARP_CANDIDATE_MULTIPLIER", 5),
        TauFloor:            getEnvFloat("WARP_TAU_FLOOR", 0.12),
        TauScale:            getEnvFloat("WARP_TAU_SCALE", 1.5),
        CbCrCacheSize:       getEnvInt("WARP_CBCR_CACHE_SIZE", 10000),
        LogLevel:            getEnvString("WARP_LOG_LEVEL", "INFO"),
        MemvidCRF:           getEnvInt("WARP_MEMVID_CRF", 23),
        MemvidPreset:        getEnvString("WARP_MEMVID_PRESET", "medium"),
    }
}

func getEnvInt(key string, def int) int {
    if v := os.Getenv(key); v != "" {
        if i, err := strconv.Atoi(v); err == nil {
            return i
        }
    }
    return def
}

func getEnvFloat(key string, def float64) float64 {
    if v := os.Getenv(key); v != "" {
        if f, err := strconv.ParseFloat(v, 64); err == nil {
            return f
        }
    }
    return def
}

func getEnvString(key, def string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return def
}
```

**Update store.go:**

``` go
// In NewStore() or Build():
cfg := LoadConfig()
store.candidateInflate = cfg.CandidateMultiplier
store.tauFloor = cfg.TauFloor
store.tauScale = cfg.TauScale
store.cbcrCache = cache.NewCbCrCache(cfg.CbCrCacheSize)
```

**Documentation:** Update
`docs/technical/reference/Environment_Variables.md`

------------------------------------------------------------------------

# ## 4. IVF-Parameter zentralisieren (2-3 Tage)

**Problem:** `selectYIndexConfig()` berechnet Parameter, dann in
`Build()` überschrieben

**File:** Neu erstellen `pkg/warp/ivf_config.go`

**Template:**

``` go
package warp

import (
    "math"
    "os"
    "strconv"
)

type IVFParams struct {
    NList  int
    NProbe int
}

// ComputeIVFParams calculates optimal IVF parameters
func ComputeIVFParams(n int) IVFParams {
    // Read env overrides first
    if nlist := os.Getenv("WARP_Y_INDEX_NLIST"); nlist != "" {
        if val, err := strconv.Atoi(nlist); err == nil {
            nprobe := computeNProbe(val)
            if np := os.Getenv("WARP_Y_INDEX_NPROBE"); np != "" {
                if val2, err := strconv.Atoi(np); err == nil {
                    nprobe = val2
                }
            }
            return IVFParams{NList: val, NProbe: nprobe}
        }
    }

    // Default formula: nList ≈ 4×√N, bounded [100, 8000]
    nlist := int(4 * math.Sqrt(float64(n)))
    if nlist < 100 {
        nlist = 100
    }
    if nlist > 8000 {
        nlist = 8000
    }

    // nProbe ≈ max(32, nList/8)
    nprobe := computeNProbe(nlist)

    return IVFParams{NList: nlist, NProbe: nprobe}
}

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
```

**Usage in Build():**

``` go
// Replace hardcoded logic:
params := ComputeIVFParams(len(embeds))
yindex.Train(embeds, params.NList)
store.nProbe = params.NProbe
```

------------------------------------------------------------------------

# # 🚀 SIMD Implementation (WARP-2)

# ## Distance Dispatcher Pattern

**File:** `pkg/warp/distance/dispatcher.go`

``` go
package distance

import (
    "github.com/klauspost/cpuid/v2"
)

var EuclideanDistance func(a, b []float32) float32

func init() {
    if cpuid.CPU.Supports(cpuid.AVX512F) {
        EuclideanDistance = euclideanAVX512
    } else if cpuid.CPU.Supports(cpuid.AVX2) {
        EuclideanDistance = euclideanAVX2
    } else if cpuid.CPU.Supports(cpuid.SSE42) {
        EuclideanDistance = euclideanSSE4
    } else {
        EuclideanDistance = euclideanGeneric
    }
}

func euclideanGeneric(a, b []float32) float32 {
    var sum float32
    for i := range a {
        diff := a[i] - b[i]
        sum += diff * diff
    }
    return sum
}

// Stubs (implement in simd_amd64.go, simd_arm64.go):
//go:noescape
func euclideanAVX512(a, b []float32) float32

//go:noescape
func euclideanAVX2(a, b []float32) float32

//go:noescape
func euclideanSSE4(a, b []float32) float32
```

# ## AVX2 Implementation

**File:** `pkg/warp/distance/dist_avx2.c`

``` c
# include <immintrin.h>

float euclidean_avx2(const float* a, const float* b, int n) {
    __m256 sum = _mm256_setzero_ps();
    int i = 0;

    // Process 8 floats at a time
    for (; i <= n - 8; i += 8) {
        __m256 va = _mm256_loadu_ps(a + i);
        __m256 vb = _mm256_loadu_ps(b + i);
        __m256 diff = _mm256_sub_ps(va, vb);
        sum = _mm256_fmadd_ps(diff, diff, sum); // FMA: sum += diff*diff
    }

    // Horizontal sum of 8 lanes
    __m128 low = _mm256_castps256_ps128(sum);
    __m128 high = _mm256_extractf128_ps(sum, 1);
    __m128 sum128 = _mm_add_ps(low, high);
    sum128 = _mm_hadd_ps(sum128, sum128);
    sum128 = _mm_hadd_ps(sum128, sum128);
    float result = _mm_cvtss_f32(sum128);

    // Process remainder
    for (; i < n; i++) {
        float diff = a[i] - b[i];
        result += diff * diff;
    }

    return result;
}
```

**Go Binding:** `pkg/warp/distance/simd_amd64.go`

``` go
//go:build amd64

package distance

/*
# cgo CFLAGS: -mavx2 -mfma
# include "dist_avx2.c"
*/
import "C"
import "unsafe"

func euclideanAVX2(a, b []float32) float32 {
    return float32(C.euclidean_avx2(
        (*C.float)(unsafe.Pointer(&a[0])),
        (*C.float)(unsafe.Pointer(&b[0])),
        C.int(len(a)),
    ))
}
```

**Expected:** 4× speedup on AVX2, 8× on AVX-512

------------------------------------------------------------------------

# # ✅ Testing Checklist

# ## Unit Tests

``` bash
# Test specific optimization
go test -v -run=TestAVQPooling ./pkg/warp/

# Test with race detector
go test -race -v ./pkg/warp/

# Memory profile
go test -run=TestAVQUpdate -memprofile=mem.prof ./pkg/warp/
go tool pprof -alloc_space mem.prof
```

# ## Benchmarks

``` bash
# Baseline (before change)
go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x ./tests/ > baseline.txt

# After optimization
go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x ./tests/ > optimized.txt

# Compare
benchstat baseline.txt optimized.txt
```

# ## Recall Validation

``` bash
# Ensure Recall doesn't degrade
go test -v -run=TestWarpRecallImprovement ./tests/

# Full SIFT1M validation
go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x -timeout=2h ./tests/
```

------------------------------------------------------------------------

# # 📊 Metrics to Track

# ## Per Optimization

  Metric           Tool                  Threshold
  ---------------- --------------------- ------------------------
  **QPS Change**   `benchstat`           ≥-5% (no regression)
  **Recall@10**    SIFT1M ground truth   ≥-1% (max degradation)
  **Memory**       `-memprofile`         Track allocations
  **Build Time**   CI logs               Track duration

# ## Example Output

    name                           old time/op    new time/op    delta
    WarpSIFT1M_Baseline-12         134µs ± 2%     39µs ± 1%    -70.90%

    name                           old alloc/op   new alloc/op   delta
    WarpSIFT1M_Baseline-12         2.45kB ± 0%    0.12kB ± 0%   -95.10%

    name                           old allocs/op  new allocs/op  delta
    WarpSIFT1M_Baseline-12          24.0 ± 0%       1.0 ± 0%    -95.83%

------------------------------------------------------------------------

# # 🐛 Common Pitfalls

# ## 1. Pool Lifecycle

❌ **Wrong:**

``` go
buf := getVectorBuffer(dims)
// Forget defer → leak
doWork(buf)
```

✅ **Correct:**

``` go
buf := getVectorBuffer(dims)
defer putVectorBuffer(buf)
doWork(buf)
```

# ## 2. SIMD Alignment

❌ **Wrong:**

``` go
// Unaligned data → segfault
var a [127]float32
euclideanAVX2(a[:], b)
```

✅ **Correct:**

``` go
// Ensure 32-byte alignment or handle remainder
// AVX2 handles unaligned with _mm256_loadu_ps
```

# ## 3. Race Conditions

❌ **Wrong:**

``` go
// Shared state without lock
func (s *Store) Query(q []float32) {
    s.lastCandidates = len(candidates) // ❌ Data race
}
```

✅ **Correct:**

``` go
func (s *Store) Query(q []float32) {
    s.candMu.Lock()
    s.lastCandidates = len(candidates)
    s.candMu.Unlock()
}
```

------------------------------------------------------------------------

# # 📝 PR Template

``` markdown
# # Optimization: [Short Description]

**Phase:** [1/2/3/4/5]
**Estimated Impact:** [e.g., +4× QPS, -30% memory]
**Files Changed:** [list]

# ## Changes

- [Bullet list of specific changes]

# ## Benchmarks

\`\`\`
[Output of benchstat]
\`\`\`

# ## Validation

- [ ] Unit tests pass
- [ ] Recall@10 ≥ baseline
- [ ] QPS improvement confirmed
- [ ] Memory profile checked
- [ ] Documentation updated

# ## References

- Optimization Plan: [link to section]
- AGENTS.md: Followed guidelines ✅
```

------------------------------------------------------------------------

# # 🔗 Quick Navigation

-   **Full Plan:**
    [Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)
-   **Summary:**
    [Optimization_Roadmap_Summary.md](./Optimization_Roadmap_Summary.md)
-   **AGENTS.md:** [../../AGENTS.md](../../../AGENTS.md)
-   **Benchmark Plan:**
    [Official_Benchmark_Implementation_Plan.md](./Official_Benchmark_Implementation_Plan.md)

------------------------------------------------------------------------

**Last Updated:** 2025-10-03 **Maintainer:** Core Team **Questions?**
Check full plan or create GitHub issue
