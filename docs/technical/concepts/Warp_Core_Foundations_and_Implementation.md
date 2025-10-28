Fluxibri's Warp-Core combines prompt-local context management with a
latent-space memory that scales to millions of vectors. This paper
consolidates prior architecture notes, parameter guides, and benchmark
feedback into a single living reference. Use it as the authoritative
description of what Warp-Core delivers today and which follow-ups remain
open.

# # 1. Conceptual Foundations

-   **Prompt context vs. latent memory.** Every worker still operates
    within the LLM's finite window (4k--128k tokens depending on the
    backend). Warp-Core keeps that short-term memory coherent by running
    √N summary trees (`pkg/contexttree`) and τ-thresholded condensation
    so stale turns shrink to single-paragraph synopses. The latent layer
    (`pkg/warpstore`) persists compressed embeddings that survive far
    beyond the prompt window.
-   **YCbCr-style encoding.** Embeddings are projected onto a PCA basis:
    the luminance-like Y channel holds ≈90 % of the variance and
    supports fast IVF/PQ search, whereas Cb/Cr residuals are downsampled
    (4:2:0), quantised via block DCT, and written to Memvid containers
    (`pkg/memvid`). GPU decoders (nvJPEG / Vulkan) rebuild
    full-resolution vectors only when refinement is requested.
-   **Retriever alignment.** The orchestrator favours Warp-Core as the
    long-term store: pico/micro workers call `warp_backend.go`, populate
    latent panels, and fall back to RedisSearch only when Warp-Core
    declares a miss. This implements the Retrieval-Augmented Generation
    loop described in LongMem and MemoryLLM/M+, while keeping the LLM
    weights frozen.

# # 2. Retrieval Pipeline in Practice

1.  **Ingest.** Vectors traverse the store's insert path (`store.go`):
    streaming PCA updates (`streaming_pca.go`), online PQ/AVQ encoders
    (`online_pq.go`, `avq.go`), and Memvid persistence
    (`residual_video.go`, `pkg/memvid`). Y components stay hot in RAM,
    residuals are flushed to video shards.
2.  **Coarse search.** Queries are projected to Y, then searched against
    the adaptive learned/IVF index (`pkg/warpstore/index/learned.go`,
    `pkg/warpstore/index/ivf`). Candidate expansion honours
    `WARP_CANDIDATE_MULTIPLIER` so refinement has enough headroom.
3.  **Decision gate.** Energy profiles (`pkg/warpstore/energy`) now
    combine static mode settings with live NVML telemetry and host load.
    `Store.shouldUseGPU` samples GPU utilisation, power draw, and the
    1 min load average before deciding whether to launch nvJPEG/AVX
    refinements. Concurrency limits (`WARP_GPU_MAX_INFLIGHT`) guard
    against GPU thrash, and Honey Badger / NVML can override the signals
    via `Store.UpdateEnergySignals`.
    - Y-only responses (`RefinerMode=ycbr`, `refine=false`), or
    - Hybrid refinement (PQ → AVQ → GPU/Exact) when the energy/time
        budget allows.
4.  **Refinement.** GPU paths call `Store.RefineGPU` (nvJPEG + cuFFT)
    while CPU fallbacks use PQ/AVQ fast scan or raw-vector reranking
    (`WARP_EXACT_MAX_*`). Results feed back into panel builders and
    prompt routers.

# # 3. Index & Parameter Tuning

-   **PQ loss vs. search loss.** To isolate product quantisation error,
    temporarily set `WARP_Y_INDEX_NPROBE = WARP_Y_INDEX_NLIST`. Measure
    recall@K; deltas now reflect PQ distortion only. Compare to
    `WARP_REFINER_MODE=exact` or the `indexIVFFlat` harness in
    `tests/annharness` to quantify the non-exhaustive search gap.
