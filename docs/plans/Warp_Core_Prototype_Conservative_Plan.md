---
title: "Warp-Core Prototype Conservative Plan"
summary: Stepwise implementation roadmap for the Warp-Core memory stack with guarded rollouts.
updated: 2026-10-23
---

# Warp-Core Prototype Conservative Plan

*A measured build to keep the stack green while we stretch context horizons.*

## Context and Goals

Warp-Core extends Fluxibri's memory layer to manage very large contexts with minimal risk. We prioritize:

- Reusing the existing Go/C foundations and falling back to the current RedisSearch path whenever the experimental store is unavailable.
- Keeping tests green between phases by landing functionality behind build tags or feature flags (`CTX_STORE=memvid`, `warp_core`).
- Capturing metrics (recall@K, latency, tokens per joule) so we can justify a future default switch to Warp-Core.

## Guiding Principles

1. **Small, verifiable steps.** Each phase ships in its own PR sequence with end-to-end smoke coverage before we proceed.
2. **Instrumentation first.** We log latency, recall, energy and cache utilisation from the start so later RL/offloading work has clean baselines.
3. **Graceful degradation.** RedisSearch remains the fallback index until Memvid is feature-complete and battle-tested.
4. **Documentation parity.** Every shipped phase updates operator docs, changelog, and backlog, avoiding divergence between code and guidance.

## Phase 1 — Persistent Memvid Vector Store

### Objectives

- Implement `pkg/warpstore` to encode embeddings as YCbCr video frames ("Memvid").
- Store PCA-projected Y components in-memory, with Cb/Cr residuals persisted as MP4 frames for compression.
- Provide offline encoders (PNG initially, optional FFmpeg-backed MP4 later) and online retrieval hooks.

### Key Workstreams

- Finish the PCA split + index stub: compute PCA, persist basis, map Y components to float arrays.
- Encode residuals: start with PNG frames (no QR dependency), prepare CGO shims for future `memvid-rs` integration.
- Retrieval API: expose `Store.Query()` (Y-only ANN) and `Store.Retrieve()` (decode Cb/Cr as needed).
- Tooling: CLI utility to pack embeddings into video assets; unit tests for encode/decode parity.

### Risk Mitigations

- Feature-flagged via `CTX_STORE=memvid`; fallback to RedisSearch on read or decode errors.
- Sequential write path ensures deterministic on-disk layout; no external DB needed.
- Early benchmarks on a known dataset (e.g., HotpotQA subset) to confirm <2% recall drop vs. baseline.

## Phase 2 — Context Selection and Compression

### Objectives

- Implement Top-k retrieval using Y components with conservative over-fetch (≈3×k) before refinement.
- Decode Cb/Cr only for top candidates requiring higher fidelity similarity checks.
- Introduce conversation/document summarisation routines to prune stale context.

### Key Workstreams

- Extend the `warp_backend` build-tagged retriever to load Memvid indexes and call a light embedding model (PhiMini or equivalent).
- Implement √N context trees: keep hot summaries in RAM; lazily expand cold leaves from disk when similarity drops below τ.
- Add automated dialogue condensation: after N turns, summarise history with the LLM and keep summary + last few turns.
- Instrument recall@K, latency, and RAM usage across HotpotQA/NQ harnesses.

### Risk Mitigations

- Maintain RedisSearch path as the default until recall targets hold across benchmarks.
- Ship compression heuristics behind configuration (e.g., summarisation cadence, τ threshold) with safe defaults.
- Avoid GPU dependencies for phase validation; CPU-only decoding via FFmpeg keeps CI portable.

## Phase 3 — KV-Cache Management and Prompt Routing

### Objectives

- Preload retrieved context into the model KV-cache before user prompts to avoid redundant transformer passes.
- Enforce per-session cache limits and expose hooks for future RL-driven policies.
- Introduce deterministic prompt routing to select specialised prompts or bypass Warp-Core for trivial queries.

### Key Workstreams

- Implement the KV preload hook that tokenises retrieved chunks and seeds the cache (where backend supports it).
- Add cache scoping per session and eviction heuristics (LRU + TTL) to prevent runaway memory use.
- Define prompt routing rules (if/else or tags) covering knowledge queries, code assist, and simple chit-chat bypasses.
- Collect cache hit/miss metrics and prompt routing decisions for observability.

### Risk Mitigations

