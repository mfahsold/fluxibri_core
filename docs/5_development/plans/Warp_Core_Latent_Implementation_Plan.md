# Warp-Core Performance & Latent-Space Computing Implementation Plan

# # 1. Objectives & Success Criteria

-   **Experience**: Keep conversational p50 latency ≤50 ms for 1 M+
    documents while expanding latent reasoning coverage to
    high-complexity queries.
-   **Quality**: Maintain Recall@10 ≥0.95 when using ANN (IVF-PQ or
    HNSW) and ensure latent answers reach accuracy parity with the
    classic mode within ±2%.
-   **Efficiency**: Cut generated tokens per complex answer by ≥25%
    without increasing GPU-hours per 1 K queries.
-   **Reliability**: Guarantee automatic fallbacks (classic
    orchestration or larger model) when latent confidence \<0.5 and keep
    panel persistence success rate ≥99%.

# # 2. Current Baseline

-   Warp-Core retrieval already exposes brute-force and WarpStore
    querying, but PQ/offloading remain optional and sparsely tuned.
-   Latent panels (`pkg/latent`) persist session memory yet drop vectors
    when capacity is reached, which can silently skip fresh evidence.
-   Latent orchestrator modes exist
    (`pkg/orchestrator/latent_orchestrator.go`) but operate behind a
    global flag with limited confidence gating.
-   GPU scheduling relies on worker size (micro/small/big) yet lacks
    explicit steering or lazy loading controls.

These gaps drive the two-track strategy: (a) harden Warp-Core
throughput, (b) graduate the latent reasoning pipeline from prototype to
default path for complex queries.

# # 3. Workstreams & Deliverables

# ## A. Warp-Core Performance Optimisation

-   **ANN Indexing (IVF-PQ)**
    - Tune `nlist`, `nprobe`, PQ `M/K` per corpus size; codify
        defaults in config (e.g., `warpstore.Options`).
    - Automate recall benchmarking (Recall@10, Recall@50) using
        `tests/warp_recall_test.go`.
    - Add reranking toggle for exact refinement on top-N results when
        `Recall@10` drops below target.
-   **HNSW for Dynamic Sets**
    - Introduce build/update worker with parameters (`M`,
        `efConstruction`, `efSearch`) configurable via Viper.
    - Run nightly job to compare IVF-PQ vs HNSW for heavily mutating
        datasets; route via orchestrator selector.
-   **GPU Offload & Batching**
    - Detect VRAM headroom; pin PQ centroids and hot clusters on GPU,
        spill remainder to CPU when memory pressure occurs.
    - Batch query embeddings (target batch size 16--32) and surface
        queue depth metrics (`warp_embedding_batch_count`).
-   **Pipeline Parallelism & Caching**
    - Enable batch search APIs in WarpStore; gate via feature flag for
        high-load scenarios.
    - Introduce optional cache for repeat query IDs (hashed question
        vectors) with TTL and hit-rate metrics.

# ## B. Latent Memory & Panel Operations

-   **Panel Lifecycle**
    - Auto-prune lowest-score or oldest vectors on overflow (keep ≥1
        question + last answer).
    - Add decay factor prior to each turn and expose knob via config
        (`latent.panel.decay`).
    - Harden Redis persistence path with metrics for hydrate/save
        failures.
-   **Extended Operators**
    - Promote existing gRPC ops (Summarize, Project, Cluster, KNN) to
        orchestrator helpers with error budgets.
    - Add `Analogize` RPC: compute `B - A + C` vector and return
        nearest matches (panel + global store).
    - Provide `Summarize(k)` fallback handling when panel size \<k to
        avoid empty responses.

# ## C. Orchestrator Mode Selection & Fallbacks

-   Implement heuristic scoring (complexity, logical depth, safety) and
    persist session success rate to bias future decisions.
-   Introduce dynamic escalation ladder: small → big worker; fallback to
    classic reasoning when latent confidence \< threshold.
