---
title: "Warp-Core Refinement Strategy"
summary: Roadmap for integrating PQ/AVQ and exact vector reranking to lift recall beyond the current YCbCr-only refinement.
updated: 2025-10-03
---

## Motivation

Warp-Core's refinement step currently sorts candidates solely by distances in the three-channel projection produced during build (`pkg/warpstore/store.go:963`). The pipeline reconstructs a candidate's `Y`, `Cb`, and `Cr` values from the compressed store and omits the remaining embedding variance when ranking (`pkg/warpstore/store.go:1020`). While this keeps the rerank fast, it caps recall compared with state-of-the-art IVF-PQ pipelines that re-evaluate candidates with higher-fidelity vectors.

This note proposes two compatible refinement upgrades:

- Introduce Product Quantization (PQ) or Anisotropic Vector Quantization (AVQ) codes and use asymmetric distance computation during reranking.
- Optionally fall back to exact reranking with full embeddings for workloads that tolerate the additional memory/latency.

Both build on code that already exists in the repository (`pkg/warpstore/online_pq.go`, `pkg/warpstore/avq.go`) but is not wired into the search path.

## Current Constraints

- Build restricts the PCA stage to three components and writes only `Y`, `Cb`, `Cr` plus residual norms (`pkg/warpstore/store.go:336`).
- `Refine` retrieves Cb/Cr pairs from memvid or the local cache and scores candidates with 3D L2 distance (`pkg/warpstore/store.go:1034`).
- No structure stores PQ/AVQ codes or the original embeddings post-build; the `Decode` path reconstructs approximations from `Y`, `Cb`, `Cr` only (`pkg/warpstore/store.go:1709`).
- Online PQ and AVQ implementations expose encode/update/asymmetric distance helpers but remain unused by the store (`pkg/warpstore/online_pq.go:32`, `pkg/warpstore/avq.go:29`).

## Option A: PQ / AVQ-Based Refinement

### Build-Time Additions

1. **Train Codebooks**
   - Invoke `warpstore.NewOnlinePQ` (or `NewAVQ`) with the original embeddings before the PCA reduction to seed codebooks (`pkg/warpstore/online_pq.go:61`).
   - For OPQ, keep the rotation matrix and persist it alongside PCA components (`pkg/warpstore/online_pq.go:45`).
   - Consider residual training: use `E - YCbCr(E)` vectors as PQ input to focus codes on the lost variance.

2. **Persist Codes**
   - Extend `BuildWithOptions` to encode each embedding into an `M`-byte PQ code or `D`-byte AVQ code and store it in a new segment (e.g., append to `.warp.pq` or embed into gob metadata).
   - Update `Store` struct to hold code slices plus metadata (subquantizer count, centroid size). Ensure we do not regress the memvid pipeline.

3. **Telemetry**
   - Reuse existing metrics to track encode/update timings (`metrics.WarpPQEncodeDuration`, `metrics.WarpAVQEncodeDuration`).

### Query-Time Flow

1. **Lookup Table Preparation**
   - When `Refine` starts, precompute distance tables for the query: for PQ, `M × K` floats populated with `simd.EuclideanDistance` between the query's rotated sub-vectors and each centroid.
   - For AVQ, derive per-dimension scaling from stored `scales`/`offsets` and leverage `Avq.AsymmetricDistance` (`pkg/warpstore/avq.go:210`).

2. **Candidate Scoring**
   - Replace current 3D scoring loop with ADC: accumulate lookup entries per subquantizer code and fall back to Cb/Cr if codes missing.
   - Preserve the candidate multiplier (`candidateMultiplier := 5`) to ensure enough IDs reach the refined stage.

3. **Result Selection**
   - Sort candidates by the new distance and return the top `k`. If PQ/AVQ data absent (legacy stores), keep current behavior.

### Implementation Notes

