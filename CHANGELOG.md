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
- Bubble Tea TUI for `fluxibri up`: default interactive menu to pick common flows (Quick Up, Dev Stack, API Server, Self‑Check). Headless mode via `--non-interactive` or `FLUXIBRI_NONINTERACTIVE=1`. (`cmd/fluxibri/tui_up.go`, `cmd/fluxibri/main.go`)
- Added standalone Chat TUI: `cmd/chatui` streams from the OpenAI-compatible endpoint for quick local prompts. (`cmd/chatui`)
- Added 80+ demo documents (2019–2025) under `context_builder/documents/` to enable realistic retrieval tests (strategy, OKRs, SOPs, vendor evals, customer emails/QBRs, energy mgmt, governance).
- Created Metrics & Privacy scoreboard page `docs/general/Metrics_Privacy.md`.
- Added open research list `docs/technical/concepts/Open_Technical_Questions_2025.md`.
 - Introduced Guides Consolidation Map `docs/technical/guides/Consolidation_Map.md` and merged Raspberry Pi build notes into `LlamaCPP_Setup.md`.
 - Added BitNet evaluation plan and build scaffolding (`bitnet` build tag path, doc `docs/technical/concepts/Bitnet_Backend_Evaluation.md`, script `scripts/setup_bitnet.sh`).
 - Added BitNet cgo skeleton: C header + Init/Generate/Close + streaming callback (`third_party/bitnet`, `pkg/bitnet`). CMake build + `bitnet.pc` via `scripts/setup_bitnet.sh`. (`RET-03`)
 - Introduced minimal `bitnet_cli` for smoke tests and external backend mode (stdin or `--prompt`, chunked streaming fallback when native stub is unavailable). (`cmd/bitnet_cli`, `docs/technical/tools/BitNet_CLI.md`)
 - Added consolidated installer: `fluxibri install stack` orchestrates build+run for Docker (`deploy/compose/docker-compose.yml`) or k3s (applies `deploy/k3s/*.yaml`). (`cmd/fluxibri/install_stack.go`)
 - New `fluxibri up` command: prompts to install prerequisites, ensures models, builds images and starts the Docker stack. (`cmd/fluxibri/main.go`, `cmd/fluxibri/install_stack.go`)
 - New `fluxibri model ensure` subcommand: validates local model files and downloads only missing or mismatched weights (optional GGUF header check). (`cmd/fluxibri/main.go`, `pkg/modelupdate`)
 - Build docs: new guide on Buildx caches, local vs. registry cache strategy, and recommended settings. (`docs/technical/guides/Build_Performance_Guide.md`)
 - Role-aware startup: `fluxibri up --role single|controller|workers [--controller <host>]` selects Compose profiles and wires workers to a remote controller (Redis + LLAMA endpoints). (`cmd/fluxibri/main.go`, `cmd/fluxibri/install_stack.go`, `deploy/compose/docker-compose.yml`)
 - Web UI removed: all Web UI/desktop UI targets, services and flags are gone. TUI-only flow via CLI (Bubble Tea) and Cline integration. (`cmd/fluxibri`, `cmd/devstack`, `deploy/compose/docker-compose.yml`, `docker-bake.hcl`, Dockerfiles)

Changed
- Retriever backend selection: default remains RedisSearch; `CTX_STORE=memvid` is explicit opt‑in; Warp‑Core behind build tag only. Startup now logs the selected backend. (`pkg/retriever/service.go`, `pkg/retriever/warp_backend.go`)
- Orchestrator → Retriever connection hardened with gRPC client keepalive and reconnect backoff. (`pkg/orchestrator/server.go`)
- Quickstart devstack snippet recommends `CTX_STORE=redissearch` by default; memvid called out as opt‑in. (`docs/snippets/quickstart_commands.md`)
- Roadmap and backlog aligned to PRD KPIs; added refactoring priority section and marked `RET-03` as complete. (`docs/general/backlog.md`, `docs/general/roadmap.md`)
 - CLI: added `ask` and `self-check` subcommands; `dev-up` runs a one-time self-check after boot. (`cmd/fluxibri/main.go`)
 - Honey Badger policy: orchestrator sets per-job `prefer_backend` by energy mode (eco→bitnet, performance→llama); worker interprets and selects backend accordingly. (`pkg/orchestrator/server.go`, `pkg/simpleworker/simpleworker.go`)
 - Devstack boot polish: standardized Fatal messages with `[dev-up]` prefix and added a green boot progress bar in logs. (`cmd/fluxibri/main.go`)
