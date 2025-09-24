---
title: Warp-Core Prototype Conservative Development Plan
summary: Stepwise delivery plan for the Warp-Core memory stack with phased risk controls.
updated: 2025-09-24
---

*A cautious hum keeps the warp-field stable while we tune every coil.*

## 1. Purpose and Guardrails

Warp-Core compresses long-context retrieval into a Go-first pipeline that can ride on bare-metal edge nodes. This document translates the existing conceptual notes into an actionable, low-risk delivery plan. Every phase lands in small, reversible increments so regression tests stay green. The retriever now defaults to Warp-Core when built with `warp_core`, but Memvid and RedisSearch remain wired in as automatic fallbacks until Warp-Core proves itself.

**Guiding principles**

- **Stability first:** Ship behind the `warp_core` build tag. The service attempts Warp-Core first but automatically falls back to Memvid and RedisSearch; rollout only after metrics show <2 % recall loss and clear energy savings.
- **Bare-metal bias:** Prefer Go/C implementations, introduce CGO bindings or GPU helpers only when profiling shows a clear win.
- **Data durability:** Treat Memvid MP4 artifacts as primary storage. Avoid introducing external databases; reuse existing backup/restore tooling.
- **Observability:** Instrument every phase with Prometheus counters/timers so Honey Badger and the orchestrator can enforce budgets and detect drift.

## 2. Phase Overview

| Phase | Focus | Exit criteria | Fallback |
| --- | --- | --- | --- |
| 1 | Persisted Memvid store | Embeddings encode/decode to MP4 with Y in-memory index; regression suite green. | RedisSearch index auto-selected on failure. |
| 2 | Context selection & compression | Query → Top-k retrieval via Y index, on-demand Cb/Cr refinement, and periodic summary compression for dialogs. | Redis/BM25 hybrid path stays available per request. |
| 3 | KV cache preload & prompt routing | Retriever primes model KV cache and deterministic prompt policies gate Warp-Core usage. | Disable preload hook while keeping retrieval available. |
| 4 | Offloading & scheduling | Pebble scheduler routes decode workloads with energy heuristics; telemetry logged for future RL agent. | Scheduler falls back to static thresholds. |
| 5 | Tool adapters & agent interfaces | LangChain/LlamaIndex adapters and orchestrator configuration flags documented. | Default adapters continue to use RedisSearch. |
| 6 | Validation & benchmarks | HotpotQA/NQ harness runs, metrics exported (Recall@K, p95 latency, tokens/Joule). | Keep Warp-Core behind experimental flag until targets met. |

## 3. Phase Details

### Phase 1 – Persistent Memvid Vector Store

**Objectives**

- Implement `pkg/warpstore` with Memvid-compatible encode/decode functions.
- Store Y (luminance) channel in-memory for fast ANN search; persist Cb/Cr residuals as PNG frames inside MP4.
- Provide CGO hook stubs so the Rust memvid-rs backend can be slotted later.

**Deliverables**

- Encoder CLI for offline ingestion, with PCA split and 4:2:0-friendly downsampling.
- Simple `store.Query()` interface returning candidate IDs based on Y distance.
- Integration tests covering encode→decode fidelity and RedisSearch fallback toggles.
- Retriever backend selection that prefers Warp-Core, logs degradations, and cascades through Memvid then RedisSearch when necessary.

**Risks & mitigations**

- *FFmpeg dependency creep:* start with Go-native PNG muxing; gate FFmpeg usage behind build tags.
- *Disk corruption:* reuse existing artifact checksums and nightly rsync jobs.

### Phase 2 – Context Selection and Compression

**Objectives**

- Implement Top-k retrieval via Y-only ANN search, then refine best candidates by decoding Cb/Cr.
- Add optional conversation summarisation (e.g., after N chat turns) to keep active context short.
- Build √N context tree so only summary nodes stay hot; leaf payloads load lazily.

**Deliverables**

- `store.Retrieve()` returning resolved context chunks with hierarchy metadata.
- Scheduler policy that defers Cb/Cr decoding when similarity exceeds threshold τ.
- Bench harness scripts for HotpotQA/NQ recall checks.

**Risks & mitigations**

- *Accuracy drift:* maintain periodic RedisSearch comparisons; abort refinement if delta exceeds defined recall budget.
- *Summary bias:* log compressions and keep raw history persisted for audit.

### Phase 3 – KV Cache Management and Prompt Chains

**Objectives**

