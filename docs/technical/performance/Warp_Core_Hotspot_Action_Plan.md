---
title: "Warp-Core Hotspot Action Plan"
summary: Consolidated optimization plan linking review findings with benchmarks, highlighting weak spots and remediation owners.
updated: 2025-10-08
---

## Overview

This plan connects the latest Warp-Core review (GPU offloading, adaptive refinement, configuration knobs) with new benchmark data, documents current weak spots, and assigns ownership for remediation:

- **SIFT1M-backed micro-benchmarks** (`pkg/warpstore/store_sift_benchmark_test.go`) quantify CPU decode distance checks and SIMD helpers against realistic embeddings. Baseline (ARM64 T14s) numbers: `DecodeResidualsAndScore_SIFT1MSample` ≈ 220 µs/op, `ComputeDistances_SIFT1MSample` ≈ 144 µs/op at 1024 candidates.
- **User-flow integration test** (`pkg/warpstore/store_user_flow_test.go`) emulates ingest → save → load → query loops, validating metadata retrieval, refinement ordering, and token fetches.
- **Hotspot profiling** reveals remaining gaps: allocation churn in GPU paths, duplicate distance logic, and synchronous persistence checks.

### Status Snapshot

| Area | What changed | Remaining weak spot |
| --- | --- | --- |
| Distance helpers | Introduced pooled SIMD workspace (`distanceWorkspacePool`) to eliminate per-call allocations | GPU fallback still allocates in `decodeResidualsAndScore`; NVJPEG path untouched |
| E2E realism | SIFT1M user-flow test covers build→load→query behavior with metadata/token checks | Memvid segment contents not asserted; eco-mode path untested |
| Benchmarks | Real-world SIFT1M benchmarks unblock regression tracking | Only CPU measured; need GPU/NVJPEG metrics on capable runners |

## Immediate Actions (in progress)

1. **Distance helper pooling _(Owner: Warp-Core)_**
   - ✅ `distanceWorkspacePool` reuses SIMD buffers to trim per-query allocations.
   - 🔄 PENDING: apply similar pooling inside `decodeResidualsAndScore`/NVJPEG fast path and collapse the double iteration into a single pass.

2. **User-facing QA scaffolding _(Owner: Platform QA)_**
   - ✅ `TestWarpStoreUserFlow_SIFT1M` exercises ingest → save → load → query, plus metadata and token lookups.
   - 🔄 PENDING: add Memvid segment assertions (using lightweight fixture) and an eco-mode run to cover PQ-only shortcuts.

3. **Hotspot traceability _(Owner: Warp-Core PM)_**
   - 🔄 PENDING: Ensure backlog items (`WARP-17`, `WARP-18`, `WARP-20`, `WARP-21`) link back to this plan; reference it in upcoming changelog/PR templates for visibility.

## Next Optimization Targets

### Hybrid Strategy Decode Deferral (WARP-17 — Warp-Core)
- Split PQ and YCbCr stages so GPU residual decode runs only after PQ pre-selection (expect ≥70 % reduction in NVDEC calls in eco modes).
- Update `HybridRefiner` to accept staged inputs; add benchmarks comparing old/new decode counts under SIFT1M workloads.

### Unified Distance Computation Path (Warp-Core)
- Replace duplicated CPU/GPU loops with shared helpers (`ComputeDistances`) across `refineWithYCbCr`, `decodeResidualsAndScore`, and NVJPEG fused fast path.
- Benefits: consistent ordering, easier SIMD upgrades, less maintenance debt when integrating honey badger energy signals.

### Adaptive Candidate Multipliers (Orchestrator)
- Cache per-profile multipliers (`s.currentEnergyProfile` + `AdjustCandidateMultiplier`) to avoid recomputing in `Store.Query`.
- Adds headroom for ECO mode tweaks without inflating median latency.

### Persistence Fast Path (Platform Infra)
- Optional “fast-save” mode that defers checksum/hash verification until idle window, reducing `Save`+`Load` roundtrip time (currently ≈1.7 s of user-flow test).

### Telemetry & Honey Badger Hooks (Honey Badger + Warp-Core)
- Surface GPU load/thermal inputs from Honey Badger to `shouldUseGPU()` to improve live offloading decisions, aligning with review recommendations.
- Log candidate budgets and refinement strategy decisions in Prometheus counters for dashboard integration.

## Longer-term Items (Need scoping)

- **Graph/HNSW integration (WARP-19)**: revisit once hybrid decode deferral lands; reuse `graphFrontend` scaffolding from recent commits and benchmark against learned index modes.
- **Incremental PCA / streaming ingest**: explore sharded indices or secondary stores to complement the streaming PCA monitor and match review feedback on dynamic updates.
- **Memvid caching/compression**: extend residual cache logic to text segments; consider gzip/brotli storage for edge devices with constrained IO, as flagged under context storage improvements.
- **Energy-driven τ adjustments**: experiment with Honey Badger telemetry (GPU load, temperature) to bias τ and candidate budgets in real time, aligning with review suggestions on smarter offloading.

## How to Run the New Tests

```bash
export SIFT1M_PATH="$HOME/fluxibri_core/testdata/sift"  # or your dataset path
go test -bench=DecodeResidualsAndScore_SIFT1MSample -run=^$ ./pkg/warpstore -benchtime=100x
go test -bench=ComputeDistances_SIFT1MSample   -run=^$ ./pkg/warpstore -benchtime=100x
go test ./pkg/warpstore -run TestWarpStoreUserFlow_SIFT1M -count=1
```

These commands reflect the canonical Fluxibri workflow: build via quickstart, exercise Warp-Core in isolation, and validate regressions before shipping refinements.

## Open Inconsistencies to Address

| Area | Issue | Action |
| --- | --- | --- |
| GPU decode fallback | Still performs double iteration with map lookups in `decodeResidualsAndScore`; pooled workspace unused | Refactor to compute distances during residual fetch and reuse pooled buffers |
| Memvid integration | User-flow test does not assert segment payloads; eco-mode path untested | Add Memvid stub fixture and run test with eco energy profile |
| Benchmark coverage | Current benches CPU-only | Add GPU/NVJPEG variants behind build tags once hardware runners are available |
| Persistence latency | `Save`/`Load` block on checksum verification | Prototype deferred checksum (“fast-save” flag) and add regression timing to docs |
