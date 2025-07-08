---
title: Refactor Plan 2025-07-08
summary: Tidying Fluxibri to stabilise the prompt-2-answer flow.
updated: 2025-07-08
---

*A determined hummingbird hovers, eager to fix its nest before the next flight.*

This short plan lists the immediate steps for consolidating the repository. Each
component gains a clearer role so the whole flock can respond swiftly.

## Stable Model Download

- Replace Git LFS with the Go-based `download_models_env` helper.
- Store weights under `$MODEL_CACHE` and verify their GGUF headers.
- Add resumable transfers and optional retries.
- Later expose `MODEL_CACHE_SERVER` to mount an NFS share once local
  downloads work reliably.

## CLI Modularisation

Split `cmd/fluxibri` into focused files:

- `devup.go` manages the development stack.
- `prompt.go` sends quick prompts.
- `model.go` handles setup and pulling weights.
- `api.go` hosts the HTTP server.

This structure keeps new commands easy to test and document.

## Orchestrator and Worker Cleanup

A unified `config` package will serve all components. The orchestrator reads its
settings from this package, spins up Redis, the retriever and workers with
consistent defaults and exposes a clean gRPC interface. Worker binaries reuse
more of the small worker logic to avoid divergence.

## Context Builder

`fluxibri context` rebuilds the document index and loads it into memory. The
indexer itself stays minimal for straightforward reuse across tools.

## Takeaway

By tightening these pieces we keep the code base nimble. Our hummingbird can
focus on transforming prompts into answers without tripping over old branches.
