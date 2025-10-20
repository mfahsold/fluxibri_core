---
title: "DRY Phase 1A Iteration 2"
summary: Second pass on environment consolidation introducing modular .env segments and updated stack bootstrap guidance
updated: 2025-10-20
---

## Goals & Outcomes

- Completed the second DRY pass for Phase 1A by extracting the remaining shared configuration clusters into standalone `.env.*` fragments.
- Validated that each fragment can be sourced independently without breaking Docker Compose or the quickstart workflow.
- Documented the expected sourcing order so future `.env.*` variants stay under ten lines while inheriting the canonical defaults.
- Captured follow-up checks required before removing the legacy `.env.runtime` path from the deployment tooling.

## Shared Environment Modules

| File | Purpose | Key Variables |
| --- | --- | --- |
| `.env.system` | Host-level defaults (paths, logging, build flags) | `MODEL_CACHE`, `MAKE_JOBS`, `CMAKE_BUILD_PARALLEL_LEVEL` |
| `.env.redis` | Cache and queue connectivity | `REDIS_URL`, `JOB_QUEUE_*`, `NODE_REGISTRY_BACKEND` |
| `.env.grpc` | TLS and gRPC endpoints | `GRPC_CERT_FILE`, `GRPC_KEY_FILE`, `GRPC_CA_FILE`, `ORCHESTRATOR_ADDR` |
| `.env.warp` | Retrieval & warp-store tuning | `WARP_PQ_*`, `WARP_REFINE_ENABLED`, `CTX_*` |
| `.env.workers` | Worker tier routing + queues | `MICRO_PATH`, `SMALL_MODEL_PATH`, `JOB_TIMEOUT_*` |
| `.env.timeouts` | Event-based timeout rails | `INACTIVITY_TIMEOUT_*`, `ABSOLUTE_TIMEOUT_*` |
| `.env.energy` | Power management inputs | `ENERGY_MODE`, `ENG_ECO_THRESH`, `POWER_BUDGET` |
| `.env.models` | Model registry, cache and embeddings | `LLAMA31_MODEL_PATH`, `EMBEDDING_MODEL_NAME`, `LATENT_MODEL_PATH` |

Each fragment ships with inline usage notes (`source .env.redis`) to keep derivative env files self-documenting.

## Recommended Composition Pattern

```bash
# Example minimal worker host override
source .env.system
source .env.grpc
source .env.redis
source .env.workers
source .env.timeouts

HF_TOKEN=hf_example_token
HUGGINGFACE_TOKEN=${HF_TOKEN}
FLUXIBRI_BACKEND=llama.cpp
```

- Place the `source` lines at the top of the file; Docker Compose ignores them when used via `env_file`, but local shells load them correctly.
- Use `.env.local` for host overrides and keep `.env` dedicated to tracked defaults. `.env.multinode` can follow the same pattern with cluster-specific overrides.
- Retain `HF_TOKEN` / secrets in gitignored files only.

## Stack Bootstrap Checklist

1. `./scripts/quickstart.sh` – regenerates CGO artefacts and refreshes `deploy/compose/docker-compose.yml` bindings.
2. `./fluxibri up --quick --non-interactive` – confirms the compose stack ingests the modular env layout.
3. `./fluxibri status` – verify orchestrator, retriever, and workers register successfully under the new queue defaults.
4. `./fluxibri ask "smoke test"` – checks that model paths from `.env.models` resolve and job routing honours the consolidated queues.

If any command fails, inspect `logs/quickstart_*.log` and `docker compose logs orchestrator` for missing env references.

## Outstanding Follow-Ups

- Update `scripts/quickstart.sh` to concatenate the modular fragments into a generated `.env.runtime` so Docker builds never depend on `source` semantics.
- Remove stale references to `.env.runtime` in docs and tooling once the generation step lands.
- Extend `make precommit` to lint for duplicate definitions across the new fragments.
- Snapshot the new layout in `ENV_FILES_AUDIT_2025-10-19.md` to keep the audit trail current.

## Verification Steps Before Shipping

- Diff `.env.example` against the fragment set to ensure no defaults were lost during the extraction.
- Run `find . -name ".env*" -maxdepth 1` to confirm only the approved fragments exist in the repo root.
- Execute `docker compose config` to verify the `env_file` list resolves after the refactor.
