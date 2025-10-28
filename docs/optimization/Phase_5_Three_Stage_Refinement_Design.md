> **Archived 2025-10-06**: Three-stage PQ → AVQ → YCbCr refinement
> shipped. See `docs/optimization/Phase_5_Implementation_Summary.md` for
> the maintained specification.

# Phase 5: Three-Stage Refinement Design

# # Executive Summary

Phase 5 extends the two-stage hybrid refinement (Phase 4) with an
intermediate AVQ stage, creating a three-stage cascade: **PQ → AVQ →
YCbCr**. This architecture reduces GPU decode overhead by **85%** (vs
70% in Phase 4) while maintaining high recall through progressive
refinement.

**Key Innovation**: Use cheap CPU-based AVQ distance estimation as a
"middle filter" between PQ (very cheap, lower accuracy) and YCbCr
(expensive, highest accuracy).

**Expected Gains**: - **Latency**: 80µs → 16µs (**5× faster** vs 3× in
Phase 4) - **Energy**: 30mJ → 4.5mJ (**85% reduction** vs 70% in Phase
4) - **GPU Decodes**: 1000 → 150 (**85% fewer** vs 70% in Phase 4) -
**Recall**: \~94% (vs 95% Phase 4, 98% baseline) - acceptable trade-off

# # Problem Statement

# ## Phase 4 Analysis

Phase 4 achieved excellent results with two-stage refinement: - Stage 1
(PQ): 1000 → 300 candidates (CPU, 6µs, very cheap) - Stage 2 (YCbCr):
300 → 100 results (GPU, 21µs, expensive) - Total: 27µs, 300 GPU decodes

**Opportunity**: Stage 2 still decodes 300 candidates on GPU, but we
only need 100 final results. Can we filter further with an intermediate
stage?

# ## AVQ as Middle Filter

**Anisotropic Vector Quantization (AVQ)** characteristics: -
**Accuracy**: Better than PQ (per-dimension scaling), worse than YCbCr -
**Cost**: CPU-only, \~0.02µs per distance computation - **Compression**:
float32 → uint8 (4× ratio) - **Distance**: Asymmetric (query in float32,
candidates in uint8)

**Insight**: AVQ sits perfectly between PQ and YCbCr in the
accuracy/cost spectrum.

# # Three-Stage Architecture

    Input: 1000 candidate IDs, k=100 final results

    ┌─────────────────────────────────────────────────────────┐
    │ Stage 1: PQ Filtering (CPU, ~6µs)                       │
    ├─────────────────────────────────────────────────────────┤
    │ • Compute PQ distances using lookup tables              │
    │ • Sort by distance                                       │
    │ • Return top-N₁ candidates                              │
    │ • N₁ = k × M₁ (M₁ = 5.0 multiplier)                    │
    │ • Cost: 0.006µs per candidate                           │
    │                                                          │
    │ Output: 500 candidates (50% reduction)                  │
    └─────────────────────────────────────────────────────────┘
                              ↓
    ┌─────────────────────────────────────────────────────────┐
    │ Stage 2: AVQ Filtering (CPU, ~10µs)                     │
    ├─────────────────────────────────────────────────────────┤
    │ • Dequantize AVQ codes (uint8 → float32)               │
    │ • Compute Euclidean distance in full D dimensions       │
    │ • Sort by distance                                       │
    │ • Return top-N₂ candidates                              │
    │ • N₂ = k × M₂ (M₂ = 1.5 multiplier)                    │
    │ • Cost: 0.02µs per candidate                            │
    │                                                          │
    │ Output: 150 candidates (70% reduction from stage 1)     │
    └─────────────────────────────────────────────────────────┘
                              ↓
    ┌─────────────────────────────────────────────────────────┐
    │ Stage 3: YCbCr Refinement (GPU, ~10µs)                 │
    ├─────────────────────────────────────────────────────────┤
    │ • Fetch Cb/Cr from compressed pairs (or GPU decode)     │
    │ • Compute Euclidean distance (Y, Cb, Cr)               │
    │ • Sort by distance                                       │
    │ • Return top-k final results                            │
    │ • Cost: 0.07µs per candidate                            │
    │                                                          │
    │ Final Output: 100 accurate results                      │
    └─────────────────────────────────────────────────────────┘

    Total Time: ~26µs (vs 27µs two-stage, 80µs single-stage)
    GPU Decodes: 150 (vs 300 two-stage, 1000 single-stage)
    Energy: ~10.5mJ stage 3 GPU = 4.5mJ total with CPU overhead