- Build pipeline robustness & performance:
   - Go builder pre-creates per-target Buildx cache layouts and minimal `index.json` stubs to avoid first-run races. (`pkg/builder/build.go`)
   - If `REGISTRY` is set, defaults `CACHE_REGISTRY=$REGISTRY` and `CACHE_TAG=cache` so registry caches are used without manual env. (`pkg/builder/build.go`)
   - Per-target registry caches (`buildcache-<target>`) replace a single shared cache ref to remove manifest contention in the registry. Default registry cache mode is `min` to lower I/O. (`docker-bake.hcl`)
   - Local cache writes are disabled by default via `CACHE_LOCAL=0` and can be enabled with `CACHE_LOCAL=1` for SSD/CI setups. (`docker-bake.hcl`)
   - Provenance/attestations are disabled by default (`PROVENANCE=false`) for faster dev builds; CI can enable them. (`docker-bake.hcl`)
   - Added `retriever` and `worker_micro` bake targets; Compose now pulls `worker_micro` instead of building it inline. (`docker-bake.hcl`, `deploy/compose/docker-compose.yml`, `infra/docker/go/retriever.Dockerfile`)
   - `llama-build` target remains a `cacheonly` context; no push/pull attempts. (`docker-bake.hcl`)
 - Compose delegates to Bake (`COMPOSE_BAKE=true`) for consistent build paths. (`cmd/fluxibri/install_stack.go`)
 - Compose: services annotated with profiles (`controller`, `workers`, `single`) and worker envs now overridable (`REDIS_URL`, `LLAMA_SERVER_ENDPOINT`). (`deploy/compose/docker-compose.yml`)

Changed
- Build: Registry caches are now opt-in. We no longer mirror `REGISTRY` into
  `CACHE_REGISTRY` by default; set `ENABLE_CACHE_REGISTRY=1` or provide an explicit
  `CACHE_REGISTRY` to push/pull Buildx caches. This removes noisy
  "importing cache manifest" errors and prevents intermittent
  `context canceled` failures when exporting caches to a local registry. (`pkg/builder/build.go`, `docker-bake.hcl`)
- Build: Reduced `worker_big` cache export size by switching registry/local cache mode
  from `max` to `min`. Lowers I/O and avoids cache push timeouts on dev machines. (`docker-bake.hcl`)
- Installer: `fluxibri install stack` now ensures models locally before starting
  services. It checks existing files, validates SHA256 when set, optionally
  verifies GGUF headers, and downloads only missing/mismatched weights. (`cmd/fluxibri/install_stack.go`, `pkg/modelupdate`)

Fixed
- Compose: When starting a local registry via Compose and port 5000 is occupied, the installer now falls back to `REGISTRY_PORT=5050` and mirrors `REGISTRY=127.0.0.1:5050` to avoid port conflicts. (`cmd/fluxibri/install_stack.go`)
- Compose: Optional Go services (`go_worker_big`, `go_context_builder`, `go_energy_manager`) are now behind the `go` profile to avoid unintended local builds requiring the `llama-build` context. Enable via `COMPOSE_PROFILES=go`. (`deploy/compose/docker-compose.yml`)
- Build: Ensure `${REGISTRY}` includes the local registry port when pointing to
  `localhost`/`127.0.0.1`. The builder now derives `REGISTRY=$REGISTRY_HOST:$REGISTRY_PORT`
  when `REGISTRY` is empty or set to a bare local host without a port. This
  prevents pushes to `http://127.0.0.1/v2/...` on port 80 that fail with `404 Not Found`. (`pkg/builder/build.go`)  
  Tip: override with `REGISTRY=ghcr.io/<user>` for remote registries.
 - Check: `pkg-config` lookup for `llama.pc` now falls back to the local
  `third_party/llama.cpp/build/<arch>/install/lib/pkgconfig` directory so
  `fluxibri up` doesn't require sourcing `local_env/llama_env.sh` first. (`pkg/config/env.go`)
 - Up: `fluxibri up` auto-runs `install --yes` when prerequisites are missing
   and re-checks before proceeding, reducing interactive friction for first-time
   setups. (`cmd/fluxibri/main.go`)
 - Build/Compose tag consistency: installer computes a single `TAG` once per run
   and the builder respects pre-set `TAG`. Prevents `manifest unknown` when HEAD
   changes between build and compose. (`pkg/builder/build.go`, `cmd/fluxibri/install_stack.go`)
 - Compose: inject `HOME` when missing to avoid "The HOME variable is not set"
   warnings and ensure `.env` `$HOME` expansions work. (`cmd/fluxibri/install_stack.go`)
 - Builder: `infra/nodes.yaml` supports `endpoint: ssh://user@host` for secure Buildx node attachment without exposing Docker TCP. (`pkg/builder/setup.go`)

Agent & Docs
- AGENTS.md updated: require updating `CHANGELOG.md` for substantive changes, reference backlog ticket IDs in entries, and run `pre-commit`. Regular documentation of changes is mandatory.
Rationale
- Per-target cache refs avoid registry manifest write contention observed as gRPC/context cancellations under parallel cache exports.
- `mode=min` trades a small cache hit penalty for significantly lower export time and fewer timeouts on dev machines.
- Disabling local cache writes by default removes heavy disk I/O; developers can opt back in per environment.
- Disabling provenance in dev keeps iterations snappy; CI can restore attestations where required.
