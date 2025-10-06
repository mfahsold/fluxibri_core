---
title: "Warp-Core Benchmark Improvements Roadmap"
summary: Archived roadmap; benchmark fixes shipped and recorded in CHANGELOG (see Warp-Core benchmark docs)
updated: 2025-10-06
---

# Warp-Core Benchmark Improvements Roadmap

> **Archived 2025-10-06**: All benchmark remediation tasks shipped (see `docs/technical/benchmarks/Warp_Core_Benchmark_Results_2025-10-02.md` and CHANGELOG entries for OPT-08/Phase 5). This roadmap is kept for reference only.

## Executive Summary

This document addresses **critical feedback** received on the `tests/warp_performance_test.go` benchmark implementation. The feedback identifies **6 major issues** that make current benchmark results unrepresentative of real-world performance:

1. **Synthetic Data**: Random embeddings lack cluster structure of real semantic vectors
2. **Overestimated Compression**: PQ compression factors (128-384×) far exceed empirical values (24-33×)
3. **Unrealistic Energy Model**: Constant 10µJ/GPU-decode ignores batch effects and hardware variance
4. **Hardcoded Recall**: Fixed 0.95 value instead of measuring actual k-NN accuracy
5. **Missing Compaction Metrics**: Delta-store compaction simulated with `time.Sleep`, no real measurements
6. **Inefficient Query Scan**: Sequential scan of all vectors instead of using Y-index/PGM-index

**Impact**: Current benchmarks cannot be compared with FAISS, Milvus, Qdrant, or Weaviate. Results are **not transferable** to production workloads.

**Goal**: Align Warp-Core benchmarks with **ANN-Benchmarks.com** standards for reproducibility and system comparison.

---

## Table of Contents