-   Surface decision traces in tracing/logging (mode chosen, confidence,
    fallback reason) for evaluation.

# ## D. Latent Reasoning Pipeline Execution

-   **Planner**: Swap placeholder plan generator with Perceiver-lite (or
    centroid hybrid). Export minimal ONNX runtime for inference.
-   **Steering**: Inject latent vectors via `reasoner.ApplyAdvice`
    (activation steering) with configurable gain and layer window.
-   **Answer Loop**: Persist final answer embeddings, prioritise them
    during pruning, and support multi-turn context carry-over.

# ## E. Testing, Telemetry & Rollout

-   Expand unit tests for pruning, persistence, orchestration fallbacks,
    and steering hooks.
-   Build integration flow that simulates multi-turn conversation and
    asserts on cached latent state reuse.
-   Instrument Prometheus/OTEL: latency buckets, recall metrics, panel
    size histograms, latent confidence distributions.
-   Roll out behind feature flag and ramp gradually (e.g., 5% → 25% →
    100% of complex queries).

# # 4. Phase Plan

  ---------------------------------------------------------------------------
  Phase        Scope          Key Outputs            Dependencies
  ------------ -------------- ---------------------- ------------------------
  0 -- Quick   Panel          Auto-prune on          Minimal
  Wins         resilience,    overflow, prune(0)     
               config         behaviour, ANN/HNSW    
               scaffolding,   config keys            
               metrics hooks                         

  1 --         IVF-PQ tuning, Tuned defaults,        GPU availability
  Warp-Core    GPU batching,  documentation,         
  Perf         recall         dashboards             
               regression                            
               suite                                 

  2 -- Latent  Panel          Perceiver-lite         Phase 0,1
  Pipeline MVP operations,    inference path,        
               planner        fallback ladder        
               integration,                          
               steering API                          

  3 --         Confidence     Production rollout,    Metrics + user feedback
  Hardening &  calibration,   automated comparisons  
  A/B          logging, CI                           
               coverage                              
  ---------------------------------------------------------------------------

# # 5. Quick Wins & Initial Tasks

-   ✅ Document plan (this file) and register dependencies with
    `AGENTS.md` guidance in mind.
-   ✅ Auto-prune latent panel when `ErrPanelFull` occurs to avoid
    silent drops.
-   ✅ Expose ANN/PQ parameters via Warp-Core config defaults and
    refresh docs.
-   ✅ Calibrate ANN parameter overrides using new config path and
    capture baselines.
-   ✅ Add confidence threshold constants with Viper-backed config
    (`config.LatentConfidenceAccept`, `LatentReasoningThreshold`,
    `LatentReasoningMinDocs`).
-   ✅ Prototype Recall@10 regression harness in
    `tests/warp_recall_test.go`.
-   ✅ Implement Analogize RPC stub and tests.

Progress will be tracked in `docs/general/backlog.md` and changelog
entries grouped under `[Unreleased]`.

# # 6. Risks & Mitigations

-   **Recall regression**: Mitigate with automated benchmarks and
    optional re-ranking stage.
-   **GPU contention**: Introduce scheduler metrics and background
    rebalancing of model residency.
-   **Panel drift**: Apply decay + pruning strategies; add diagnostics
    to inspect panel contents during QA.
-   **Fallback loops**: Ensure fallback triggers only once per request
    to avoid infinite loops when confidence stays low.

# # 7. Next Steps

1.  Wire pruning helper into panel builder and extend tests (low-hanging
    fruit -- in progress).
2.  Prepare Perceiver-lite export script validation
    (`scripts/export_perceiver_onnx.py`) and measure inference latency.
3.  Design telemetry dashboards covering latency, confidence, panel
    occupancy, GPU usage.
4.  Schedule pilot rollout with staged percentages and guardrails for
    automatic rollback.

This blueprint keeps Warp-Core evolution and latent reasoning tightly
coordinated, ensuring we deliver measurable latency gains while
unlocking the latent-first orchestration path.
