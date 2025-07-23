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

