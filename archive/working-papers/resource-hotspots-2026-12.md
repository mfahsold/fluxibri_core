---
title: Resource footprint and tuning
description: Measured RAM and compute profile of Fluxibri's local workers and runtime paths, with stability, security, and performance controls.
updated: 2026-12-25
---

> **Archived working paper (2026-12).** Table 1 was superseded by newer fleet measurements and Sections 2–4 were merged into the live hardware reference.
> Use [Runtime Bounds, Security Controls & Tuning Levers](../../docs/models.md#runtime-bounds-security-controls-tuning-levers) instead.

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Performance</div>

# Resource footprint and tuning

Measured RAM and compute profile of Fluxibri's local workers and runtime paths, with stability, security, and performance controls.

</div>

<span class="fx-part-badge">Part 1 · Footprint at a glance</span>

Fluxibri keeps idle memory and standby draw near zero across 14+ worker ports by putting bare-metal Rust standby proxies (`fluxibri-on-demand`) in front of heavy model processes and running native binaries (`fluxibri-gate`, `fluxibri-ax-vision`) on constrained edge boards.

Every measurement below names its reference host and model pack per project convention.

## 1. Model weights and worker memory

| Component | Reference host | RAM (idle / resident) | CPU (idle) | Notes |
|---|---|---|---|---|
| Gemma 4 12B (`workers/apple-vision`, `:8090`) | Mac M2 Pro 16 GB | ~6.8 GB (when warm) | ~0 % | Unified Unsloth Core MLX text + vision worker behind `:8090` on-demand proxy |
| SmolSwarm 9B (`workers/gguf-text`, `:8095`) | Mac M2 Pro 16 GB | ~9.6 GB (when warm) | ~0 % | Optional multi-agent worker; stop when idle so it does not compete with MLX |
| MFLUX `flux2-klein-4b` (`workers/apple-image`, `:8094`) | Mac M2 Pro 16 GB | ~4 MB (lazy) | ~0 % | Weights loaded on demand per render |
| Pixel-art worker (`workers/pixelart`, `:8096`) | Local image host | Low idle | ~0 % | Base renderer invoked per request |
| Qwen 3.5 4B (`UD-Q4_K_XL`, `llama.cpp` CUDA `:8080`) | Jetson Orin Nano Super 8 GB | 2.8 GiB weights (~920 MiB free RAM, 0 swap) | Low | Two 16 K context slots (`--ctx-size 32768 --parallel 2`, `-fa on`) |
| Qwen 3.5 4B (`Q4_0`, 3-HTP `:8087`) | ThinkPad T14s 32 GB | 2.5 GiB (when warm) | ~0 % | Three virtual Hexagon HTP v73 sessions (`-ts 3,3,2`); 16 K context |
| Qwen 3.5 9B (`Q4_K_M`, 4-HTP `:8098`) | ThinkPad T14s 32 GB | 5.3 GiB (when warm) | ~0 % | On-demand 4-session Hexagon HTP v73 lane (`-ts 3,3,3,2`); stopped after 900 s idle |
| Qwen4-35B-A3B (`AD-IQ2-Quality-v3`, `:8089`) | ThinkPad T14s 32 GB | 17 GiB core + 5.4 GiB lazy NVMe PLE mmap | Low | Stopped at boot; 85.75 % top-1 vs BF16, woken on demand |
| Qwen4-35B-A3B (`Tarkh-v2-M` + `DFlash2`, `:8191`) | Dedicated Pi 5 16 GB | 13.3 GiB (when warm) | ~0 % | Adaptive speculative decoding (`quanta_core` behind `:8191` proxy; 27 W under load) |
| Native NPU vision (`fluxibri-ax-vision`, `:8082`) | Raspberry Pi 5 + AX8850 | **528 KiB** idle (**608 KiB** warm) | ~0 % | Direct Rust FFI to `libax_engine.so` (replaces 21.3 MiB Python worker; 25.7 ms cold boot) |
| Voice chain (Vosk + Qwen 3.5 4B + TTS) | Pi 5 + Jetson | 3.2 GB + 2.8 GiB + 19.5 MB | Low | Split placement across Pi 5 audio and Jetson CUDA brain |
| On-demand standby proxy (`fluxibri-on-demand`) | Linux ARM64 (`musl`) / macOS ARM64 | **0.44–0.55 MiB** (`musl`) / **0.6–1.7 MiB** (macOS) | ~0 % | Direct static-musl / Mach-O proxy per channel (vs ~19–21 MiB Python stdlib); ~0.20 ms `/healthz` probe |

See [Hardware, models and measurements](../../docs/models.md) for latency, throughput, and energy runs.

---

<span class="fx-part-badge">Part 2 · Runtime bounds & operator levers</span>

## 2. Resource-heavy runtime paths

| Path | Primary resource | Bound / mitigation |
|---|---|---|
| `workers/apple-vision` (Unsloth Core MLX) | Resident RAM | Single active sequence, bounded KV cache (`--max-kv-size 8192`), unloaded after idle window |
| `workers/gguf-text` (`llama-server`) | Resident RAM | Opt-in service; stop when not running multi-agent swarms |
| `workers/apple-image` (MFLUX) | GPU / RAM during render | Lazy load per request; 600 s ceiling; mutual exclusion with concurrent heavy loads |
| `workers/sand3d` (Blender in Docker) | CPU + temp RAM | Hard container caps: 2 CPUs, 1.5 GiB RAM, 96 PIDs, 130 s timeout, `--max-inflight 1` |
| `fluxibri-on-demand` (standby proxy) | Resident RAM across 14+ standby ports | Bare-metal static-musl / Mach-O binary (`0.44–1.7 MiB` per port); `workers/on_demand.py` remains alongside for stdlib rollback |
| `harness/swarm.py` | Subprocesses + Git worktrees | Budget-gated runs (default 1800 s) routed exclusively through Powergate |
| `powergate/` / `rust-gate/` context checks | Short HTTP probe | Bounded by per-channel `context_window`, native worker token count, and margin check |
| `fluxibri/store.py` (SQLite) | Disk I/O | WAL mode with bounded local storage |

## 3. Stability and security controls

- **Fail-closed gate:** uncertain, stale, or missing power telemetry always produces an explicit refusal (`503` / `429` with `Retry-After`).
- **Atomic host-group reservations:** concurrent requests sharing a physical device respect combined draw (`draw_w`) and `max_inflight` slots; voice sessions hold time-bounded leases.
- **Bounded request surfaces:** image and `model3d` endpoints require loopback clients; Sand3D renders run offline (`--network none`, `--read-only`, `--cap-drop ALL`, UID/GID `65532`) with GLB/PNG validation.
- **Constant-time bypass checks:** optional `BYPASS_TOKEN` comparison uses `hmac.compare_digest` (and constant-time byte comparison in `rust-gate`); channel tables are validated before binding a port.

## 4. Tuning levers

- **KV cache & attention:** configure `--max-kv-size` on MLX (`8192` default) and quantized KV (`q8_0`) + flash attention (`-fa on`) on GGUF workers.
- **On-demand heavy workers and co-residency:** keep optional large packs (`gguf-text`, `qwen4-35b-a3b`) behind `fluxibri-on-demand` so they sleep at `~0.5 MiB` when unused. On a 16 GiB Mac, do not keep Gemma 4 12B MLX (~6.8 GB) and SmolSwarm 9B GGUF (~9.6 GB) resident simultaneously — stop or unload one backend before waking or benchmarking the other.
- **Context fit:** declare `context_window` per channel so Powergate caps completion room or reroutes oversized prompts to a wider peer before a worker silently truncates them.
- **Retry pacing:** Powergate returns `Retry-After` guidance (120 s interactive, 900 s background, 300 s scarcity) so schedulers and external consumers back off cleanly instead of polling.
