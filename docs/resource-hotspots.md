---
title: Resource footprint and tuning
description: Measured RAM and compute profile of Fluxibri's local workers and runtime paths, with stability, security, and performance controls.
updated: 2026-12-24
---

# Resource footprint and tuning

Inventory of Fluxibri's most resource-intensive workers and runtime paths, with
measured memory footprints (host and model pack noted per project convention)
and the levers available to keep idle cost low.

## 1. Model weights and worker memory

| Component | Reference host | RAM (idle / resident) | CPU (idle) | Notes |
|---|---|---|---|---|
| Gemma 4 12B (`workers/apple-vision`, `:8090`) | Mac M2 Pro 16 GB | ~6.8 GB | ~0 % | Unified MLX text + vision worker |
| SmolSwarm 9B (`workers/gguf-text`, `:8095`) | Mac M2 Pro 16 GB | ~9.6 GB | ~0 % | Optional multi-agent worker; stop when idle |
| MFLUX `flux2-klein-4b` (`workers/apple-image`, `:8094`) | Mac M2 Pro 16 GB | ~4 MB (lazy) | ~0 % | Weights loaded on demand per render |
| Pixel-art worker (`workers/pixelart`, `:8096`) | Local image host | Low idle | ~0 % | Base renderer invoked per request |
| Gemma 4 E2B (`llama.cpp`, `:8080`) | Jetson Orin Nano 8 GB | 2.5 GiB | Low | Two 20 K context slots |
| Qwen4-35B-A3B (`:8089`) | ThinkPad T14s 32 GB | 11.5 GB lazy (24.5 GB full) | Low | Stopped at boot; started on demand |
| LFM3-1.7B (`:8087`) | ThinkPad T14s | 1.0 GiB | ~0 % | Hexagon NPU accelerated |
| Qwen3-8B (`:8098`) | ThinkPad T14s 32 GB | 4.68 GiB (3-session NPU) | ~0 % | On-demand Hexagon NPU lane; stopped after 900 s idle |
| Voice chain (Vosk + Gemma E2B + TTS) | Pi 5 + Jetson | 3.2 GB + 2.5 GiB + 19.5 MB | Low | Split placement across devices |
| On-demand worker proxy (`fluxibri-on-demand` via `workers/on_demand.py`) | Mac Apple Silicon (arm64, macOS) | 1.7 MiB (Rust) vs 19.3 MiB (Python 3.9 stdlib) | ~0 % | Resident standby proxy per on-demand channel; 200 sequential `/healthz` probes in 40.4 ms (0.20 ms/probe) vs 58.2 ms (0.29 ms/probe) |

See [Hardware, models and measurements](models.md) for latency and energy runs.

## 2. Resource-heavy runtime paths

| Path | Primary resource | Bound / mitigation |
|---|---|---|
| `workers/apple-vision` (`mlx-vlm`) | Resident RAM | Single active sequence (`--max-num-seqs 1`), bounded KV cache |
| `workers/gguf-text` (`llama-server`) | Resident RAM | Opt-in service; stop when not running multi-agent swarms |
| `workers/apple-image` (MFLUX) | GPU / RAM during render | Lazy load per request; 600 s ceiling |
| `workers/sand3d` (Blender in Docker) | CPU + temp RAM | Hard container caps: 2 CPUs, 1.5 GiB RAM, 96 PIDs, 130 s timeout, `--max-inflight 1` |
| `workers/on_demand.py` -> `fluxibri-on-demand` | Resident RAM across 14+ standby ports | `os.execv` handoff replaces the ~19.3 MiB Python interpreter with a ~1.7 MiB Rust proxy (`FLUXIBRI_ON_DEMAND_PYTHON=1` restores stdlib Python) |
| `harness/swarm.py` | Subprocesses + Git worktrees | Budget-gated runs (default 1800 s) routed through Powergate |
| `powergate/` context checks | Short HTTP probe | Bounded by per-channel `context_window` and margin check |
| `fluxibri/store.py` (SQLite) | Disk I/O | WAL mode with bounded local storage |

## 3. Stability and security controls

- **Fail-closed gate:** uncertain, stale, or missing power telemetry always
  produces an explicit refusal (`503` / `429` with `Retry-After`).
- **Atomic host-group reservations:** concurrent requests sharing a physical
  device respect combined draw (`draw_w`) and `max_inflight` slots; voice
  sessions hold time-bounded leases.
- **Bounded request surfaces:** image and `model3d` endpoints require loopback
  clients; Sand3D renders run offline (`--network none`, `--read-only`,
  `--cap-drop ALL`, UID/GID `65532`) with GLB/PNG validation.
- **Constant-time bypass checks:** optional `BYPASS_TOKEN` comparison uses
  `hmac.compare_digest`; channel tables are validated before binding a port.

## 4. Tuning levers

- **KV cache & attention:** configure `--max-kv-size` on MLX (`8192` default)
  and quantized KV (`q8_0`) + flash attention (`-fa on`) on GGUF workers.
- **On-demand heavy workers and co-residency:** keep optional large packs
  (`gguf-text`, `qwen4-35b-a3b`) stopped when unused. On a 16 GiB Mac do not
  keep Gemma 12B MLX (~6.8 GB) and SmolSwarm 9B GGUF (~9.6 GB) resident at
  the same time; the resulting swap turns sub-second prefills into minutes.
  Stop or unload one backend before waking or benchmarking the other.
- **Context fit:** declare `context_window` per channel so Powergate rejects or
  reroutes oversized prompts before a worker silently truncates them.
- **Retry pacing:** Powergate returns `Retry-After` guidance (120 s interactive,
  900 s background, 300 s scarcity) so schedulers and external consumers back
  off cleanly instead of polling.