-   **Operational defaults.** Production fleets should start with:
    - Balanced profile: `nprobe ≈ min(16, nlist/4)`,
        `CandidateMultiplier=5`.
    - Performance profile: `nprobe ≈ nlist/2`, `ThreeStageM1=3.5`,
        `ThreeStageM2=2.0`.
    - Eco profile: `nprobe ≈ 4`, `RefinerMode=adaptive`, driven by the
        energy profile.
-   **Graph front-ends.** HNSW pilots (see
    `pkg/warpstore/index/graph/frontend.go`) sit in front of the IVF
    index. Start with `WARP_GRAPH_FRONTEND=hnsw`, `efSearch = 2×k`,
    `efConstruction = 200`, `M = 16`. Persist these values in index
    metadata (`warpstore/metadata.proto`) so rebuilds stay reproducible.
-   **Monitoring.** Prometheus series such as
    `warp_refine_candidates_total`, `warp_gpu_refine_fallback_total`,
    `warp_hybrid_refine_recall_at_k`, and
    `warp_three_stage_refine_recall_at_k` surface drift. Alert when
    fallback reasons spike or recall gauges sag below target.

# # 4. GPU Resource Management

-   **Shared scratch pool.** `WARP_GPU_SCRATCH_MB` provisions a global
    GPU workspace that all Warp-Core GPU stages share.
    `WARP_GPU_SCRATCH_PER_OP_MB` optionally pins per-query reservations;
    otherwise the pool auto-scales by in-flight concurrency.
    `shouldUseGPU` now preflights scratch headroom so the planner avoids
    speculative GPU work, and acquisition failures surface as
    `gpu_scratch_exhausted` fallbacks that retry on the CPU path.
-   **Load-aware gating.** The Warp-Core retriever now runs an optional
    NVML sampler (`WARP_GPU_SIGNALS_ENABLED=1`) that updates
    `Store.shouldUseGPU` every 2 s (`WARP_GPU_SIGNALS_INTERVAL`).
    Signals remain valid for `WARP_GPU_SIGNAL_TTL` (default 5 s); stale
    telemetry falls back to the static profile. System load is derived
    from `/proc/loadavg` and normalised by CPU count. The maximum number
    of concurrent GPU refinements is capped via `WARP_GPU_MAX_INFLIGHT`.
-   **Cluster skew detection.** Quantised Y-index builds compute
    heavy-cluster summaries, emit warnings when any IVF list exceeds
    `WARP_IVF_CLUSTER_ALERT_PCT` (default 5 %), and take the top
    `WARP_IVF_CLUSTER_ALERT_TOP` clusters into Prometheus gauges
    (`warp_ivf_cluster_max_fraction`,
    `warp_ivf_cluster_heavy_fraction{rank}`) for dashboards.
-   **Telemetry.** Prometheus gauges `warp_gpu_scratch_in_use_bytes`,
    `warp_gpu_scratch_high_water_bytes`, and
    `warp_gpu_scratch_max_bytes` report live usage.
    `warp_gpu_scratch_requests_total{status}` separates successful
    reservations from capacity denials so dashboards can trigger alerts
    before CUDA allocators thrash.

# # 5. Duplicate Mitigation

-   **Planned write-time guardrails.** Upcoming work covers hash-based
    duplicate detection so swollen IVF lists (\>5 % of corpus) raise
    warnings before hurting recall. Until that lands, deduplicate
    corpora ahead of ingestion.
-   **Query-time safety.** Integration tests enforce unique IDs
    (`pkg/warpstore/integration_test.go`), but live guardrails
    (candidate truncation, metadata roll-ups) remain on the roadmap.
-   **Telemetry TODO.** A `warp_duplicate_candidate_total` counter will
    accompany the guardrails. For now, inspect `Store.Stats()` and
    profiling traces when queries slow down unexpectedly.

# # 6. Recall ↔ Latency Governance

-   **Targets.** Default SLO: Recall@10 ≥ 0.85 with P90 latency ≤ 200 ms
    in balanced mode---track these per environment.
