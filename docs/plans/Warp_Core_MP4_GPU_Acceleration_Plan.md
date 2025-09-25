---
title: "Warp-Core MP4 + GPU Refinement Plan"
summary: Integration roadmap for 4:2:0 Memvid encoding, CUDA decode, and Top-k refinement telemetry.
updated: 2025-09-25
---
*A precise hum locks in the warp field before we light up the chroma stream.*

## 1. Intent and Scope

This plan details how Warp-Core upgrades from plaintext chroma segments to full MP4/4:2:0 persistence with GPU-accelerated refinement. It covers encoder plumbing, CUDA decode, retrieval updates, and observability. The scope spans Phase 1 (Memvid persistence) and Phase 2 (context refinement) of the broader Warp-Core roadmap while keeping Redis/Memvid fallbacks intact.

## 2. Architectural Targets

- **Memvid encode path** — Convert `warpstore` residual handling from base64 segments to NV12-fed, all-intra 4:2:0 MP4/AV1 containers using FFmpeg/nvcodec when available, with a pure-Go fallback (PNG → MP4 mux) for CI.
- **GPU decode path** — Add CGO bindings that batch-decode Cb/Cr frames via nvJPEG (or memvid-rs) and optionally run IDCT on the GPU using cuFFT; preserve CPU fallback with identical semantics.
- **Retrieval refinement** — Expand `Store.Query` results to 3×k candidates, decode chroma for the high-scoring subset, and compute vector similarity on the GPU/CPU path according to τ.
- **Telemetry & guardrails** — Log Recall@{5,10}, p95 latency, decode mode (CPU/GPU), τ decisions, and memvid integrity events. Integrate metrics into the Honey Badger dashboards.
- **Hardware video paths** — Align CLI/backends with NVENC/NVDEC, QSV/oneVPL, AMF/AMA, and Vulkan Video so encode/decode stays on-GPU regardless of vendor.

## 3. Work Breakdown

### 3.0 Recent Progress (2025-09-25)

- ✔ Landed SIMD distance kernels (Go fallback, SSE2, AVX2, NEON) behind build tags for Memvid refinement benches.
- ✔ Added CLI tooling: `memvid_smoke`, `memvid_bench`, `memvid_hwprobe` for decode/encode benchmarking and hardware probes.
- ✔ Captured Warp-Core integration workflow in `docs/technical/guides/Warp_Core_Integration_Guide.md` (env flags, build tags, validation flow).
- ⚙ In progress: abstracting `pkg/warpstore/video` to switch between plaintext residuals and MP4/NV12 video backends.

### 3.1 Foundation (Week 0)

| Task | Owner | Deliverable | Notes |
| --- | --- | --- | --- |
| FND-00 | Core | Minimal NV12 → all-intra shard encoder CLI wrapping ffmpeg | ✔ Landed (SHARD-01) — seed tests with neutral chroma fills. |
| FND-01 | Infra | Container image with FFmpeg + CUDA runtime; ensure CI mock for docs/tests | Use build tags `warp_ffmpeg` and `warp_cuda`. |
| FND-02 | Dev | Abstractions for encoder/decoder backends (`pkg/warpstore/video`) | Interface supports CPU (Go) + GPU (CGO). |
| FND-03 | DevOps | Secrets & config updates: `.env` flags (`WARP_MP4_ENABLED`, `CUDA_ENABLED`) | Update docs and sample env. |

### 3.2 Encoder Phase (Week 1)

| Task | Owner | Deliverable | Validation |
| --- | --- | --- | --- |
| ENC-01 | Dev | Implement YCbCr → planar frame builder with 4:2:0 downsampling | Unit tests on synthetic embeddings.
| ENC-02 | Dev | FFmpeg muxer (CGO) that stitches NV12 frames into all-intra MP4/AV1 segments per chunk | Golden-file test for output (NVIDIA + VAAPI fixtures).
| ENC-03 | QA | Update `pkg/warpstore` to stream MP4 segments, drop plaintext segments post-migration | `make test` + `warpstore verify` CLI.
| ENC-04 | Ops | Migration command (`fluxibri warp encode --rewrite`) with dry-run checksum report | Document rollback steps.

### 3.3 GPU Decode Phase (Week 2)

| Task | Owner | Deliverable | Validation |
| --- | --- | --- | --- |
| DEC-01 | Dev | CGO wrapper for nvJPEG batch decode (with pinned memory pool) | Bench compares GPU vs CPU decode throughput.
| DEC-02 | Dev | cuFFT-based IDCT or memvid-rs bridge; fallback to Go DCT when GPU unavailable | Unit test ensures fidelity ≤ 1e-4.
| DEC-02b | Dev | Device-agnostic decode wrappers (NVDEC, QSV, AMF, Vulkan Video) surfaced via ffmpeg CLI | Smoke tests on NVIDIA + Intel + AMD nodes.
| DEC-03 | QA | Telemetry counters (`warp_decode_seconds_bucket{mode}`) + NVML sampler wiring | Prometheus scrape + regression test.
| DEC-04 | Ops | GPU readiness probe to flip `CUDA_ENABLED` at runtime; fallback to CPU | e2e test toggles flag.