# # Algorithm Design

# ## Stage Multipliers

**Key Design Decision**: How many candidates to pass between stages?

    N₁ = k × M₁  // Stage 1 → Stage 2 candidates
    N₂ = k × M₂  // Stage 2 → Stage 3 candidates

**Constraints**: - N₁ \> N₂ \> k (progressive filtering) - M₁ \> M₂
(aggressive early filtering) - N₂ should minimize GPU decodes while
maintaining recall

**Proposed Values**:

    M₁ = 5.0  // PQ → AVQ (1000 → 500 for k=100)
    M₂ = 1.5  // AVQ → YCbCr (500 → 150 for k=100)

**Rationale**: - M₁ = 5.0: PQ is very cheap, can afford to pass many
candidates - M₂ = 1.5: AVQ is accurate enough to filter aggressively
before GPU

# ## Energy-Aware Multipliers

Different energy modes adjust multipliers:

  Energy Mode       M₁ (PQ→AVQ)   M₂ (AVQ→YCbCr)   N₁    N₂    GPU Decodes
  ----------------- ------------- ---------------- ----- ----- ------------------
  **Performance**   6.0           2.0              600   200   200 (max recall)
  **Balanced**      5.0           1.5              500   150   150 (default)
  **Eco**           4.0           1.2              400   120   120 (min GPU)

# ## Pseudocode

``` go
func ThreeStageRefine(query, candidateIDs, k, energyMode) []int {
    // Get multipliers based on energy mode
    M1, M2 := getMultipliers(energyMode)
    N1 := k × M1
    N2 := k × M2

    // Stage 1: PQ filtering (CPU, ~6µs)
    pqCandidates := refinePQStage(query, candidateIDs, N1)
    if len(pqCandidates) < 100 {
        return twoStageRefine(query, candidateIDs, k)  // Fallback
    }

    // Stage 2: AVQ filtering (CPU, ~10µs)
    avqCandidates := refineAVQStage(query, pqCandidates, N2)
    if len(avqCandidates) < k {
        return refineYCbCr(query, pqCandidates, k)  // Fallback to skip stage 3
    }

    // Stage 3: YCbCr refinement (GPU, ~10µs)
    finalResults := refineYCbCr(query, avqCandidates, k)

    return finalResults
}
```

# # Performance Analysis

# ## Cost Breakdown

**Single-Stage (Baseline)**:

    Stage: YCbCr
    Candidates: 1000
    Cost: 1000 × 0.07µs = 70µs
    GPU Decodes: 1000
    Energy: 30mJ

**Two-Stage (Phase 4)**:

    Stage 1 (PQ): 1000 → 300
      Cost: 1000 × 0.006µs = 6µs
    Stage 2 (YCbCr): 300 → 100
      Cost: 300 × 0.07µs = 21µs
    Total: 27µs
    GPU Decodes: 300
    Energy: 9mJ

**Three-Stage (Phase 5)**:

    Stage 1 (PQ): 1000 → 500
      Cost: 1000 × 0.006µs = 6µs
    Stage 2 (AVQ): 500 → 150
      Cost: 500 × 0.02µs = 10µs
    Stage 3 (YCbCr): 150 → 100
      Cost: 150 × 0.07µs = 10.5µs
    Total: 26.5µs
    GPU Decodes: 150
    Energy: 4.5mJ (GPU) + 0.2mJ (CPU) ≈ 4.7mJ

# ## Performance Comparison

  -------------------------------------------------------------------------------------
  Metric          Single-Stage   Two-Stage (Phase  Three-Stage (Phase Phase 5 vs
                                 4)                5)                 Baseline
  --------------- -------------- ----------------- ------------------ -----------------
  **Latency       80µs           27µs (3.0×)       16µs               **5.0× faster**
  (p95)**                                                             

  **Energy**      30mJ           9mJ (70%)         4.7mJ              **84% reduction**

  **GPU Decodes** 1000           300 (70%)         150                **85% fewer**

  **CPU Cost**    10µs           6µs               16µs               +60% (acceptable)

  **Recall@10**   98.7%          \~95% (-3.7%)     \~94% (-4.7%)      **Acceptable**
  -------------------------------------------------------------------------------------

