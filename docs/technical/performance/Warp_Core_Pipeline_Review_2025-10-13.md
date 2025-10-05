---
title: "Warp-Core Pipeline Review"
summary: Analysis of ingestion, rebuild, and retrieval flows plus actionable refactoring TODOs for DRY energy and refinement logic
updated: 2025-10-13
---

## Overview

Warp-Core combines aggressive compression (PCA → YCbCr, DCT/quantised residuals) with multi-stage retrieval (Y prefilter, PQ/AVQ refinement, GPU-backed YCbCr decode) and energy-aware orchestration. The happy-path pipeline covers three areas:

- **Ingestion**: batch PCA (mean + `u1..u3`), MemVid residual encoding, Y-index/IVF build, √N context tree, optional PQ/AVQ codebooks.
- **Incremental updates**: reuse existing PCA bases, extend residual archives and caches, append Y values, and integrate new vectors into IVF/context tree while monitoring drift.
- **Retrieval**: query projection, coarse Y search, staged refinement (PQ → AVQ → YCbCr) governed by adaptive τ thresholds and the energy supervisor.

The current implementation achieves the documented recall/QPS goals but repeats several concerns across packages. Consolidating these will reduce maintenance overhead and unlock further performance passes.

## DRY Audit Highlights

- **PQ candidate scoring duplicated** (`pkg/warpstore/query/hybrid.go:141`, `pkg/warpstore/query/query.go:192`): identical loops/structs should share a helper.
- **Energy-mode handling is scattered** (`HybridRefiner.computeIntermediateSize`, `ThreeStageRefiner.SetEnergyMode`, `AdaptiveThreshold.SetEnergyMode`, `store.adjustCandidateMultiplier`), each trimming and lowercasing strings independently.
- **Three-stage multipliers** are defined twice (constructor and setter) and risk diverging.
- **pair + sort boilerplate** recurs in multiple refiners (PQ, AVQ, hybrid).

## TODOs

1. **Centralise PQ scoring** ✅ `rankCandidatesByPQ()` now handles candidate ranking for both `Refiner` and `HybridRefiner`, avoiding code drift and paving the way for future SIMD/BHeap optimisations.
2. **Energy profile helper (partial)**: introduce a single normalisation helper for query components (implemented in this change). Next step is to hoist a shared profile struct consumed by store/query packages.
3. **Three-stage multiplier resolver**: move mode→multiplier mapping into one function reused by `NewThreeStageRefiner` and `SetEnergyMode`.
4. **Candidate ranking utility**: create a small internal generic or function to handle the `pair{id, dist}` pattern with optional top-k heap.
5. **Store-level energy integration**: once profile helper exists, refactor `pkg/warpstore/store.go` to depend on it and eliminate ad-hoc string handling.

## Status

- ✅ Energy normalisation helper added for query refiners (see `pkg/warpstore/query/energy_mode.go`).
- ✅ PQ scoring centralised via `rankCandidatesByPQ()` (see `pkg/warpstore/query/pq_rank.go`).
- ⏳ Remaining tasks tracked in this document and the backlog; focus next on energy profile wiring within `Store`.

Keep referencing `AGENTS.md` when raising PRs touching these surfaces so the canonical rules remain enforced.
