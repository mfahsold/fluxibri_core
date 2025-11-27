# Overview

This memo distills the latest deep-dive into Warp-Core's optimized
vector index. It captures the current performance envelope, near-term
optimization levers, code-level efficiency wins, a comparison against
contemporary ANN systems, and integration paths with Latent Space
Computing (LSC). The findings consolidate the material from Phase 5
benchmark results, optimization plans, and latent reasoning design notes
so contributors can prioritize the next iteration of work.

# # 1. Current Performance & Remaining Headroom

-   **Baseline:** Phase 5 pushes SIFT1M throughput to \~8.4k QPS at
    Recall@10 ≈ 95% (target: \>5k QPS, \>90% recall). Recall@100 remains
    ≈ 99.2%.
-   **Index build:** \~5 minutes for 1M vectors with IVF enabled.
    Initial 1.84 GB resident memory drops beneath 1 GB through MemVid
    compression plus the limited residual LRU cache.
-   **Refinement:** Limiting expensive decodes to the top `k×2` (or
    less) candidates preserves recall while driving a 2--3× latency
    reduction versus Phase 4.
-   **Next knobs:**
    - Adaptive candidate inflation (tie `WARP_CANDIDATE_MULTIPLIER` to
        energy mode or τ thresholds).
    - IVF parameter sweeps (`nlist`, `nprobe`) per query difficulty;
        optionally split probes across cores.
    - Explore HNSW as an alternate Y-index backend for 5--10× QPS when
        RAM is plentiful.
    - Keep PQ→AVQ→YCbCr staged, but target AVQ (currently \~88% of
        refinement latency) for SIMD/GPU offloading.

# # 2. Code-Efficiency Opportunities

-   **Allocations:** Pools already back PCA and PQ tables; continue
    profiling residual slice allocations inside IVF loops and AVQ
    refiner hot paths.
-   **Data layout:** Consider `uint32` IDs for inverted lists and
    isolating store configuration into lean structs to ease GC pressure.
-   **SIMD:** All distance-heavy loops should route through
    `distance/simd`. AVQ still performs scalar math and can avoid `sqrt`
    when only relative ordering matters (implemented below as a first
    step).
-   **Concurrency:** The existing `errgroup`/`atomic.Value` patterns are
    solid. Additional returns can prune nested branching inside
    `Store.Query`/`Refine`.

# # 3. Benchmark Positioning vs. FAISS, ScaNN, Milvus, Marqo

-   **FAISS IVF-PQ:** Similar recall at higher single-thread QPS (≈15k).
    Warp-Core trades a small amount of throughput for residual-aware
    decoding that preserves near-exact recall.
-   **ScaNN:** Shares the anisotropic quantization idea. Warp-Core's AVQ
    narrows the gap, with further wins available via OPQ or per-cluster
    calibration.
-   **Milvus/Marqo:** Warp-Core sits closer to IVF-PQ but pairs
    compression with on-demand residual decoding, yielding tighter RAM
    footprints versus all-in-memory HNSW stacks.
-   **Roadmap:** Optional HNSW, OPQ, and hybrid PQ-only "eco" modes stay
    on the table to align with varying recall/QPS budgets.

# # 4. Deeper Warp-Core ↔ Latent Space Computing Integration

-   **Shared vector space:** Train a coordinated PCA/OPQ projection down
    to 256D so panels and documents inhabit the same latent space. This
    unlocks composite KNN runs across session state and long-term
    memory.
-   **Shared data paths:** Surface dequantized document vectors via
    `Store` APIs to avoid re-embedding in LSC; align caches
    (e.g. Redis-backed) for residuals and panels.
-   **Hybrid retrieval:** Combine ANN scores with latent reasoning
    vectors to gate or rerank Warp-Core hits. Latent evidence gating
    plus dual-vector queries boost recall in nuanced workflows.
-   **Dynamic reasoning:** Maintain confidence-based fallbacks between
    latent and classical CoT modes while letting Warp-Core inject fresh
    context mid-reasoning where the panel lacks coverage.

# # 5. Immediate Low-Hanging Fruits (Implemented)

-   **Energy-aware candidate fan-out:** `Store.Query` now scales the IVF
    candidate multiplier based on the active energy mode (eco trims
    redundant candidates; performance mode slightly widens the pool).
-   **AVQ distance micro-optimization:** `asymmetricDistance` reports
    squared distances, removing per-candidate `sqrt` calls while keeping
    sort order untouched. Regression tests cover both exact-match and
    non-positive max cases.

# # Next Steps

-   Profile the AVQ refiner with CPU perf counters to identify SIMD
    opportunities.
-   Prototype τ-aware candidate throttling that cooperates with the new
    energy-sensitive heuristic.
-   Draft an OPQ feasibility study (cost vs. recall uplift) to decide
    whether to co-train PCA/OPQ for 256D latent alignment.

For deeper context, cross-reference:

-   `docs/optimization/Phase_5_Benchmark_Results.md`
-   `docs/3_reference/performance/Warp_Core_Optimization_Plan.md`
-   `docs/4_explanation/concepts/Latent_Space_Computing.md`