- Guard KV preload behind capability checks so models without cache APIs fall back gracefully.
- Provide operator controls for cache size and eviction policy; expose metrics to Prometheus.
- Keep routing deterministic until we validate behaviour; no ML-based router yet.

## Phase 4 — Dynamic Offloading and RL-Friendly Scheduling

### Objectives

- Extend Honey Badger/Pebble Scheduler to choose CPU vs. GPU decoding based on energy and load budgets.
- Log sufficient telemetry (latency, energy, quality) to train RL policies later.
- Add simple heuristics (battery thresholds, NVML watt caps) to switch between full decode and Y-only search.

### Key Workstreams

- Integrate NVML or OS sensors to capture power draw; surface data to the scheduler.
- Implement multiplicative-weights-style heuristics that prioritise high-value queries for GPU resources.
- Persist decision logs (input context, action taken, outcome metrics) for future RL agents.
- Wire scheduler controls into Honey Badger and ensure deterministic behaviour under load.

### Risk Mitigations

- Default to CPU-only search when telemetry is missing or policies disagree.
- Keep all heuristics reproducible (configurable thresholds, no randomness).
- Provide manual override so operators can force full decode during incident response.

## Phase 5 — Tooling Integration and Memory Agents

### Objectives

- Wire Warp-Core into the orchestrator, exposing configuration flags and documentation for operators.
- Provide adapters for LangChain, LlamaIndex, and internal agents so Warp-Core feels like a standard vector store.
- Support optional graph-backed retrieval (GraphRAG) without forcing it on minimal deployments.

### Key Workstreams

- Implement `LongTermMemory.Query()` adapters and document the API in developer guides.
- Add LangChain/LlamaIndex retriever shims and draft a WASM retriever concept for browser clients.
- Update operator docs (Quickstart, env flags) to describe enabling Warp-Core (`CTX_STORE=memvid`).
- Explore SpongeAdapter to persist chat transcripts into Memvid and surface graph views for agents.

### Risk Mitigations

- Keep adapters optional packages to avoid pulling heavy dependencies into the core binary.
- Ensure orchestrator routing can toggle between RedisSearch and Warp-Core per-request.
- Feature-gate graph integration until Memgraph/Neo4j backends pass reliability checks.

## Phase 6 — Testing, Metrics, and Rollout Criteria

### Objectives

- Define success metrics: recall@K targets, p95 latency budgets, tokens-per-joule improvements.
- Run the benchmark harness comparing Warp-Core vs. RedisSearch on representative datasets.
- Plan staged rollout (opt-in → beta → default) based on telemetry and operator feedback.

### Key Workstreams

- Automate benchmarks (HotpotQA, Natural Questions) as part of nightly CI, capturing deltas over time.
- Maintain dashboards for recall, latency, cache hit rate, and energy consumption.
- Update documentation (operator guides, backlog) whenever phases complete.
- Capture follow-up ideas (Infini-Attention, extended context architectures) in `docs/FUTURE_IDEAS.md`.

### Exit Criteria

- Warp-Core matches or beats RedisSearch on recall@K with ≤5% latency regression at target load.
- Operators can enable/disable Warp-Core via configuration without redeployments.
- Documentation, changelog, and backlog entries reflect the shipped capabilities.

## Current Dependencies and Open Questions

- Confirm availability of FFmpeg/CGO toolchains in CI for future MP4 encoding.
- Validate that the embedding model (PhiMini or successor) meets latency budgets on CPU.
- Assess risk of PCA basis drift when new embeddings are appended; plan re-training cadence.

## Suggested Next Steps

1. Land Memvid encode/decode skeleton with unit tests (Phase 1).
2. Add benchmark harness targets and capture baseline metrics.
3. Draft the KV-cache preload interface and evaluate backend compatibility before implementing caching logic.
4. Identify documentation owners for each phase to ensure rollout notes stay fresh.

## References and Further Reading

- Zhang et al., 2024 — Transformer context filtering via selective attention heuristics.
- Zhu et al., 2025 — Prefix-prefilling and KV-cache reuse for faster inference.
- Xu et al., 2025 — RL-guided offloading for resource-aware LLM serving.
- Honey Badger & Pebble scheduler design notes within the Fluxibri repository.

Takeaway: This roadmap lets us grow Warp-Core from a cautious Memvid-backed retriever into a fully fledged, energy-aware long-term memory service while keeping existing workloads stable.
