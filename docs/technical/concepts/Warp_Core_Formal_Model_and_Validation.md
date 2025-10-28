"A focused beam reveals the core's geometry."

# # Purpose

This page formalizes the Warp‑Core's mathematical model, articulates
research questions and hypotheses, contrasts it with classic vector
stores, and defines a concrete validation plan (metrics, datasets, and
harness expectations).

# # Formal Model

-   Embedding space: Let x ∈ R\^D be an embedding and μ ∈ R\^D the mean
    vector over a corpus X = {x_i}.
-   PCA basis: Compute top components U = \[u₁, u₂, u₃\] with u_j ∈
    R\^D, orthonormal, from centered data (x − μ).
-   Warp projection:
    - Y(x) = ⟨x − μ, u₁⟩
    - Cb(x) = ⟨x − μ, u₂⟩
    - Cr(x) = ⟨x − μ, u₃⟩
    - Approximate reconstruction: x̂ = μ + Y·u₁ + Cb·u₂ + Cr·u₃
-   Distance decomposition: For any x, y,
    - \|\|x − y\|\|² = (Y(x) − Y(y))² + (Cb(x) − Cb(y))² + (Cr(x) −
        Cr(y))² + R(x, y)
    - R(x, y) ≥ 0 bundles residual energy in components beyond u₃.

Implications: - Ranking by \|Y(x) − Y(y)\| is a monotone lower‑bound
screen for L2 distance when the first component carries substantial
variance; it yields a safe candidate set for refinement. - Using x̂ for
coarse refinement upper‑bounds the true distance error by √(Σ\_{j≥4} ⟨x
− μ, u_j⟩²) + √(Σ\_{j≥4} ⟨y − μ, u_j⟩²). - If Var(⟨x − μ, u₁⟩) ≫ Var(⟨x
− μ, u_j⟩) for j ≥ 2, then top‑K under Y is a high‑recall approximation
to top‑K under \|\|·\|\| in practice.

YCbCr analogy: - Y \~ luminance (principal energy axis), Cb/Cr \~ chroma
residuals. Persisting Cb/Cr via GPU‑friendly video keeps storage small
and enables on‑demand refinement.

# # Research Questions and Hypotheses

-   H1 (Recall@K): For typical LLM embedding corpora, Y‑only candidate
    selection achieves ≥ 0.95 recall@K (K ∈ {10, 20}) relative to full
    L2 ground truth for K‑sized candidate sets inflated by 2×.
-   H2 (Latency/Joules): End‑to‑end retrieval latency and joules/query
    improve over HNSW/FAISS‑IVF by avoiding full‑dimensional ANN probes
    on the hot path, deferring GPU work to the rare refinement step.
-   H3 (Token‑per‑Joule): For long‑context RAG, tokens/J increases by ≥
    30% at similar answer quality when Warp‑Core is the primary store.
-   H4 (Scaling): Memory footprint remains O(√N) hot vectors via the
    context tree, enabling edge‑class devices to host corpora otherwise
    requiring server‑class RAM.
-   H5 (Robustness): Recall degradation stays \< 2% under domain drift
    after re‑centering μ and occasional PCA refresh.

# # Distinction vs Classic Vector Stores

-   Compute path: Warp‑Core ranks by a 1D index (Y) then optionally
    refines; classic stores probe high‑D structures (HNSW, IVF‑PQ) on
    every query.
-   Storage: Warp‑Core splits signal into Y + GPU‑friendly residuals
    (Cb/Cr) using video codecs; vector stores persist full embeddings or
    PQ codes in bespoke indices.
-   Scheduling: Refinement is explicitly schedulable (GPU/CPU,
    budget‑aware) and separable from ranking; vector stores conflate
    ranking/probing with no energy‑aware deferral.
-   Complexity: Hot memory holds O(√N) summaries (context tree) vs O(N)
    for many ANN indices at similar recall targets.

# # Validation Plan

-   Datasets:
    - Text: BEIR (NQ, SciDocs, FiQA), MSMARCO dev‑tiny.
    - Internal: representative product/docs corpora (strip PII),
        synthetic clustered sets.
-   Models/embeddings: Modern sentence or instruction embeddings (e.g.,
    bge‑m3, e5‑mistral‑instruct). Fix one primary model for
    apples‑to‑apples runs.