### 3.4 Retrieval Refinement Phase (Week 3)

| Task | Owner | Deliverable | Validation |
| --- | --- | --- | --- |
| REF-01 | Dev | Modify `Store.Query`/`RetrieveTokens` to pull 3×k, feed aggregate to refinement stage | Unit test ensures ordering.
| REF-02 | Dev | GPU distance kernel (CUDA or cuBLAS/NPP) computing cosine/L2 on decoded vectors | Bench harness with sample embeddings.
| REF-02b | Data | FAISS IVF-PQ/OPQ sweep on CUDA for Y-plane ANN; document Recall@M baseline | Dev dataset with regression plots.
| REF-03 | Data | Logging pipeline for Recall@{5,10}, p95 decode latency, τ hit rate | Grafana dashboard.
| REF-04 | QA | A/B harness comparing RedisSearch vs Warp-Core with GPU refine | HotpotQA dataset run.

### 3.5 Rollout & Ops (Weeks 4–5)

- `RC-01` Progressive rollout flag: stage → canary → production.
- `RC-02` Alerting: raise warnings if GPU decode fails >5 % of the time or Recall@10 drops >2 % from baseline.
- `RC-03` Documentation updates (Quickstart, AGENTS, ops guides) to reflect new flags and dependencies.
- `RC-04` Backfill: run `warp encode --rewrite` to convert existing plaintext segments; archive old artefacts for rollback.

## 4. Dependencies

- CUDA-capable hardware with nvJPEG/cuFFT libraries.
- FFmpeg (or GStreamer) with H264/H265 encoders; consider libaom for AV1 fallback.
- Memvid-rs crate for native GPU decode fast-path; ensure license compatibility.
- Honey Badger telemetry pipeline for NVML metrics.

## 5. Risks & Mitigations

| Risk | Impact | Mitigation |
| --- | --- | --- |
| GPU not present on edge nodes | Decode falls back to CPU, losing latency gains | Feature flag + runtime detection (RC-01). |
| FFmpeg dependency blow-up | Larger container size, licensing concerns | Keep CPU fallback pure-Go; gate FFmpeg via optional build tag. |
| Data corruption during MP4 migration | Retrieval downtime | Preflight checksums + `warp verify` command; keep plaintext backup until verification passes. |
| τ misconfiguration causing recall loss | Poor retrieval results | Continuous Recall@K logging + auto-threshold adjustments with guardrails. |

## 6. Instrumentation Blueprint

- **Prometheus metrics**
  - `warp_decode_seconds_bucket{mode="cpu|gpu"}`
  - `warp_refine_candidates_total{mode}`
  - `warp_tau_trigger_total{mode}`
  - `warp_recall_at_k{stage="baseline|gpu"}` (gauge updated from benchmark jobs)
- **Logs**
  - Structured log entries for encode/decode errors with segment IDs.
  - Per-query trace annotation: Y-distance, τ threshold, refine decision, elapsed decode time.
- **Dashboards**
  - GPU utilisation vs warp decode rate.
  - Recall@10 trend with baseline overlay.
  - p95 latency split by mode.

## 7. Immediate First Steps (This Sprint)

1. Land FND-02: introduce backend interfaces in `pkg/warpstore/video` with CPU stub.
2. Prototype ENC-01 in pure Go to unblock higher layers.
3. Stand up hardware surface matrix for DEC-02b (CUDA, QSV, VAAPI, AMF) and capture smoke-test scripts.
4. Add metrics skeleton (`warp_refine_candidates_total`) with CPU-only increments so telemetry contracts exist before CUDA lands.
5. Update backlog and changelog (per `AGENTS.md`) so work-tracking reflects this plan.

## 8. Definition of Done

- MP4/4:2:0 encode/decode path passes integration tests and `warp verify`.
- GPU refinement path demonstrably improves decode latency ≥5× on supported hardware.
- Recall@10 delta ≤2 % vs RedisSearch baseline on HotpotQA + internal datasets; metrics published.
- Documentation (`AGENTS.md`, Quickstart, ops guides) describes setup, feature flags, and rollback.
- Changelog/backlog entries capture the milestone, and Honey Badger alerts enforce stability.

**Takeaway:** By shipping backend interfaces, CPU fallbacks, and telemetry first, we can iterate toward full MP4 + GPU refinement without jeopardising production stability.
