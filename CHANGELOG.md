---
title: "Changelog"
summary: List of notable changes by release.
updated: 2026-09-01
---

# Changelog

## [Unreleased]
* Standardised on "Prompt-to-Answer" spelling across docs and regenerated docs index.
- Bumped Go module dependencies using `go get -u`.
- Tidied `go.mod` and `go.sum`.
- Added `worker_batcher` prototype with Redis queue, HTTP submission and KV cache reuse.
- Fixed `.env` loading on shells with `set -u` so variables referenced before
  their definition no longer trigger errors.
- ONNX backend now auto-initializes `past_key_values` inputs for Phi-3 models.
- ONNX backend reuses `past_key_values` across decoding steps.
- OpenAI-compatible `api_server` streams chat and embedding responses via SSE.
- `energy_manager` shuts down cleanly when receiving `SIGINT` or `SIGTERM`.
- Service interface exposes `Close()` for graceful shutdown.
- Metrics exporter now idempotent; dummy GGUF tests skipped on strict llama.cpp validation.
- Static linking check ignores LLVM symbols to avoid false failures.
- Renamed `LLAMASERVER_ENDPOINT` to `LLAMA_SERVER_ENDPOINT`.
- Dropped the legacy `LLAMASERVER_ENDPOINT` fallback. Use `LLAMA_SERVER_ENDPOINT` exclusively.
- Fixed Buildx cache failures when `target llama-build` lacked an annotated `index.json`.
- Removed the old shell wrappers so docs now reference the `fluxibri` CLI directly and CI jobs no longer rely on them.
- Removed outdated `REDIS_NODE_REGISTRY` reference. The orchestrator currently stores nodes only in YAML.
- Updated default Redis connection pool settings in `.env` to match documentation: `REDIS_POOL_SIZE=100` and `REDIS_POOL_TIMEOUT_MS=30000`.
 - Orchestrator health watch now starts in `NOT_SERVING` state so boot failures surface immediately.

New
- Added 80+ demo documents (2019–2025) under `context_builder/documents/` to enable realistic retrieval tests (strategy, OKRs, SOPs, vendor evals, customer emails/QBRs, energy mgmt, governance).
- Created Metrics & Privacy scoreboard page `docs/general/Metrics_Privacy.md`.
- Added open research list `docs/technical/concepts/Open_Technical_Questions_2025.md`.
- Introduced Guides Consolidation Map `docs/technical/guides/Consolidation_Map.md` and merged Raspberry Pi build notes into `LlamaCPP_Setup.md`.

Changed
- Retriever backend selection: default remains RedisSearch; `CTX_STORE=memvid` is explicit opt‑in; Warp‑Core behind build tag only. Startup now logs the selected backend. (`pkg/retriever/service.go`, `pkg/retriever/warp_backend.go`)
- Orchestrator → Retriever connection hardened with gRPC client keepalive and reconnect backoff. (`pkg/orchestrator/server.go`)
- Quickstart devstack snippet recommends `CTX_STORE=redissearch` by default; memvid called out as opt‑in. (`docs/snippets/quickstart_commands.md`)
- Roadmap and backlog aligned to PRD KPIs; added refactoring priority section and marked `RET-03` as complete. (`docs/general/backlog.md`, `docs/general/roadmap.md`)

Agent & Docs
- AGENTS.md updated: require updating `CHANGELOG.md` for substantive changes, reference backlog ticket IDs in entries, and run `pre-commit`. Regular documentation of changes is mandatory.
