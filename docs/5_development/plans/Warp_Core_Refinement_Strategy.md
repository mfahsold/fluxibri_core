# # Status Overview

Warp-Core now ships the Phase 5 refinement stack that this plan
originally described. Product Quantization with optional OPQ rotation
backs the shared PQ refiner (`pkg/warpstore/online_pq.go`,
`pkg/warpstore/pq_refiner.go`). The FastScan accumulator and shared
ranking helper power asymmetric distance computation across the query
stage (`pkg/warpstore/query/pq_fastscan.go`,
`pkg/warpstore/query/pq_rank.go`). Anisotropic Vector Quantization is
persisted alongside PQ codes and surfaces through the three-stage
refiner for GPU-free recall boosts (`pkg/warpstore/avq.go`,
`pkg/warpstore/refine_strategy.go`). All paths are selectable at runtime
in `Store.refineWithPQ` and the hybrid/three-stage strategies
(`pkg/warpstore/store.go:2019`).

# # Completed Deliverables

-   **PQ/OPQ pipeline** -- `NewOnlinePQ` builds codebooks with optional
    rotation, snapshots are consumed at load time, and `refineWithPQ`
    ranks candidates via shared FastScan helpers. Metrics track
    encode/update timings and refiner health
    (`pkg/warpstore/online_pq.go`, `pkg/warpstore/store.go:2026`).
-   **Common FastScan path** -- `fastScanAccumulate` plus
    `RankCandidatesByPQ` provide allocation-free SIMD-friendly ADC with
    early exit support (`pkg/warpstore/query/pq_fastscan.go`,
    `pkg/warpstore/query/pq_rank.go`).
-   **AVQ-backed three-stage refinement** -- AVQ codes, mean, and scale
    are persisted during build and checked by `HasAVQ()` before wiring
    the three-stage refiner (`pkg/warpstore/store.go:2750`). Integration
    tests assert AVQ availability
    (`pkg/warpstore/integration_test.go:89`).
-   **Adaptive τ + window scaling** -- Dynamic fan-out hooks extend the
    Y-index over the learned/IVF modes via `SearchWithOptions`, and
    early exits ride on `fastScanAccumulate`
    (`pkg/warpstore/store.go:1483`, `pkg/warpstore/store.go:1550`).
-   **Streaming PCA monitor** -- Oja-based updates, drift detection, and
    rebuild scheduling now guard Y-variance regressions with alerting
    hooks (`pkg/warpstore/streaming_pca.go:375`,
    `pkg/warpstore/store.go:239`).
-   **Exact full-vector rerank** -- When `WARP_RAW_VECTORS_ENABLED=1`,
    build persists raw embeddings (`pkg/warpstore/raw_vectors.go`) and
    wires `refineWithExact`/`StrategyExact` so small candidate sets can
    fall back to true L2 ranking without triggering GPU decode
    (`pkg/warpstore/store.go:2095`,
    `pkg/warpstore/refine_strategy.go:96`).
-   **Quantised fused residuals** -- The `WARP_NVJPEG_FUSED` flag now
    bypasses memvid decode entirely by scoring against the in-memory
    NV12 atlas (`pkg/warpstore/store.go:1311`,
    `pkg/warpstore/refine_gpu_cuda.go:186`). The fast path works on CUDA
    as well as Adreno/Vulkan profiles, so Snapdragon-class devices
    benefit without CUDA drivers.
-   **Exact rerank overrides** -- New knobs
    (`WARP_EXACT_MAX_CANDIDATES`, `WARP_EXACT_MAX_K`) expose the planner
    thresholds so operators can tune when raw-vector reranking activates
    (`pkg/warpstore/config.go:46`, `pkg/warpstore/store.go:120`,
    `pkg/warpstore/query/hybrid.go:204`).
-   **Graph front-end spike** -- Added a prototype graph front-end
    wrapper and a gated benchmark harness
    (`pkg/warpstore/index/graph/frontend.go`,
    `tests/warp_graph_frontend_benchmark_test.go`). The initial version
    still performs linear scans but establishes the integration point
    for an HNSW/DiskANN backend.

# # Pending Follow-Ups

-   **Alternative coarse indexes** -- HNSW/DiskANN front-ends are
    tracked separately and not yet wired into `index.YIndex`.

# # Next Actions

1.  Prototype the actual GPU fused decode kernel (nvJPEG on CUDA, Vulkan
    compute on Adreno) so the residual path never falls back to CPU
    decode when quantised blobs are missing.
2.  Integrate a real ANN library (HNSW/DiskANN) behind the new graph
    front-end wrapper and extend the benchmark harness to compare
    recall/latency against the learned index.
3.  Keep the doc tree lean by migrating any new planning notes to this
    status page once shipped, and archive superseded progress reports
    under `docs/general/archive/`.

# # Related References

-   `CHANGELOG.md` (Phase 5 PQ/AVQ/three-stage entries)
-   `docs/3_reference/performance/Warp_Core_Vector_Index_Analysis_2025-10-04.md`
-   `docs/optimization/Phase_5_Three_Stage_Refinement_Design.md`
