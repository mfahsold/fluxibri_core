---
title: CLI Reference
summary: Compact overview of `fluxibri` commands and key flags with links to the static CLI docs.
updated: 2025-10-15
---

Full command reference with flags: docs/technical/reference/generated/cli/README.md

Core operations
- `fluxibri up` — preflight, ensure models, start stack (TUI). Headless via `--non-interactive` or `FLUXIBRI_NONINTERACTIVE=1`.
- `fluxibri dev-up` / `fluxibri dev-down` — start/stop local Redis and worker processes (no containers).
- `fluxibri logs` — live TUI for orchestrator/worker/retriever logs; add `--plain` to stream to stdout.
- `fluxibri monitor` — live TUI for service health and status.
- `fluxibri self-check` — gRPC/port health for Redis, Retriever, Orchestrator.

Queries and voice
- `fluxibri ask "…"` — quick prompt through the orchestrator (`--translate`, `--timeout <sec>`).
- `fluxibri voice status [--json|--watch --refresh N]` — voice pipeline readiness.
- `fluxibri voice transcribe <audio.wav> [--lang --prompt --sample-rate --channels --timeout]` — transcribe via VoiceService, fallback to orchestrator.

Models
- `fluxibri model pull <id>` — download model (HF repo or URL) to cache.
- `fluxibri model list|remove` — list/remove cached models.
- `fluxibri model ensure [--verify-header]` — ensure `.env`/`MODELS_FILE` models exist.
- `fluxibri model env [--download]` — manage/download weights from environment.
- `fluxibri model setup` — interactive setup; optionally fetch weights.

Environment and TLS
- `fluxibri env example|fix|export|env-info` — manage `.env(.local)`, normalize/export, and inspect effective env.
- `fluxibri tls doctor` — inspect TLS config and connectivity.

API bridge
- `fluxibri api server` — start local OpenAI-compatible server.
- `fluxibri api chat <text> [--stream]` — quick chat request to the API server.

Energy and nodes
- `fluxibri energy mode --mode <eco|balanced|performance>` — set orchestrator energy mode.
- `fluxibri energy budget --set <value>` — push new global power budget to Honey Badger.
- `fluxibri wol --mac <MAC> --ip <IP>` — wake worker via orchestrator (magic packet).

Build and tooling
- `fluxibri devstack [--build]` — run prerequisite checks and start the dev stack.
- `fluxibri build …` — build container images (see generated CLI docs for subcommands).
- `fluxibri builder setup [--builder --nodes …]` — configure Buildx builder.
- `fluxibri completion …` — shell completions.
- `fluxibri flight dump` — flight recorder dump (Go 1.25+).
- `fluxibri version` — print CLI version.

Backends and retriever notes
- Default backend: `llama` (llama.cpp CPU/GPU). Experimental: `bitnet` (requires `-tags=bitnet`).
- Override per command with `--backend` or via `FLUXIBRI_BACKEND`.
- Retriever order via `CTX_STORE` (default fallback chain: `warp` → `memvid` → `redissearch`).

Takeaway: Use `up`/`dev-up` for day-to-day work, `model`/`env` to manage weights, `voice`/`api` for I/O, and `energy`/`tls`/`builder` to tune operations. For complete flags and examples, see the static CLI docs.