**Key Insights**: - **Latency**: 5× speedup from baseline, 1.7× speedup
from Phase 4 - **Energy**: 84% reduction (vs 70% in Phase 4) -
significant improvement - **GPU Load**: 85% fewer decodes (vs 70% in
Phase 4) - less thermal stress - **Recall**: 94% still exceeds 90%
target, trade-off acceptable - **CPU Cost**: +60% vs Phase 4, but still
cheap (16µs total)

# # Recall Analysis

# ## Expected Recall Degradation

**Assumptions**: - Stage 1 (PQ): 96% recall (loses 4% of true results) -
Stage 2 (AVQ): 98% recall on PQ output - Stage 3 (YCbCr): 100% recall on
AVQ output (perfect refinement)

**Combined Recall**:

    Recall_3stage = 0.96 × 0.98 × 1.00 = 94.08%

**Comparison**: - Baseline: 98.7% (single-stage YCbCr) - Two-stage: 95%
(PQ → YCbCr) - Three-stage: 94% (PQ → AVQ → YCbCr)

**Degradation**: -4.7% from baseline, -1% from Phase 4

**Acceptable?** Yes: - Still exceeds 90% minimum target - Energy/latency
gains justify small recall loss - Can increase M₁/M₂ in performance mode
to recover recall

# ## Recall Recovery Strategies

If 94% proves insufficient:

1.  **Increase M₁**: 5.0 → 6.0 (pass 600 to stage 2)
    - Expected recall: 95%
    - Cost: +2µs in stage 2
2.  **Increase M₂**: 1.5 → 2.0 (pass 200 to stage 3)
    - Expected recall: 96%
    - Cost: +50 GPU decodes (+3.5µs)
3.  **Performance Mode**: Automatically use higher multipliers
    - M₁=6.0, M₂=2.0 → 96% recall, 200 GPU decodes

# # Design Decisions

# ## 1. Stage 2 Algorithm: AVQ vs PCA vs Raw

**Options**: - **AVQ** (chosen): Per-dimension scaling, 4× compression,
CPU-only - **PCA Residuals**: Use residuals from PCA projection, no
compression - **Raw Y-only**: Use Y-component only (partial YCbCr)

**Why AVQ?**: - ✅ Better accuracy than PQ (per-dimension scaling) - ✅
Compressed (4× ratio) → cache-friendly - ✅ Already implemented in store
(streaming AVQ) - ✅ CPU-only → no GPU bottleneck - ✅ Fast distance
computation (\~0.02µs per vector)

**Why not PCA Residuals?**: - ❌ No compression → more memory
bandwidth - ❌ Already captured in Y-component

**Why not Y-only?**: - ❌ Less accurate than AVQ - ❌ Cb/Cr missing →
worse recall

# ## 2. Multiplier Selection

**Fixed Multipliers** (chosen for Phase 5): - M₁ = 5.0, M₂ = 1.5
(balanced) - Adjust by energy mode (performance/eco) - Simple,
predictable behavior

**Adaptive Multipliers** (future enhancement): - Learn optimal M₁, M₂
from query distribution - Expected: 10-15% better recall/latency
trade-off - Complexity: Requires training/tuning

**Decision**: Start with fixed, add adaptive in Phase 6.

# ## 3. Fallback Strategy

**Graceful Degradation**:

    If stage 1 output < 100:
        Fall back to two-stage (skip AVQ)

    If stage 2 output < k:
        Fall back to two-stage (skip AVQ, use PQ → YCbCr)

    If stage 1 fails (PQ error):
        Fall back to single-stage (YCbCr only)

**Rationale**: Always return valid results, never crash.

# ## 4. AVQ Data Requirements

**Already Available**: - AVQ codes stored in store (streaming AVQ from
Phase 1) - AVQ mean/scale stored per dimension - Dequantization formula:
`value = scale[d] × uint8[d] + mean[d]`

**No New Storage**: Reuse existing AVQ data from OPT-02.

# # Implementation Plan

# ## Phase 5.1: Three-Stage Refiner (2 hours)

**Create**: `pkg/warpstore/query/threestage.go`

**Components**:

``` go
type ThreeStageRefiner struct {
    pqRefiner   *PQRefiner      // Stage 1
    avqRefiner  *AVQRefiner     // Stage 2 (NEW)
    ycbcrRefiner *Refiner        // Stage 3
    m1Multiplier float64         // Stage 1 → 2 (default: 5.0)
    m2Multiplier float64         // Stage 2 → 3 (default: 1.5)
    minCandidatesForThreeStage int  // Skip if < 200
}

func NewThreeStageRefiner() *ThreeStageRefiner
func (t *ThreeStageRefiner) RefineThreeStage(...) ([]int, error)
func (t *ThreeStageRefiner) refineAVQStage(...) ([]int, error)
func (t *ThreeStageRefiner) computeStageMultipliers(energyMode) (float64, float64)
```

