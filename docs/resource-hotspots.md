---
description: "Strategic inventory of Fluxibri's most resource-hungry operations, with measured RAM and CPU, optimisation levers, and security and performance posture."
updated: 2026-12-18
---

# Resource hotspots

Strategic, structured inventory of the most resource-hungry operations in
Fluxibri, with measurements where available and optimisation levers. Numbers
carry host and pack per the documentation convention.

## 1. Model weights (RAM, resident)

| Component | Host | RAM idle | CPU idle | Notes |
|---|---|---|---|---|
| Gemma 4 12B (MLX, `:8090`) | Mac M2 Pro 16 GB | ~6.8 GB | ~0% | Unified text+vision; central, not droppable without quality loss |
| SmolSwarm 9B (llama-server, `:8095`) | Mac M2 Pro 16 GB | ~9.6 GB | ~0% | Optional; only for swarm/PxlTshirt tests; on-demand |
| MFLUX flux2-klein-4b (`:8094`) | Mac M2 Pro 16 GB | ~4 MB (lazy) | ~0% | Model loaded only on first request |
| Gemma 4 E2B (Jetson, `:8080`) | Jetson Orin Nano 8 GB | 2.5 GiB | varies | Two 20 K slots |
| Qwen4-35B-A3B (T14s, `:8089`) | ThinkPad T14s 32 GB | 11.5 GB lazy (24.5 GB total) | varies | Stopped at boot; on-demand |
| LFM3-1.7B (T14s NPU, `:8087`) | ThinkPad T14s | 1.0 GiB | ~0% | NPU-accelerated |
| Voice chain (Vosk + Gemma E2B + TTS) | Pi 5 + Jetson | 3.2 GB + 2.5 GiB + 19.5 MB | varies | Split placement |

## 2. Virtual machines (Fremdlast, not Fluxibri core)

| VM | RAM | CPU | Owner | Action |
|---|---|---|---|---|
| Colima (x86_64, QEMU) | 6–8 GB | 32–163% | PxlTshirt + SearXNG | Consider aarch64 (native, less RAM) after backup |
| Lixity VM (aarch64) | 6 GB | 65% | Lixity outreach + Postiz | User manages; Postiz can be retired |

## 3. Resource-hungry code paths

| Path | Resource | Notes |
|---|---|---|
| `workers/apple-vision` (mlx-vlm) | 6.8 GB RAM resident | Central; cannot be dropped without quality loss. On-demand start saves idle RAM. |
| `workers/gguf-text` (llama-server) | 9.6 GB RAM resident | Optional; stop when not testing. |
| `workers/apple-image` (MFLUX) | Model loaded per request | Already lazy; good. |
| `workers/sand3d` (Blender) | CPU + disk | Isolated renderer; only on demand. |
| `harness/swarm` | subprocess per member + worktrees | Budget-gated (default 1800 s). |
| `powergate` context counting | HTTP call to worker per request | Bounded by `context_window`; margin check. |
| `fluxibri/store` (SQLite) | Disk I/O | WAL mode; bounded. |
| `voice` chain | 3 separate workers | Placement core assigns; gate grants session. |

## 4. Stability optimisations

- **Lazy model loading** (image worker already does this; extend to mlx worker on-demand).
- **On-demand launchd** for heavy workers (smolswarm, mlx) instead of always-on.
- **Context windows** bounded per channel; margin check prevents overflow.
- **ThreadingHTTPServer** with bounded backlog; no unbounded queues.
- **Reservations** atomic per host group; voice lease with hard end.

## 5. Security posture

- Powergate fails closed (rule 2): uncertain signal → "no".
- Bypass token via `hmac.compare_digest` (constant-time).
- Channel validation before port open (`config.py`).
- No secrets in Git; `.env` is operator data.
- Worker endpoints loopback-only for image (127.0.0.1).
- Context counting validates input (no tools, no tool_calls).
- Model names validated (lowercase, bounded length).

## 6. Performance optimisations

- **KV cache**: mlx `--max-kv-size 8192` (configurable); q8_0 KV on GGUF.
- **Flash attention** on GGUF (`-fa on`).
- **Context fit**: per-channel `context_window` + margin; rejects oversized prompts.
- **Concurrent slots**: `--max-num-seqs 1` on mlx (single consumer); GGUF 2 slots default.
- **Image timeout**: 600 s (worker deadline 585 s).
- **Retry-After**: 120 s interactive, 900 s background, 300 s scarcity.

## 7. Recommended next steps

1. Stop smolswarm when not testing (9.6 GB free).
2. Evaluate on-demand mlx worker (saves 6.8 GB idle).
3. Backup Postgres/Redis before any Colima aarch64 migration.
4. Profile long-context prefill on T14s before window increase.
5. Add `--kv-bits` to mlx if memory pressure rises.
