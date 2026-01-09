---
title: "# 1. Goals"
updated: 2026-01-09
---

*A focused hover lays out every glide path before Warp-Core goes live.*

# # 1. Goals

-   Activate Warp-Core (Memvid + YCbCr compression) in staged
    environments without disrupting RedisSearch fallbacks.
-   Capture the hardware matrix (CUDA/NVDEC, VAAPI/QSV, AMF) and the
    build tags that enable each path.
-   Provide repeatable validation: benchmarks, energy telemetry, recall
    checks, and rollback.

# # 2. Prerequisites

  ---------------------------------------------------------------------------
  Area                    Requirement                 Notes
  ----------------------- --------------------------- -----------------------
  Hardware                GPU with vendor drivers     Detect via
                          (NVIDIA CUDA ≥12, Intel     `nvidia-smi`, `vainfo`,
                          oneVPL/QSV, AMD AMF) or     or `qsvinfo`.
                          CPU-only fallback           

  OS deps                 FFmpeg ≥6 with hwaccel      Quickstart now installs
                          support, pkg-config         FFmpeg; add
                          toolchain, optional         `build-essential` on
                          nvJPEG/cuFFT                Debian/Ubuntu.

  Go build tags           SIMD/CGO tags enabled as    See §3.
                          needed                      

  Environment             `.env` entries              Keep RedisSearch
                          `CTX_STORE=warp`,           available until rollout
                          `WARP_MP4_ENABLED=1`,       gates pass.
                          `MEMVID_ENERGY_MONITOR=1`   
                          for telemetry               
  ---------------------------------------------------------------------------

# # 3. Build Modes and Tags

  -----------------------------------------------------------------------
  Tag                     Purpose                 Platform
  ----------------------- ----------------------- -----------------------
  *(default)*             Pure Go fallback        Any
                          (unrolled L2/SAD,       
                          ffmpeg CLI via exec)    

  `memvid_simd`           SSE2 kernels for SAD/L2 amd64 with SSE2 (all
                                                  modern x86)

  `memvid_avx2`           AVX2 kernels for SAD/L2 amd64 (GOAMD64≥v3)
                          (highest throughput)    

  `memvid_neon`           ARM64 NEON kernels      arm64

  `memvid_cuda`           CUDA zero-copy decode   NVIDIA GPUs
                          probe                   
                          (`memvid_hwprobe`)      

  `memvid_vaapi`          VAAPI zero-copy decode  Intel/AMD iGPUs
                          probe                   

  `memvid_qsv`            Quick Sync decode probe Intel QSV

  `memvid_npp`            CUDA NPP distance       NVIDIA GPUs
  *(planned)*             kernels                 
  -----------------------------------------------------------------------

**Examples**

``` bash
# CPU fallback benches
go test -bench Dist -benchmem ./pkg/memvid

# AVX2 hot path
CGO_ENABLED=1 go test -tags memvid_avx2 -bench Dist -benchmem ./pkg/memvid

# CUDA hw probe
CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe
./memvid_hwprobe --device=cuda shard.mp4
```

# # 4. Enablement Checklist

1.  **Configure environment**

    - `.env`: `CTX_STORE=warp`, `WARP_MP4_ENABLED=1`,
        `MEMVID_ENERGY_MONITOR=1`, `MEMVID_ENERGY_SOURCE=auto`.
    - Optional: `FFMPEG_SHARD_ARGS="-preset p1 -rc constqp -qp 24"`,
        `FFMPEG_SHARD_FASTSTART=1`.

2.  **Rebuild binaries**

    - Default CPU path: `go build ./cmd/fluxibri`.
    - Hardware path:
        `CGO_ENABLED=1 go build -tags "memvid_avx2 memvid_cuda" ./cmd/fluxibri`
        (adjust per host).

3.  **Run context builder**

    - `go run ./cmd/context_builder --memvid` (honours `CTX_STORE`).
    - Verify output: MP4 shard + `.warp.y.bin` parity files.

4.  **Smoke tests**

    - Decode fps:
        `go build ./cmd/memvid_smoke && ./memvid_smoke --device=cuda shard.mp4`.
    - HW probes: `./memvid_hwprobe --device=vaapi shard.mp4` (per host
        type).
    - Fallback retrieval:
        `go test ./pkg/warpstore -run TestStoreMemvidFallback`.

5.  **Benchmarks & profiling** (§5, §6).

6.  **Update dashboards** (Prometheus scrape, Grafana panels) and alert
    rules.