-   **Budget controller.** `shouldUseGPU` now considers live GPU kernel
    utilisation, power draw, normalised system load, and the configured
    concurrency ceiling (`WARP_GPU_MAX_INFLIGHT`). Honey Badger can
    override or enrich the signals by calling
    `Store.UpdateEnergySignals` with its own telemetry feed.
-   **Confidence heuristics (planned).** Δ-distance triggers for forced
    refinement are under design and will rely on ANN harness percentiles
    once implemented.
-   **Validation.** Use `tests/annharness` and
    `tests/warp_recall_test.go` to sweep parameter sets; log baselines
    in
    `docs/technical/performance/Warp_Core_Vector_Index_Analysis_2025-10-04.md`.

# # 7. Research & Future Work

-   **LLM-integrated memory.** Track LongMem/M+ style co-training in
    `docs/technical/architecture/Latent_Two_Stage_Reasoning.md`. Goal:
    expose Warp-Core retrieval signals directly to KV-cache warmers or
    reinforcement hooks.
-   **Advanced compression.** Experiment with 4-bit quantisation
    (ICMLA 2024) or Optimised PQ rotations to reduce Memvid footprint
    without inflating recall loss. Any adopted scheme must keep GPU
    decode paths streamable.
-   **Graph-structured retrieval.** Extend the existing Memgraph
    exporter so context selection can traverse semantic relationships,
    not just cosine distance.
-   **RL-driven scheduling.** Honey Badger's logs already capture
    action→reward tuples. Wrap them into a Gym-style environment to
    train policies that decide when to refine, which decoder to run, or
    where to send a query (CPU vs. GPU).

# # 8. Implementation Checklist (October 2025)

  -------------------------------------------------------------------------------------------
  Area                      Status                  Notes
  ------------------------- ----------------------- -----------------------------------------
  Streaming PCA + Memvid    ✅                      Landed in Phases 1--3; see
  encode                                            `pkg/warpstore/streaming_pca.go`,
                                                    `pkg/memvid`

  PQ/AVQ refinement & raw   ✅                      `pkg/warpstore/online_pq.go`,
  rerank                                            `pkg/warpstore/refine_strategy.go`,
                                                    `WARP_EXACT_MAX_*`

  QoS governor with NVML    ✅                      NVML sampler + system load metrics gate
                                                    `Store.shouldUseGPU` and honour
                                                    `WARP_GPU_MAX_INFLIGHT`

  GPU scratch pool          ✅                      Shared workspace with Prometheus
  (`WARP_GPU_SCRATCH_MB`)                           telemetry (`warp_gpu_scratch_*`),
                                                    auto-sizes per in-flight cap

  HNSW front-end            ✅                      `pkg/warpstore/index/graph/frontend.go`
  integration                                       ships an HNSW-backed front-end (defaults:
                                                    `M=16`, `efConstruction=200`,
                                                    `efSearch=64`). Tune via
                                                    `WARP_GRAPH_HNSW_*`; follow-up work
                                                    tracks recall sweeps and benchmarking.

  Duplicate analytics       🟡                      Guardrails + metrics pending; integration
                                                    tests prevent duplicate ID regressions

  Adaptive confidence       ⛔                      Not yet implemented; relies on future ANN
  thresholds                                        harness calibration

  LLM memory co-training    ⛔                      Exploratory; documented in Future Work
                                                    only
  -------------------------------------------------------------------------------------------

# # References

-   `docs/optimization/Phase_5_Three_Stage_Refinement_Design.md` --
    in-depth description of the hybrid refiner.
-   `docs/technical/performance/Warp_Core_Vector_Index_Analysis_2025-10-04.md`
    -- benchmark baselines and recall curves.
-   `docs/technical/concepts/Warp_Core_Short_Overview.md` -- quick
    primer for onboarding decks.
-   `docs/general/backlog.md` -- tracks outstanding work items linked
    above.

**Takeaway:** Warp-Core now has a single canonical description that
aligns architecture, tuning advice, and roadmap items. Retire older plan
documents once their tasks land; append updates here for future
iterations.
