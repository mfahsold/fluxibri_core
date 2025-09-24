---
title: CLI Reference
summary: Reference for core `fluxibri` commands and common flags.
updated: 2025-09-24
---

*A nimble hummingbird points to each useful command.*

## Core commands

- `fluxibri devstack` — start local development stack
  - Flags: `--debug`, `--dry-run`, `--auto-download`, `--build-images`, `--rebuild-binding`, `--backend <llama|bitnet>`
- `fluxibri dev-up` — start Redis and worker processes without containers
  - Flags: `--debug`, `--backend <llama|bitnet>`
- `fluxibri self-check` — verify Redis, Retriever (gRPC health) and Orchestrator (Ping)
- `fluxibri ask` — send a quick prompt through the Orchestrator
  - Flags: `--translate`, `--timeout <sec>`
- `fluxibri energy mode --mode <eco|balanced|performance>` — set the Orchestrator energy mode
- `fluxibri energy budget --set <value>` — push a new global power budget to Honey Badger
- `fluxibri wol --mac <MAC> --ip <IP>` — send a magic packet via Orchestrator to wake a worker

## Backends

- Default backend: `llama` (llama.cpp CPU/GPU path)
- CPU-first draft: `bitnet` (requires `-tags=bitnet` when building Go programs)
- Override per command with `--backend`, or via env var `FLUXIBRI_BACKEND`.
  - External BitNet CLI streaming when `BITNET_CLI` is set (optional `BITNET_STDIN=1`).

## Environment notes

- `WORKER_THREADS` influences CPU backends. Workers set `GOMAXPROCS`, `OMP_NUM_THREADS` and `GGML_N_THREADS` to this value for predictable core usage.
- `CTX_STORE` orders the retriever backends (`warp` → `memvid` → `redissearch` by default); set `memvid` or `redissearch` to pin a specific path.

Takeaway: Keep the CLI within reach—health checks, a one‑liner to ask, and a simple flag to switch CPU/GPU backends make day‑to‑day work fast and predictable.