-   Metrics:
    - Retrieval: recall@K, precision@K, MRR@10, NDCG@10;
    - System: P50/P95 latency, p95 cold‑refine rate, tokens/s,
        tokens/J;
    - Storage: bytes/vector (Y only vs Y+CbCr), build time.
-   Baselines:
    - HNSW (typical M, efConstruction, efSearch grid), IVF‑PQ (nlist,
        m, nprobe grid), flat L2 (truth).
-   Ablations:
    - Y‑only vs Y+(refine) using x̂; PCA dims = 1/2/3; varying K and
        candidate inflation factor.
    - Context tree on/off; memvid on/off; GPU decode on/off.
-   Success gates (promotion from guarded to default):
    - Recall@K ≥ baseline − 2% absolute, P95 latency −20%, tokens/J
        +30%.
    - Stable under distribution skews (domain swap tests) after μ
        refresh.

# # Harness Requirements

-   Reproducibility:
    - Version‑pinned datasets; seed control for synthetic data;
        CSV/JSONL read with strict validation.
-   Modes:
    - Synthetic: clustered blobs configured by flags.
    - External: CSV/JSONL floats, rows = vectors; optional separate
        queries.
-   Outputs:
    - CSV summaries plus human‑readable table: recall@K, mean latency,
        cold‑refine rate.
    - Optional Prometheus scrape (gating for CI later).

Reference CLI: cmd/warpbench (added in this change). See README usage
snippet.

# # Implementation Alignment (September 2025)

*The math has a home in `pkg/warpstore`; this section checks which beams
are already bolted in place.*

-   **PCA split → code:** `pkg/warpstore/pca.go` centres embeddings and
    extracts the top three components via Gonum SVD, populating `mean`,
    `u1`, `u2`, `u3`. `BuildWithOptions` projects incoming vectors onto
    these axes and records `indexY`, `cbcrLocal`, and residual norms
    exactly as the formal model states.
-   **Monotone Y bound:** The sorted Y index powers `nearestByY` and the
    √N context tree (`pkg/contexttree/contexttree.go`), providing the
    first-stage candidate set before refinement touches chroma data.
-   **Refinement path:** `Refine` and `RefineGPU` honour the
    decomposition: they reconstruct Cb/Cr pairs (or fall back when
    unavailable) and recompute full L2 distances prior to re-ranking.
    Adaptive τ now tunes per query, records `warp_tau_adjust_total`,
    adds `warp_gpu_refine_seconds{mode,outcome}` telemetry, and keeps
    GPU refinement off when the energy mode is `eco`/`low`. CUDA
    acceleration remains guarded until `PERF-22` completes the
    nvJPEG/CuFFT fast-path.
-   **Adaptive gateways:** τ metadata is persisted (`Store.LastTau()`),
    and context candidates carry `ShouldRefine` flags, but the adaptive
    policy still relies on static thresholds pending `TAU-02`.
-   **Outstanding theory hooks:**
        1.  `PERF-22` / `DEC-04` -- GPU residual decode + metrics
        instrumentation.
        2.  `CTX-25` -- contrastive exemplar prompts for higher factual
        precision.
        3.  `MEM-02` (new) -- summarisation/Memory-Layer integration so long
        threads stream condensed context instead of raw leaf blocks.

**Takeaway:** The production store already enforces the PCA
decomposition and the monotone Y gate; the remaining theoretical
promises hinge on closing the GPU refinement, adaptive τ, and
memory/summarisation loops tracked above.

# # Next Steps

-   Implement dataset loaders and CSV emit; integrate RedisSearch/HNSW
    baselines; add NVML energy sampling.
-   Add orchestration toggles so the retriever can route live traffic
    through Warp‑Core with metric export.
-   Run gated A/B in dev: record quality and joules/query before
    enabling by default.

# # Notes

The formal model aligns with pkg/warpstore: Y index in `.warp.y.bin`,
residuals persisted via Memvid when enabled, and an internal context
tree for √N hot state. See also: -
docs/technical/concepts/Warp_Core_Deeper_Dive.md -
docs/technical/concepts/Warp_Core_Memvid.md -
docs/technical/concepts/Warp_Core_Foundations_and_Implementation.md