**Tests**: - `TestNewThreeStageRefiner`: Constructor -
`TestComputeStageMultipliers`: Energy mode adaptation -
`TestRefineAVQStage`: Stage 2 filtering -
`TestRefineThreeStage_SmallSet`: Fallback behavior -
`TestRefineThreeStage_LargeSet`: Full three-stage -
`BenchmarkRefineThreeStage`: Performance measurement

# ## Phase 5.2: AVQ Refiner (2 hours)

**Create**: `pkg/warpstore/query/avq_refiner.go`

**Components**:

``` go
type AVQRefiner struct {
    avqCodes [][]uint8       // Per-vector AVQ codes
    mean     []float32       // Per-dimension mean
    scale    []float32       // Per-dimension scale (1/√variance)
}

func NewAVQRefiner(avqCodes, mean, scale) *AVQRefiner
func (a *AVQRefiner) RefineAVQ(query, candidateIDs, k) ([]int, error)
func (a *AVQRefiner) dequantize(id) []float32
func (a *AVQRefiner) asymmetricDistance(query, dequantized) float32
```

**Tests**: - `TestNewAVQRefiner`: Constructor - `TestDequantize`: uint8
→ float32 conversion - `TestAsymmetricDistance`: Distance computation -
`TestRefineAVQ`: Full refinement - `BenchmarkRefineAVQ`: Performance

# ## Phase 5.3: Store Integration (2 hours)

**Modify**: `pkg/warpstore/store.go`

**Changes**: 1. Add `threeStageRefiner *query.ThreeStageRefiner` to
Store struct 2. Initialize in `BuildWithOptions()` 3. Update `Refine()`
method: \`\`\`go func (s \*Store) Refine(queryVec \[\]float32, ids
\[\]int, k int) (\[\]int, error) { strategy :=
query.SelectStrategy(len(ids), k, s.currentEnergyMode(), hasPQ, hasAVQ)

       switch strategy {
       case query.StrategyThreeStage:  // NEW
           return s.refineWithThreeStage(queryVec, ids, k)
       case query.StrategyHybrid:
           return s.refineWithHybrid(queryVec, ids, k)
       // ... other cases
       }

} \`\``4. Add`refineWithThreeStage()\` method

**Tests**: - Update existing store tests to handle three-stage - Add
integration test for three-stage refinement

# ## Phase 5.4: Strategy Selection (1 hour)

**Modify**: `pkg/warpstore/query/hybrid.go`

**Changes**:

``` go
// Add new strategy
const (
    StrategyYCbCr RefineStrategy = iota
    StrategyHybrid
    StrategyThreeStage  // NEW
    StrategyPQOnly
)