- Activate KV preload hook so selected context tokens warm the model cache before user prompts.
- Define deterministic prompt-routing rules (e.g., only trigger Warp-Core for knowledge/code intents).
- Enforce cache quotas per session and expose eviction metrics.

**Deliverables**

- KV cache API bridging retriever outputs and the LLM runtime.
- Prompt template catalog annotated with routing conditions.
- Metrics: cache hit ratio, preload latency, invalidation counts.

**Risks & mitigations**

- *Cache blow-up:* integrate GOMEMLIMIT tuning and guard rails in Honey Badger.
- *Routing regressions:* default to baseline prompt if classifier confidence < threshold.

### Phase 4 – Dynamic Offloading & RL-ready Scheduling

**Objectives**

- Extend Pebble scheduler to weigh GPU budget, battery/thermal data, and query priority.
- Instrument energy cost, latency, and quality outcomes for each scheduling decision.
- Preserve deterministic fallbacks; RL agents plug into a read-only recommendations channel initially.

**Deliverables**

- Scheduler heuristics (multiplicative weights) and config surface for energy modes.
- Telemetry schema stored in existing analytics pipeline.
- Documentation on safe-mode behaviour (CPU-only, Y-only search).

**Risks & mitigations**

- *Edge variability:* add heartbeat check to ensure edge nodes report telemetry before accepting workloads.
- *RL instability:* keep policy evaluation offline until replay buffer shows stability.

### Phase 5 – Tooling & Memory Agents

**Objectives**

- Publish LangChain/LlamaIndex adapters and a WASM retriever (progressive, opt-in).
- Document orchestrator knobs: `CTX_STORE=memvid`, build tag usage, CLI toggles.
- Integrate with Memory Agent interfaces so long-term chat storage flows into Memvid.

**Deliverables**

- Adapter packages with quickstart examples.
- Updated ops guide for enabling Warp-Core in staging.
- SpongeAdapter sketch for streaming conversations into Memvid.

**Risks & mitigations**

- *API churn:* version adapters and keep compatibility table with Memvid format revisions.
- *Agent misrouting:* provide contract tests for LongTermMemory.Query semantics.

### Phase 6 – Tests, Metrics, and Release Gating

**Objectives**

- Run full benchmark harness (HotpotQA, NQ) with Warp-Core on/off comparisons.
- Track Recall@K, p95 latency, tokens/Joule, and storage footprint deltas.
- Maintain CI coverage: docs-only PRs can run `make test-quick`, feature branches must use `make test` and `make static`.

**Deliverables**

- Dashboard panels for key metrics; regression alerts tied to Recall@K and energy usage.
- Release checklist ensuring documentation, changelog, and backlog updates (per `AGENTS.md`).

**Risks & mitigations**

- *Metric drift:* enforce baseline snapshots; fail release if Recall@K loss > 2 %.
- *CI fatigue:* keep long-running benchmarks in nightly jobs with manual trigger for PR validation.

## 4. Dependencies and Interfaces

- `pkg/contexttree` for √N traversal and cache hints.
- `pkg/honeybadger` for energy telemetry and scheduling hooks.
- `retriever` service behind `warp_core` build tag.
- Existing RedisSearch indices for comparison and fallback.
- Optional CGO path to `memvid-rs` for GPU acceleration.

## 5. Observability & Ops

- Expose `warp_store_queries_total`, `warp_store_decode_seconds`, and `warp_cache_preload_seconds` counters/histograms.
- Emit NVML-derived metrics when GPU decode path is active; include mode labels (Y-only vs refined).
- Provide CLI commands: `fluxibri warp encode`, `fluxibri warp verify`, `fluxibri warp vacuum` for maintenance.
- Wire alerts when fallback usage exceeds threshold, signalling Warp-Core instability.

## 6. Compliance with Existing Backlog

Cross-check the active backlog (`docs/general/backlog.md`, "Warp-Core GPU Decode Plan") before entering each phase. Reuse any ready-made tasks (e.g., nvJPEG integration) and update statuses to avoid duplicate planning threads.

## 7. Next Steps

1. Finalise `pkg/warpstore` interface scaffolding and land encode/decode unit tests.
2. Draft pseudo-code for KV preload hook in `pkg/llm_service` (store separately until design review).
3. Schedule a benchmark dry-run on the smallest Memvid dataset to validate toolchain.
4. Keep RedisSearch the production default until Phase 6 exit criteria are satisfied.

**Takeaway:** This conservative plan keeps Warp-Core incremental, observable, and reversible. Each stage can ship in its own PR with clear fallback paths, letting us harden the memory stack without jeopardising current workloads.
