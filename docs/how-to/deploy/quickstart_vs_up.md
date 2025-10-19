---
title: "Quickstart vs `fluxibri up --quick`: responsibilities and guidance"
summary: "Clear separation of concerns between the installer script and the CLI "
updated: 2025-10-19
---

# Quickstart vs `fluxibri up --quick`

This short guide explains the intended division of responsibilities between the canonical installer (`./scripts/quickstart.sh`) and the runtime CLI convenience (`./fluxibri up --quick`). It also analyses their current behavior, the architectural rationale, and practical recommendations for contributors.

## Executive summary

- `./scripts/quickstart.sh` is the installer and preparer. It should: install OS packages, initialise submodules, download models, run any heavy build steps (llama.cpp, docker images), and write a working `.env`/`.env.local` for the host environment.
- `./fluxibri up --quick` is the runtime orchestrator. It should: assume prerequisites are satisfied, bring up the Docker stack (or k8s manifests), perform quick smoke checks, and report clear, actionable errors when preconditions are missing.

This separation keeps the CLI lightweight and focused on starting the stack and avoids duplicating installation logic in two places.

## Current responsibilities (observed)

Quickstart (`./scripts/quickstart.sh`):
- Installs system dependencies (OS packages, Docker helpers).
- Initialises and updates git submodules (third_party/llama.cpp etc.).
- Downloads and validates models (Hugging Face tokens, model registry).
- Runs heavy builds (CMake for llama.cpp, buildx bake for Docker images).
- Optionally pushes images to local registry, pre-seeds model caches.
- Prepares `.env` and `.env.local` (example → working `.env`) and other host-side artifacts.

`fluxibri up --quick` (CLI):
- Brings up the compose stack (docker compose up -d) using prepared `.env.runtime` / compose files.
- Writes `deploy/compose/.env.runtime` with expanded, container-friendly paths.
- Performs quick smoke tests (orchestrator TCP check, API smoke test).
- Seeds retrieval index asynchronously if CTX store is configured.
- Previously attempted to auto-create or append missing `.env` entries (now removed).

## Analysis: separation of concerns

Strengths of the current split:
- Single source of truth for heavy, host-specific setup in `quickstart.sh`.
- CLI remains fast and deterministic for day-to-day stack startup and debugging.
- Quickstart can be run once (or in CI) and produce reproducible state; `up --quick` operates idempotently on produced artifacts.

Risks / areas of friction:
1. Discoverability: contributors may expect `fluxibri up --quick` to "just work" on a fresh clone. The preflight errors need to be clear and actionable (they now point to quickstart). The README and preflight guidance must be kept in sync.
2. Duplication temptation: early CLI conveniences (auto-create `.env`, append suggestions) can easily creep in and race with the installer. Removing those keeps responsibilities clear.
3. Partial-install states: quickstart may heavy-lift (build images) but new contributors may only want to run a minimal dev flow. Consider a documented `--quick-dev` or `--skip-models` mode in quickstart for faster iteration.

## Architectural fit

This approach is pragmatic and fits a standard dev workflow used by many infra-heavy projects:
- Installer (scripts) for machine-level state and reproducible artifacts.
- CLI for runtime orchestration and lightweight operational tasks.

It scales well: CI pipelines can run quickstart to prepare images and artifacts, then `fluxibri up --quick` is used in integration tests and developer machines.

## Practical recommendations

1. Keep the quickstart script authoritative for any action that mutates the host (install packages, clone submodules, download models, build system libs).
2. Keep `fluxibri up --quick` read-only regarding host setup: it may write runtime-only files such as `deploy/compose/.env.runtime` but avoid changing `.env` or mutating user files.
3. Maintain clear errors: when `up --quick` finds missing prerequisites, the message should suggest the exact quickstart invocation and a fallback `cp .env.example .env` with example values.
4. Provide a "fast dev" path in quickstart: `./scripts/quickstart.sh --dev` or `--skip-models` that prepares only what's necessary for quick iteration (useful when contributors iterate on orchestrator code). Document trade-offs.
5. Add a short doc (`docs/how-to/deploy/quickstart_vs_up.md`) — this file — and link it from `README.md` and TUI preflight output.
6. Keep the helper functions in the CLI for tests and developer utilities, but avoid calling them from `up --quick` main path (done).

### Opt-out for image syncing

If you prefer `fluxibri up --quick` to be completely passive with respect to image tags, the CLI supports an opt-out via the environment variable `FLUXIBRI_SKIP_IMAGE_SYNC=1`. When set, the CLI will skip the `tag/pull/push` step that re-tags the git-hash images to `:latest` and pushes them back to the local registry. This is useful for local development when you don't run a local registry or when you want `up --quick` to avoid network operations.

We added `FLUXIBRI_SKIP_IMAGE_SYNC` to the `.env.example` and the CLI respects it by default when set to `1`.

## Minimal CI guard

Add a small CI job that verifies `go run ./cmd/fluxibri up --quick` exits with a helpful message on a freshly-cloned environment (this ensures the guidance remains accurate). Also add a lightweight smoke pipeline that runs quickstart once to ensure the full flow validates.

## Conclusion and feedback

Your described separation of concerns is correct and elegant for this type of infrastructure project. The main operational risk is discoverability — ensure docs and error messages consistently tell contributors to run quickstart first. If you want to evolve the UX later, add a documented `--dev` quickstart mode rather than moving installation behavior into the CLI.


---

Feedback summary (one-liner): keep quickstart as the authoritative installer and keep `fluxibri up --quick` a simple, fast orchestrator; add a `--dev` quickstart mode and CI checks for discoverability and developer ergonomics.