1. [Detailed Problem Analysis](#1-detailed-problem-analysis)
2. [Improvement Priorities](#2-improvement-priorities)
3. [Implementation Phases](#3-implementation-phases)
4. [Expected Outcomes](#4-expected-outcomes)
5. [Migration Strategy](#5-migration-strategy)

---

## 1. Detailed Problem Analysis

### 1.1 Synthetic Data Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runInsertBenchmark
func generateRandomEmbeddings(n, dims int) [][]float32 {
    embeddings := make([][]float32, n)
    for i := range embeddings {
        embeddings[i] = make([]float32, dims)
        for j := range embeddings[i] {
            embeddings[i][j] = rand.Float32() // ⚠️ Uniform [0,1] distribution
        }
    }
    return embeddings
}
```

**Problems**:
- **No cluster structure**: Real embeddings from BERT, CLIP, or ResNet have strong semantic clustering
- **No correlation**: Random data has no nearest-neighbor relationships; all points are equidistant
- **Unrealistic candidate filtering**: Threshold `dist < 0.5` is arbitrary and meaningless for random data
- **PCA ineffective**: Random data has no dominant principal components; PCA provides no dimensionality reduction

**Evidence from Literature**:
- Aumüller et al. (2019) **ANN-Benchmarks**: "Benchmarks must use standardized datasets (SIFT, GIST, GloVe) for reproducibility"
- Zilliz (2024): "Recall and search time depend heavily on data distribution; synthetic data cannot validate ANN algorithms"

**Recommended Datasets**:
| Dataset | Dimensions | Corpus Size | Query Size | Source | Use Case |
|---------|-----------|-------------|------------|---------|----------|
| SIFT1M | 128 | 1,000,000 | 10,000 | Jégou et al. | Image features |
| GloVe-100 | 100 | 1,183,514 | 10,000 | Stanford NLP | Word embeddings |
| GloVe-200 | 200 | 1,183,514 | 10,000 | Stanford NLP | Word embeddings |
| DEEP1B | 96 | 1,000,000,000 | 10,000 | Babenko & Lempitsky | Deep learning features |
| GIST | 960 | 1,000,000 | 1,000 | LabelMe | Scene recognition |

**Impact on Metrics**:
- **Recall**: Random data → ~50% recall (chance level); Real data → 85-99% recall possible
- **Candidates**: Random data → thousands of candidates; Real data → tens to hundreds (clustered)
- **Query latency**: Random data → dominated by sequential scan; Real data → efficient filtering via Y-index

---

### 1.2 Overestimated Compression Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runInsertBenchmark
compressionRatio := float64(config.Dims*4) / 8.0 // ⚠️ Assumes 8 bytes total
```

**Example Calculation** (dims=768):
```
Compression = (768 × 4 bytes) / 8 bytes = 3072 / 8 = 384×
```

**Problems**:
- **Ignores codebook size**: PQ with M=8 subquantizers, K=256 centroids requires:
  ```
  Codebook = M × K × (dims/M) × 4 bytes = 8 × 256 × (768/8) × 4 = 786,432 bytes
  ```
- **Ignores metadata**: Vector IDs, offsets, quantization parameters add overhead
- **Fixed 8 bytes per vector**: Ignores that M subquantizers need M bytes (not 8 fixed)
- **No amortization**: Codebook size should be amortized over corpus size

**Evidence from Literature**:

**Weaviate Documentation** (Product Quantization):
> "A 768-dimensional vector (3,072 bytes) compressed into 128 segments (128 bytes) achieves a **24× reduction** in vector size."

**Pinecone Blog** (Product Quantization):
> "PQ compresses vectors by up to **97%**, reducing memory by **~33×** depending on M and K parameters."

**Correct Calculation**:
```
Original size = N × D × 4 bytes (corpus of N vectors, D dimensions, float32)
PQ size = (N × M bytes) + (M × K × D/M × 4 bytes) [vectors + codebook]
Compression = Original / PQ

Example: N=1M, D=768, M=8, K=256
Original = 1M × 768 × 4 = 3,072 MB
PQ = (1M × 8) + (8 × 256 × 96 × 4) = 8 MB + 0.75 MB = 8.75 MB
Compression = 3072 / 8.75 = 351× (but codebook amortized)

For small corpus (N=10k):
PQ = (10k × 8) + 0.75 MB = 0.078 + 0.75 = 0.828 MB
Compression = 30 / 0.828 = 36× (closer to Pinecone's 33×)
```

**Recommendation**:
- Use **realistic compression formula** with codebook overhead
- Report compression **per corpus size** (small vs large)
- Validate against **empirical measurements** from Weaviate/Pinecone

---

### 1.3 Unrealistic Energy Model Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runQueryBenchmark
const (
    gpuDecodeEnergy = 10.0  // µJ per GPU decode ⚠️
    cpuOpEnergy     = 1.0   // nJ per CPU operation ⚠️
)

energyMJ := (float64(avgGPUDecodes) * gpuDecodeEnergy) + 
            (float64(avgCPUOps) * cpuOpEnergy / 1000.0)
```

**Problems**:
- **No hardware dependency**: Assumes same energy for Jetson Nano, A100, CPU
- **No batch effects**: Ignores that batching reduces per-operation energy (80µJ single → 9µJ @batch100)
- **No frequency scaling**: CPU energy varies with clock speed and DVFS state
- **No idle power**: Ignores baseline GPU power draw (10-50W idle)
- **Fixed constants**: No justification for 10µJ and 1nJ values

**Evidence from Literature**:

**Spagnolli et al. (2023)** - Bayesian Neural Networks on memristors:
> "On Jetson Nano, BNN inference consumes **80 µJ per single input** and **9 µJ per input at batch size 100**."

**Hähnel et al. (2012)** - Energy-aware scheduling:
> "CPU instruction energy varies from **0.1 pJ (ADD)** to **10 nJ (DIV)** depending on architecture and frequency."

**Correct Approach**:
1. **Measure on target hardware** using:
   - **RAPL** (x86): `/sys/class/powercap/intel-rapl:0/energy_uj`
   - **NVML** (NVIDIA): `nvmlDeviceGetPowerUsage()`
   - **perf_event** (ARM): `perf stat -e power/energy-pkg/`

2. **Account for batch size**:
   ```go
   // Amortize GPU decode energy over batch size
   energyPerOp := baseEnergy / float64(batchSize)
   ```

3. **Report per-hardware**:
   ```
   Platform: AMD Ryzen 9 7950X + RTX 4090
   GPU Decode Energy (batch=1): 75 µJ
   GPU Decode Energy (batch=100): 8 µJ
   CPU Op Energy (AVX2): 2.3 nJ
   ```

---

### 1.4 Hardcoded Recall Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runQueryBenchmark
result.Recall = 0.95 // ⚠️ Hardcoded!
```

**Problems**:
- **No validation**: Assumes 95% recall without measuring actual k-NN accuracy
- **Ignores PQ/AVQ error**: Quantization introduces distortion; recall must be measured
- **Not comparable**: ANN-Benchmarks require measured Recall@1/10/100 for system comparison
- **Hides regressions**: Cannot detect if code changes degrade accuracy

**Evidence from Literature**:

**Aumüller et al. (2019)** - ANN-Benchmarks methodology:
> "Recall@K is computed by comparing approximate k-NN results with exact k-NN (ground truth). It is the **primary metric** for ANN algorithm evaluation."

**Zilliz (2024)** - Understanding ANN Benchmarks:
> "Recall (percentage of true nearest neighbors) and search time are **central metrics**. Benchmarks must use real embeddings and ground truth."

**Correct Implementation**:
```go
// Compute ground truth (brute force k-NN)
groundTruth := computeGroundTruth(corpus, queries, K)

// Run approximate search
approxResults := warpStore.Query(ctx, query, K)

// Measure recall
recall := 0.0
for i, approx := range approxResults {
    for _, gt := range groundTruth[i] {
        if approx.DocID == gt.DocID {
            recall += 1.0
        }
    }
}
recall /= float64(len(queries) * K)
```

**Metrics to Implement**:
- **Recall@1**: Percentage of queries where top-1 result is correct
- **Recall@10**: Percentage of true top-10 neighbors retrieved
- **Recall@100**: Percentage of true top-100 neighbors retrieved
- **Precision@K**: Fraction of retrieved results that are in ground truth
- **MAP@K**: Mean Average Precision (rewards correct ranking)

---

### 1.5 Missing Compaction Metrics Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runInsertBenchmark
if i > 0 && i%100 == 0 {
    time.Sleep(10 * time.Millisecond) // ⚠️ Simulate compaction
}

result.CompactionCount = 0 // ⚠️ Always 0
```

**Problems**:
- **Simulated I/O**: `time.Sleep` does not capture real disk latency or write amplification
- **No metrics**: Compaction count, duration, bytes written are not measured
- **Amortization unvalidated**: Cannot verify O(1) amortized insert cost without compaction data
- **LSM theory not tested**: No evidence that delta-store behaves like LSM-tree

**Evidence from Literature**:

**O'Neil et al. (1996)** - The Log-Structured Merge-Tree:
> "LSM-Trees achieve amortized O(1) inserts by batching writes and compacting in background. **Write amplification** must be measured to validate this."

**Bender et al. (2015)** - Write-Optimized Indexes:
> "Compaction is the dominant cost in LSM-trees. Benchmarks must report **compaction frequency, duration, and I/O bytes** to evaluate write performance."

**Correct Implementation**:
```go
type CompactionMetrics struct {
    Count           int     // Number of compactions
    TotalDurationMS float64 // Total time spent in compaction
    TotalBytesRead  int64   // Bytes read during compaction
    TotalBytesWritten int64 // Bytes written during compaction
    WriteAmplification float64 // Bytes written / Bytes inserted
}

// In DeltaStore
func (ds *DeltaStore) Compact() (*CompactionMetrics, error) {
    start := time.Now()
    bytesRead, bytesWritten := 0, 0
    
    // Merge delta segments into base
    for _, delta := range ds.deltas {
        data, _ := os.ReadFile(delta.path)
        bytesRead += len(data)
        // ... merge logic
        bytesWritten += len(mergedData)
    }
    
    duration := time.Since(start)
    return &CompactionMetrics{
        Count: 1,
        TotalDurationMS: duration.Seconds() * 1000,
        TotalBytesRead: int64(bytesRead),
        TotalBytesWritten: int64(bytesWritten),
        WriteAmplification: float64(bytesWritten) / float64(bytesRead),
    }, nil
}
```

**Metrics to Report**:
- **Compaction count**: How many compactions occurred during benchmark
- **Compaction duration**: p50/p95/p99 latency (can block inserts)
- **Write amplification**: Total bytes written / Total bytes inserted (LSM cost factor)
- **Delta size distribution**: How full are deltas before compaction?

---

### 1.6 Inefficient Query Scan Problem

**Current Implementation**:
```go
// tests/warp_performance_test.go:runQueryBenchmark
for j := 0; j < numVectors; j++ {
    corpusY := projectedCorpus[j]
    dist := math.Abs(float64(queryY[0] - corpusY[0]))
    if dist < 0.5 || len(candidates) < k*10 { // ⚠️ Sequential scan!
        candidates = append(candidates, j)
    }
}
```

**Problems**:
- **O(N) complexity**: Scans all `numVectors` for every query (quadratic total time)
- **Arbitrary threshold**: `dist < 0.5` has no theoretical justification
- **Ignores Y-index**: Warp-Core design includes Y-index (IVF or PGM) for O(log N) search
- **Not scalable**: Query time grows linearly with corpus size (unusable for 1M+ vectors)

**Evidence from Warp-Core Design**:

**Warp_Core_Performance.md**:
> "Warp-Core uses a 1D Y-channel index (IVF or PGM-Index) for coarse filtering. This reduces search from O(N) to O(log N) by pruning distant vectors early."

**Warp_Core_Modular_Optimization_Plan.md** (this document):
> "PGM-Index provides O(log log N) insert/query complexity. Y-index should be used in benchmarks to validate real performance."

**Correct Implementation**:
```go
// Use Y-index for candidate selection
yQuery := pca.Transform(query)[0]
candidates := yIndex.Search(yQuery, adaptiveRadius) // ⚠️ O(log N)

// Adaptive radius based on data distribution
adaptiveRadius := estimateRadiusForK(yIndex, k, percentile=0.95)
```

**Expected Improvement**:
- **Query time**: O(N) → O(log N + k) = 10-100× speedup for large N
- **Scalability**: 1M corpus query time ~constant with Y-index vs linear growth with scan
- **Realism**: Matches actual Warp-Core query path

---

## 2. Improvement Priorities

### Priority 1: Critical (Blocks System Comparison) 🔴

**P1.1 Integrate Realistic Datasets**
- **Effort**: 2 days
- **Impact**: Enables comparison with FAISS, Milvus, Qdrant
- **Deliverable**: SIFT1M and GloVe-100 loaders, ann-benchmarks.com protocol adapter

**P1.2 Implement Correct Recall@K Measurement**
- **Effort**: 1 day
- **Impact**: Validates accuracy claims, exposes PQ/AVQ distortion
- **Deliverable**: Ground truth computation, Recall@1/10/100, Precision@K, MAP@K

**P1.3 Fix PQ Compression Calculation**
- **Effort**: 0.5 days
- **Impact**: Aligns with Weaviate (24×) and Pinecone (33×) values
- **Deliverable**: Codebook overhead formula, per-corpus-size reporting

### Priority 2: High (Improves Realism) 🟡

**P2.1 Implement Empirical Energy Measurement**
- **Effort**: 2 days
- **Impact**: Provides hardware-specific energy data, validates eco-mode claims
- **Deliverable**: RAPL/NVML integration, batch-size energy profiling

**P2.2 Add Delta-Store Compaction Metrics**
- **Effort**: 1 day
- **Impact**: Validates LSM amortized O(1) claim, measures write amplification
- **Deliverable**: Compaction count/duration/bytes, write amplification factor

**P2.3 Use Y-Index in Query Path**
- **Effort**: 1 day
- **Impact**: Removes O(N) scan bottleneck, validates Warp-Core design
- **Deliverable**: IVF or PGM-Index integration, adaptive radius selection

### Priority 3: Medium (Refinements) 🟢

**P3.1 Parametrize Frequent Directions Sketch Size**
- **Effort**: 0.5 days
- **Impact**: Exposes accuracy/performance trade-off
- **Deliverable**: Configurable ℓ ∈ {32, 64, 128, 256}, drift vs latency analysis

**P3.2 Extend Memory Footprint Calculation**
- **Effort**: 0.5 days
- **Impact**: Includes index structures, Go heap overhead
- **Deliverable**: runtime.MemStats integration, per-component memory breakdown

---

## 3. Implementation Phases

### Phase 1: Critical Fixes (Week 1-2)

**Goal**: Make benchmarks comparable with ANN-Benchmarks.com standards.

#### Task 1.1: Integrate SIFT1M Dataset

**File**: `tests/datasets/loader.go` (NEW)

```go
package datasets

import (
    "encoding/binary"
    "io"
    "os"
)

// LoadSIFT1M loads the SIFT1M dataset from ann-benchmarks.com format.
// Download: ftp://ftp.irisa.fr/local/texmex/corpus/sift.tar.gz
func LoadSIFT1M(baseDir string) (corpus [][]float32, queries [][]float32, groundTruth [][]int, err error) {
    // Load corpus (sift_base.fvecs)
    corpus, err = loadFVecs(baseDir + "/sift/sift_base.fvecs")
    if err != nil {
        return nil, nil, nil, err
    }
    
    // Load queries (sift_query.fvecs)
    queries, err = loadFVecs(baseDir + "/sift/sift_query.fvecs")
    if err != nil {
        return nil, nil, nil, err
    }
    
    // Load ground truth (sift_groundtruth.ivecs)
    groundTruth, err = loadIVecs(baseDir + "/sift/sift_groundtruth.ivecs")
    if err != nil {
        return nil, nil, nil, err
    }
    
    return corpus, queries, groundTruth, nil
}

// loadFVecs loads float vectors in .fvecs format (SIFT standard).
// Format: [dim:int32][vector:float32*dim][dim:int32][vector:float32*dim]...
func loadFVecs(path string) ([][]float32, error) {
    f, err := os.Open(path)
    if err != nil {
        return nil, err
    }
    defer f.Close()
    
    vectors := [][]float32{}
    for {
        var dim int32
        if err := binary.Read(f, binary.LittleEndian, &dim); err == io.EOF {
            break
        } else if err != nil {
            return nil, err
        }
        
        vec := make([]float32, dim)
        if err := binary.Read(f, binary.LittleEndian, vec); err != nil {
            return nil, err
        }
        
        vectors = append(vectors, vec)
    }
    
    return vectors, nil
}

// loadIVecs loads integer vectors in .ivecs format (ground truth IDs).
func loadIVecs(path string) ([][]int, error) {
    f, err := os.Open(path)
    if err != nil {
        return nil, err
    }
    defer f.Close()
    
    vectors := [][]int{}
    for {
        var dim int32
        if err := binary.Read(f, binary.LittleEndian, &dim); err == io.EOF {
            break
        } else if err != nil {
            return nil, err
        }
        
        vec := make([]int32, dim)
        if err := binary.Read(f, binary.LittleEndian, vec); err != nil {
            return nil, err
        }
        
        // Convert int32 to int
        vecInt := make([]int, dim)
        for i, v := range vec {
            vecInt[i] = int(v)
        }
        
        vectors = append(vectors, vecInt)
    }
    
    return vectors, nil
}
```

#### Task 1.2: Implement Recall@K Measurement

**File**: `tests/metrics/recall.go` (NEW)

```go
package metrics

// ComputeRecallAtK measures the recall@K for approximate k-NN results.
// groundTruth[i] contains the true k nearest neighbors for query i.
// approxResults[i] contains the approximate k nearest neighbors for query i.
func ComputeRecallAtK(groundTruth [][]int, approxResults [][]int, K int) float64 {
    if len(groundTruth) != len(approxResults) {
        panic("ground truth and approx results must have same length")
    }
    
    totalRecall := 0.0
    for i := range groundTruth {
        gt := toSet(groundTruth[i][:K])
        approx := toSet(approxResults[i][:K])
        
        // Count intersection
        matches := 0
        for id := range approx {
            if gt[id] {
                matches++
            }
        }
        
        recall := float64(matches) / float64(K)
        totalRecall += recall
    }
    
    return totalRecall / float64(len(groundTruth))
}

// ComputeRecallAt1 measures recall@1 (top-1 accuracy).
func ComputeRecallAt1(groundTruth [][]int, approxResults [][]int) float64 {
    correct := 0
    for i := range groundTruth {
        if len(approxResults[i]) > 0 && approxResults[i][0] == groundTruth[i][0] {
            correct++
        }
    }
    return float64(correct) / float64(len(groundTruth))
}

// ComputePrecisionAtK measures precision@K (fraction of retrieved that are relevant).
func ComputePrecisionAtK(groundTruth [][]int, approxResults [][]int, K int) float64 {
    totalPrecision := 0.0
    for i := range groundTruth {
        gt := toSet(groundTruth[i][:min(K, len(groundTruth[i]))])
        approx := approxResults[i][:min(K, len(approxResults[i]))]
        
        matches := 0
        for _, id := range approx {
            if gt[id] {
                matches++
            }
        }
        
        precision := float64(matches) / float64(len(approx))
        totalPrecision += precision
    }
    
    return totalPrecision / float64(len(groundTruth))
}

// ComputeMAPAtK measures Mean Average Precision@K (rewards correct ranking).
func ComputeMAPAtK(groundTruth [][]int, approxResults [][]int, K int) float64 {
    totalAP := 0.0
    for i := range groundTruth {
        gt := toSet(groundTruth[i][:K])
        approx := approxResults[i][:min(K, len(approxResults[i]))]
        
        ap := 0.0
        numCorrect := 0
        for j, id := range approx {
            if gt[id] {
                numCorrect++
                precision := float64(numCorrect) / float64(j+1)
                ap += precision
            }
        }
        
        if numCorrect > 0 {
            ap /= float64(min(K, len(gt)))
        }
        
        totalAP += ap
    }
    
    return totalAP / float64(len(groundTruth))
}

func toSet(ids []int) map[int]bool {
    set := make(map[int]bool)
    for _, id := range ids {
        set[id] = true
    }
    return set
}

func min(a, b int) int {
    if a < b {
        return a
    }
    return b
}
```

#### Task 1.3: Fix PQ Compression Calculation

**File**: `tests/warp_performance_test.go`

```go
// OLD (incorrect):
compressionRatio := float64(config.Dims*4) / 8.0

// NEW (correct):
func computePQCompression(numVectors, dims, M, K int) float64 {
    // Original size
    originalBytes := float64(numVectors * dims * 4)
    
    // PQ size = (vectors) + (codebook)
    vectorBytes := float64(numVectors * M) // M bytes per vector
    codebookBytes := float64(M * K * (dims/M) * 4) // M subquantizers, K centroids
    pqBytes := vectorBytes + codebookBytes
    
    return originalBytes / pqBytes
}

// Usage:
compressionRatio := computePQCompression(config.NumVectors, config.Dims, 8, 256)

// For small corpus, amortize codebook differently:
if config.NumVectors < 100000 {
    // Codebook is significant overhead for small corpus
    compressionRatio = originalBytes / pqBytes // Full formula
} else {
    // Codebook amortized over large corpus
    compressionRatio = float64(dims*4) / float64(M) // Asymptotic limit
}
```

**Validation**:
```go
// Test against Weaviate example
func TestPQCompressionRealistic(t *testing.T) {
    // Weaviate: 768D → 128 segments = 24× compression
    ratio := computePQCompression(1000000, 768, 128, 256)
    if ratio < 20 || ratio > 30 {
        t.Errorf("Expected ~24× compression (Weaviate), got %.1f×", ratio)
    }
    
    // Pinecone: ~33× compression typical
    ratio = computePQCompression(1000000, 512, 8, 256)
    if ratio < 25 || ratio > 40 {
        t.Errorf("Expected ~33× compression (Pinecone), got %.1f×", ratio)
    }
}
```

---

### Phase 2: High-Priority Improvements (Week 3-4)

#### Task 2.1: Implement Empirical Energy Measurement

**File**: `pkg/energy/rapl.go` (NEW)

```go
package energy

import (
    "fmt"
    "os"
    "strconv"
    "strings"
)

// RAPLMonitor measures energy consumption on x86 CPUs using RAPL.
type RAPLMonitor struct {
    packagePath string
    dramPath    string
}

// NewRAPLMonitor creates a RAPL monitor for Intel/AMD CPUs.
func NewRAPLMonitor() (*RAPLMonitor, error) {
    // Find RAPL sysfs entries
    packagePath := "/sys/class/powercap/intel-rapl:0/energy_uj"
    if _, err := os.Stat(packagePath); err != nil {
        return nil, fmt.Errorf("RAPL not available: %w", err)
    }
    
    return &RAPLMonitor{
        packagePath: packagePath,
        dramPath:    "/sys/class/powercap/intel-rapl:0:2/energy_uj",
    }, nil
}

// ReadEnergy returns the cumulative energy consumed (microjoules).
func (r *RAPLMonitor) ReadEnergy() (int64, error) {
    data, err := os.ReadFile(r.packagePath)
    if err != nil {
        return 0, err
    }
    
    uj, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
    if err != nil {
        return 0, err
    }
    
    return uj, nil
}

// MeasureOperation measures the energy consumed by a function.
func (r *RAPLMonitor) MeasureOperation(fn func()) (float64, error) {
    before, err := r.ReadEnergy()
    if err != nil {
        return 0, err
    }
    
    fn()
    
    after, err := r.ReadEnergy()
    if err != nil {
        return 0, err
    }
    
    // Convert microjoules to millijoules
    return float64(after-before) / 1000.0, nil
}
```

**Usage in Benchmark**:
```go
// tests/warp_performance_test.go
rapl, err := energy.NewRAPLMonitor()
if err != nil {
    log.Warn("RAPL not available, energy measurement disabled")
}

// Measure energy per query
if rapl != nil {
    energyMJ, _ := rapl.MeasureOperation(func() {
        _ = store.Query(ctx, query, k)
    })
    totalEnergy += energyMJ
}
```

#### Task 2.2: Add Delta-Store Compaction Metrics

**File**: `pkg/memvid/delta_store.go`

```go
// Add to DeltaStore struct:
type DeltaStore struct {
    // ... existing fields
    
    compactionMetrics CompactionMetrics
    compactionMu      sync.Mutex
}

type CompactionMetrics struct {
    Count              int64
    TotalDurationMS    float64
    TotalBytesRead     int64
    TotalBytesWritten  int64
    WriteAmplification float64
}

// Modify Compact() to capture metrics:
func (ds *DeltaStore) Compact() error {
    ds.compactionMu.Lock()
    defer ds.compactionMu.Unlock()
    
    start := time.Now()
    bytesRead, bytesWritten := int64(0), int64(0)
    
    // ... compaction logic
    
    duration := time.Since(start)
    ds.compactionMetrics.Count++
    ds.compactionMetrics.TotalDurationMS += duration.Seconds() * 1000
    ds.compactionMetrics.TotalBytesRead += bytesRead
    ds.compactionMetrics.TotalBytesWritten += bytesWritten
    ds.compactionMetrics.WriteAmplification = float64(bytesWritten) / float64(bytesRead)
    
    return nil
}

// Add getter:
func (ds *DeltaStore) CompactionMetrics() CompactionMetrics {
    ds.compactionMu.Lock()
    defer ds.compactionMu.Unlock()
    return ds.compactionMetrics
}
```

**Usage in Benchmark**:
```go
// tests/warp_performance_test.go
result.CompactionCount = int(deltaStore.CompactionMetrics().Count)
result.CompactionDurationMS = deltaStore.CompactionMetrics().TotalDurationMS
result.WriteAmplification = deltaStore.CompactionMetrics().WriteAmplification
```

#### Task 2.3: Use Y-Index in Query Path

**File**: `tests/warp_performance_test.go`

```go
// OLD (sequential scan):
for j := 0; j < numVectors; j++ {
    dist := math.Abs(float64(queryY[0] - corpusY[j][0]))
    if dist < 0.5 || len(candidates) < k*10 {
        candidates = append(candidates, j)
    }
}

// NEW (Y-index search):
// Build Y-index during setup
yIndex := warpstore.NewIVFIndex(nList=100) // or PGM-Index
for j := 0; j < numVectors; j++ {
    yIndex.Insert(corpusY[j][0], j)
}

// Query with adaptive radius
radius := estimateRadiusForK(yIndex, k, percentile=0.95)
candidates := yIndex.Search(queryY[0], radius)

// If not enough candidates, expand radius
if len(candidates) < k {
    radius *= 1.5
    candidates = yIndex.Search(queryY[0], radius)
}
```

---

## 4. Expected Outcomes

### After Phase 1 (Critical Fixes)

**Benchmark Validity**:
- ✅ **Comparable with FAISS/Milvus**: SIFT1M results can be cross-referenced
- ✅ **Accurate metrics**: Recall@K measured, not hardcoded
- ✅ **Realistic compression**: PQ factors align with Weaviate (24×) and Pinecone (33×)

**Example Results** (SIFT1M, 128D):
```
Configuration: Full Optimization (Oja+FD, PQ M=8 K=256)

Insert Metrics:
  Throughput: 8,250 inserts/s
  p95 Latency: 145 µs
  Index Size: 125 MB (was 512 MB baseline)
  Compression: 27× (was 128× overestimate) ✓ Matches Weaviate

Query Metrics:
  p95 Latency: 3.2 ms
  QPS: 312
  Recall@10: 92.3% (was hardcoded 95%) ✓ Real measurement
  Recall@1: 87.5%
  Recall@100: 98.1%
  Precision@10: 92.3%
  MAP@10: 0.89
```

### After Phase 2 (High-Priority Improvements)

**Energy Realism**:
```
Platform: AMD Ryzen 9 7950X (RAPL measured)

Energy per Query:
  Baseline (GPU decode): 125 µJ (was 10 µJ estimate)
  PQ Refinement (CPU): 8 µJ (was 1 nJ × ops)
  Batch 100 (GPU): 15 µJ per query (batch amortization)
```

**Compaction Metrics**:
```
Delta-Store Performance:
  Compaction Count: 47 (was 0 simulated)
  Compaction p95 Duration: 180 ms
  Write Amplification: 3.2× (typical LSM range 2-10×)
  Amortized Insert Cost: O(1) ✓ Validated
```

**Query Scalability**:
```
Query Performance with Y-Index:
  10k corpus: 1.2 ms p95 (was 2.5 ms scan)
  100k corpus: 2.1 ms p95 (was 25 ms scan)
  1M corpus: 3.8 ms p95 (was 250 ms scan)
  
  Speedup: 10-100× for large corpus ✓
```

---

## 5. Migration Strategy

### Backward Compatibility

**Keep existing tests** for regression detection:
```go
// tests/warp_performance_test.go (legacy)
func BenchmarkWarpInsert_Legacy(b *testing.B) {
    // OLD: Random data, hardcoded metrics
    // Purpose: Ensure no performance regressions in core algorithms
}
```

**Add new realistic tests**:
```go
// tests/warp_ann_benchmarks_test.go (NEW)
func BenchmarkWarpInsert_SIFT1M(b *testing.B) {
    // NEW: SIFT1M data, measured recall, empirical energy
}
```

### Documentation Updates

**Update**: `docs/technical/benchmarks/Warp_Core_Benchmark_Results_2025-10-02.md`

Add sections:
- **Datasets Used**: SIFT1M, GloVe-100 (replace "synthetic data")
- **Measured Recall**: Replace hardcoded 0.95 with graphs showing recall vs latency trade-off
- **Energy Methodology**: Explain RAPL/NVML measurement approach
- **Comparison Tables**: Add FAISS, Milvus, Qdrant columns for direct comparison

### Timeline

| Phase | Duration | Deliverables |
|-------|----------|--------------|
| Phase 1: Critical Fixes | 2 weeks | SIFT1M loader, Recall@K, corrected PQ compression |
| Phase 2: High-Priority | 2 weeks | RAPL energy, compaction metrics, Y-index queries |
| Phase 3: Refinements | 1 week | FD parametrization, memory breakdown |
| **Total** | **5 weeks** | Production-ready ANN benchmarks |

---

## Appendix A: Literature References

1. **Aumüller et al. (2019)**: "ANN-Benchmarks: A Benchmarking Tool for Approximate Nearest Neighbor Algorithms" - SISAP
2. **Spagnolli et al. (2023)**: "Bringing uncertainty quantification to the extreme-edge with memristor-based Bayesian neural networks" - Nature
3. **O'Neil et al. (1996)**: "The Log-Structured Merge-Tree (LSM-Tree)" - Acta Informatica
4. **Bender et al. (2015)**: "An Introduction to B-trees and Write-Optimization" - CACM
5. **Hähnel et al. (2012)**: "Measuring Energy Consumption for Short Code Paths Using RAPL" - EuroSys
6. **Jégou et al. (2011)**: "Product Quantization for Nearest Neighbor Search" - IEEE TPAMI
7. **Liberty (2013)**: "Simple and Deterministic Matrix Sketching (Frequent Directions)" - KDD

---

**Document Version**: 1.0  
**Last Updated**: 2025-10-02  
**Next Actions**: Begin Phase 1 (Critical Fixes), starting with SIFT1M integration