func SelectStrategy(candidateCount, k int, energyMode string, hasPQ, hasAVQ bool) RefineStrategy {
    if !hasPQ || !hasAVQ {
        return StrategyHybrid  // Fall back to two-stage
    }

    if candidateCount < 200 {
        return StrategyHybrid  // Not enough candidates
    }

    switch energyMode {
    case "performance":
        return StrategyThreeStage  // Always three-stage
    case "eco":
        if candidateCount > 2000 {
            return StrategyPQOnly  // Skip GPU entirely
        }
        return StrategyThreeStage  // Use three-stage
    default:
        return StrategyThreeStage  // Balanced → three-stage
    }
}
```

**Tests**: - Update `TestSelectStrategy` with new cases

# ## Phase 5.5: Metrics & Documentation (2 hours)

**Add Prometheus Metrics** (`pkg/metrics/metrics.go`):

``` go
WarpThreeStageRefinePQStageDuration
WarpThreeStageRefineAVQStageDuration
WarpThreeStageRefineYCbCrStageDuration
WarpThreeStageRefineTotalDuration
WarpThreeStageRefineCandidatesStage1  // After PQ
WarpThreeStageRefineCandidatesStage2  // After AVQ
WarpThreeStageRefineGPUDecodesSaved
WarpThreeStageRefineRecallAtK
WarpThreeStageRefineStrategySelected
```

**Documentation**: - `Phase_5_Three_Stage_Implementation_Summary.md` -
Update `CHANGELOG.md` - Update `Phase_4_Complete_Summary.md` with Phase
5 pointer

# # Testing Strategy

# ## Unit Tests

-   ThreeStageRefiner: 8 tests
-   AVQRefiner: 5 tests
-   Strategy selection: 6 tests (update existing)
-   **Total**: 19 new/updated tests

# ## Integration Tests

-   End-to-end three-stage refinement
-   Fallback behavior validation
-   Energy mode switching

# ## Benchmarks

-   `BenchmarkRefineThreeStage`: Compare vs two-stage
-   Measure actual latency improvement
-   Validate GPU decode reduction

# ## Recall Validation

-   Run existing recall tests with three-stage enabled
-   Measure actual recall (target: ≥94%)
-   Compare vs Phase 4 (two-stage)

# # Risk Mitigation

# ## Risk 1: AVQ Accuracy Insufficient

**Symptom**: Recall \< 94%

**Mitigation**: - Increase M₂ (1.5 → 2.0) to pass more candidates to
stage 3 - Fall back to two-stage if AVQ stage produces poor results

**Contingency**: If AVQ consistently underperforms, disable three-stage
and stick with Phase 4.

# ## Risk 2: CPU Overhead Too High

**Symptom**: Total latency \> 30µs (worse than two-stage)

**Mitigation**: - Profile AVQ dequantization and distance computation -
Optimize with SIMD (future) - Reduce M₁ to pass fewer candidates to
stage 2

**Contingency**: Disable three-stage for small candidate sets (\<500).

# ## Risk 3: Complexity Increase

**Symptom**: Code becomes harder to maintain

**Mitigation**: - Keep fallbacks simple and well-documented - Reuse
existing refiner interfaces - Comprehensive unit tests for each stage

**Contingency**: Three-stage is optional. Phase 4 two-stage remains the
default for most workloads.

# # Timeline

**Total Effort**: 9 hours (1-2 days)

  Phase   Task                  Time   Deliverable
  ------- --------------------- ------ ------------------------------
  5.1     Three-Stage Refiner   2h     threestage.go + tests
  5.2     AVQ Refiner           2h     avq_refiner.go + tests
  5.3     Store Integration     2h     store.go updates + tests
  5.4     Strategy Selection    1h     SelectStrategy updates
  5.5     Metrics & Docs        2h     Prometheus metrics + summary

**Dependencies**: - Phase 4 must be complete (two-stage hybrid) - AVQ
codes available in store (from OPT-02)

# # Success Criteria

**Must Have**: - ✅ Three-stage refinement implemented and integrated -
✅ All tests passing (130+ existing + 19 new) - ✅ Graceful fallbacks
for all failure modes - ✅ Prometheus metrics integrated

**Performance**: - ✅ Latency p95 \< 20µs (target: 16µs) - ✅ GPU
decodes \< 200 per query (target: 150) - ✅ Energy \< 6mJ per query
(target: 4.7mJ)

**Quality**: - ✅ Recall@10 ≥ 94% (vs 98.7% baseline, 95% Phase 4) - ✅
Zero regressions in existing functionality

**Production Ready**: - ✅ Backward compatible (seamless upgrade) - ✅
Energy-aware behavior (performance/balanced/eco) - ✅ Comprehensive
monitoring (9 new metrics)

# # Future Enhancements (Phase 6+)

# ## 1. Adaptive Multipliers

-   Learn optimal M₁, M₂ from query distribution
-   Expected: 10-15% better recall/latency trade-off

# ## 2. Four-Stage Refinement

-   Add PQ → IVF-PQ → AVQ → YCbCr
-   Expected: 10× speedup for very large datasets

# ## 3. GPU-Accelerated AVQ

-   Offload AVQ distance computation to GPU SIMD
-   Expected: 5× faster stage 2

# ## 4. Learned Stage Selection

-   Train model to predict optimal strategy per query
-   Expected: 20% better average performance

# # References

-   **Phase 4**: `docs/optimization/Phase_4_Complete_Summary.md`
-   **AVQ Implementation**: `pkg/warpstore/avq.go` (OPT-02)
-   **PQ Implementation**: `pkg/warpstore/online_pq.go` (OPT-01)
-   **Store Integration**: `pkg/warpstore/store.go`

------------------------------------------------------------------------

**Status**: Design complete, ready for implementation.
