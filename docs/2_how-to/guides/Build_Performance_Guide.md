---
title: "Build Performance Guide"
summary: "How Fluxibri uses Buildx cache strategy and registry-backed caching for faster, reproducible builds."
updated: 2026-01-09
---

Tiny wings drum a steady tempo; we cache the wind for speed.

This guide explains how Fluxibri optimises container builds using Docker
Buildx local and registry caches, how the CLI prepares caches to avoid
races, and what knobs you can turn for predictable, fast builds.

Takeaway: Prefer registry caches, pre‑create cache layouts, and let the
CLI's builder do the grunt work to keep builds smooth and reproducible.

Why caching matters - Rebuilds dominate developer time: pulling base
layers and rebuilding unchanged parts is slow without caches. - Local
caches are I/O heavy; registry caches shift work to the registry and
ensure cache reuse across machines/nodes.

What the CLI does for you (current defaults) - Pre‑create cache layout:
the CLI's builder initialises per‑target cache folders and writes a
minimal `index.json` stub to avoid Buildx first‑run races. - Targets
covered: `base`, `llama-build`, `orchestrator`, `api_server`,
`retriever`, `worker_small`, `worker_micro`, `worker_big`,
`context_builder`, `energy_manager`. - Enable registry caches
automatically: when `REGISTRY` is set, the builder defaults
`CACHE_REGISTRY=$REGISTRY` and `CACHE_TAG=cache` so Buildx stores caches
in the registry without extra flags. - Stable bake targets: the default
build group includes `retriever` and `worker_micro`; Compose pulls these
instead of building inline. The `llama-build` target is `cacheonly` (no
pushes/pulls), used only as a Buildx context.

Key variables - `REGISTRY`: container registry (host\[:port\]) used for
images and caches (e.g. `127.0.0.1:5050`). - `TAG`: image tag (defaults
to `latest` in CLI builds, or git short SHA for production releases). -
`CACHE_DIR`: local cache directory (default
`~/.cache/fluxibri/buildx`). - `CACHE_REGISTRY`, `CACHE_TAG`: enable
registry caches (defaulted by the CLI when `REGISTRY` is set). -
`BUILDX_BAKE_ENTITLEMENTS_FS`: advanced: passes
`network.host`/`security.insecure` to BuildKit when `=1`.

Recommended workflows - Local registry on a free port (example 5050): -
`export REGISTRY_HOST=127.0.0.1 REGISTRY_PORT=5050` -
`export REGISTRY=$REGISTRY_HOST:$REGISTRY_PORT` -
`export TAG=$(git rev-parse --short HEAD)` -
`go run ./cmd/fluxibri install stack -v` - Faster cache reuse on
multi‑node/k3s: - Set `REGISTRY` to a cluster‑reachable registry; the
builder enables registry caches automatically. - Quieter I/O on slow
disks: - Use an SSD for `CACHE_DIR`, or rely more on `CACHE_REGISTRY`
and less on local caches.

Troubleshooting - "local cache import ... index.json missing": harmless
once; the CLI now pre‑creates stubs to prevent this. - "context canceled
/ grpc connection closing" at cache export: typically I/O contention on
local caches. Prefer registry caches; the builder enables them by
default when `REGISTRY` is present. - "pull access denied for
llama-build:latest": we no longer tag/push `llama-build`; Bake uses it
as `target:llama-build` only.

Planned improvements (per PRD) - Cache policy switch: toggle local cache
per target via `CACHE_LOCAL=0/1` while always keeping registry caches
enabled. - Compose→Bake consolidation: enable `COMPOSE_BAKE=true`
presets so Compose consistently delegates to Bake with the right
contexts. - Concurrency controls: tune Bake per‑target parallelism to
smooth I/O bursts on heavy targets (workers, context_builder). - Image
diet: slimmer runtime bases and split debug/tool layers to cut
cold‑start pulls and push times. - Build telemetry: expose cache hit
ratios and export times via Prometheus for iterative tuning.