7.  **Rollout flags**

    - Stage rollouts with feature flag (e.g.,
        `warp_core_enabled=true`) via orchestrator config.
    - Keep RedisSearch hot until Recall@10 & p95 latency meet gating
        criteria.

# # 5. Benchmarks & Validation Flow

  --------------------------------------------------------------------------------------------------------------------------------------
  Tool                    Command                                                                                Purpose
  ----------------------- -------------------------------------------------------------------------------------- -----------------------
  Distance microbench     `go test -bench Dist -benchmem ./pkg/memvid`                                           Validate SIMD/Go
                                                                                                                 fallbacks; inspect
                                                                                                                 ns/op, B/op.

  End-to-end bench        `go build ./cmd/memvid_bench && ./memvid_bench -mode decode --device=cuda shard.mp4`   Measure decode latency;
                                                                                                                 add `-energy auto` for
                                                                                                                 joules.

  Encode loop             `./memvid_bench -mode encode -encoder h264_nvenc`                                      Ensure NVENC/QSV/AMF
                                                                                                                 tuning works.

  Recall harness          `go test ./pkg/retriever -run BenchmarkWarpRecall`                                     Compare RedisSearch vs
  *(planned)*                                                                                                    Warp-Core recall.
  --------------------------------------------------------------------------------------------------------------------------------------

**Heatmap tips**

-   CPU: `perf stat -dd -- memvid_bench ...` to capture cache-miss and
    SIMD utilisation.
-   NVIDIA: `nvidia-smi dmon` for decoder util; Nsight Systems for
    NVDEC/Copy timelines.
-   Intel: `intel_gpu_top` for QSV decode util.
-   AMD: `rocminfo` + `perf` for AMF pipelines.

# # 6. Energy Telemetry & Observability

-   `MEMVID_ENERGY_MONITOR=1` enables sampling around build/load/search
    operations.
-   `MEMVID_ENERGY_SOURCE=auto|rapl|nvml|levelzero` chooses sensor;
    NVML/Level Zero require build tags.
-   Prometheus metrics (already registered):
    - `memvid_operation_energy_joules{operation,status}`
    - `memvid_operation_duration_seconds{operation,status}`
-   Integrate with Honey Badger energy budget: map op energy to
    orchestrator `EnergyHint` (see Warp-Core energy integration doc).
-   The job HUD now shows the Warp fallback hop chain
    (e.g. `warp-core→redissearch`) and the reasons reported in
    `EnergyHint.fallbacks`, so operators can spot degraded retrieval
    paths without reading logs.

# # 7. Integration Plan & Timeline

  -----------------------------------------------------------------------
  Phase                   Status                  Next Actions
  ----------------------- ----------------------- -----------------------
  Preflight               ✔ SIMD kernels, NV12    Documented benches;
                          encoder, decode probes  hardware matrix
                          landed                  captured.

  Phase 1 (Persistence)   In progress             Finish `pkg/warpstore`
                                                  video backend
                                                  abstraction; migrate
                                                  residual storage.

  Phase 2 (GPU            Design                  Implement NPP kernels,
  decode/refine)                                  FAISS IVF-PQ sweep,
                                                  decode metrics.

  Phase 3 (Telemetry +    Planned                 Stream `EnergyHint` via
  Offload)                                        retriever, integrate
                                                  Honey Badger budgets.

  Rollout                 Planned                 Feature flags, canary,
                                                  dashboards, rollback
                                                  scripts.
  -----------------------------------------------------------------------

See
`docs/4_explanation/concepts/Warp_Core_Foundations_and_Implementation.md`
for the consolidated task breakdown and ownership map.

# # 8. Rollback & Support

-   **Fallback**: Set `CTX_STORE=redissearch` (or `warp_memvid=false`)
    and restart context builder; RedisSearch data remains intact.
-   **Artefact cleanup**: `warp encode --rollback` (planned) deletes MP4
    shards and restores plaintext residuals.
-   **Support scripts**: `scripts/warp/verify_memvid.sh` (checksum
    parity), `scripts/warp/profile_decode.sh` (perf + nvprof harness).
-   **Reporting**: Update backlog (`docs/general/backlog.md`) and
    changelog per `AGENTS.md` when enabling or disabling Warp-Core in
    environments.

**Takeaway:** With tagged builds, smoke benches, and energy-aware
telemetry, Warp-Core can be rolled out incrementally while preserving
RedisSearch as a safety net.