- **Storage Footprint**: With `M=8`, `K=256`, codes cost 8 B / vector (vs. 60× compression already achieved). Estimate budget before enabling by default.
- **Concurrency**: PQ encoders maintain internal locks. When integrating, batch encode calls to amortize lock overhead.
- **Backwards Compatibility**: Version gob schema to skip PQ in older stores; detect availability via metadata flag.
- **Adaptive Modes**: Introduce `WARP_REFINER_MODE` env var (`ycbr`, `pq`, `avq`, `exact`) to toggle refinement path without rebuild.

### Validation

- Extend `tests/warp_sift1m_benchmark_test.go` to benchmark PQ refinement by comparing Recall@10 before/after (`tests/warp_sift1m_benchmark_test.go:105`).
- Add targeted unit test verifying ADC ordering using synthetic vectors.
- Update metrics dashboards with recall improvements.

## Option B: Exact Full-Vector Refinement

### Storage Strategy

1. Persist raw embeddings in a memory-mapped file or columnar chunk under `opts.SegmentDir`.
2. Maintain a lightweight index (offset table) to fetch a vector by ID quickly.
3. Provide build-time option `EnableFullVectors` to toggle storage to manage footprint (e.g., 128D×1M ≈ 0.5 GB).

### Storage & I/O Budget

- **Per-vector cost**: `dims × 4` bytes. Typical slices are 128D (512 B) for SIFT/SemEval style embeddings and 1536D (6.0 KB) for OpenAI-text models.
- **Corpus footprint**: 1M vectors ⇒ 0.49 GB (128D) or 5.9 GB (1536D). A 10M corpus would therefore require ~4.9 GB or ~59 GB respectively.
- **Candidate reads**: Refining `5×k` candidates (e.g., 500 when `k=100`) pulls ~256 KB per query at 128D or ~3.0 MB at 1536D when vectors are contiguous.
- **Throughput**: With memory-mapped chunks the OS page cache handles fan-in; assuming 100 queries/sec on 128D data the reread rate stays below 25 MB/s, within NVMe and main-memory limits. For 1536D vectors the same rate demands ~300 MB/s, which is still feasible on NVMe but benefits from NUMA-aware sharding.
- **Layout**: Store vectors in 4–8 MB stripes to align with OS readahead and avoid excessive page faults; keep offsets in a separate `[]uint64` table to support direct addressing.

### Refinement Flow

1. On query, fetch the raw vectors for the candidate IDs.
2. Compute exact L2/Cosine distance with SIMD kernels (reuse `pkg/warpstore/distance/simd`).
3. Return top `k` exact matches. Use PQ as a fallback when `EnableFullVectors` disabled.

### Considerations

- Higher memory and I/O cost; best suited for recall-critical workloads or smaller corpora.
- Offers ground truth for benchmarking PQ/AVQ paths (compare exact vs approximate distances during tests).

## Rollout Plan

1. **Phase 0 – Prototyping**
   - Feature-flagged PQ refinement with offline codebook training to confirm recall lift on SIFT1M.

2. **Phase 1 – Integration**
   - Merge PQ path, add telemetry, and expose configuration knobs.
   - Document operational playbooks (tuning `M`, `K`, candidate multiplier, `nprobe`).

3. **Phase 2 – AVQ + Exact Modes**
   - Evaluate AVQ benefits on semantically skewed datasets (text/image embeddings).
   - Implement exact refinement optional path; provide guidance on memory impact.

4. **Phase 3 – Dataset Expansion**
   - Introduce semantically meaningful benchmarks (beyond SIFT1M) and track recall improvements across modes.

## Open Questions

- Should PQ codes be trained on residual vectors or the full embeddings? Residual training may maximize complementarity with YCbCr.
- How to handle online updates (new embeddings) without full rebuild? Leverage `OnlinePQ.Update` (`pkg/warpstore/online_pq.go:164`) but monitor drift.
- What telemetry granularity is necessary to detect when PQ centroids need retraining?

---

This plan aligns with industry guidance on IVF-PQ refinement and leverages existing code paths to raise Warp-Core recall without discarding its compression-first design.
