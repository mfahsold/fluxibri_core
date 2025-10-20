title: ".env Files Consolidation & Modular Loading"
summary: Explains the Phase 1A environment consolidation outcome, the new modular .env fragments, and how end users should compose their local configuration
updated: 2025-10-20
---

## Overview

Phase 1A is now closed out with the introduction of eight modular `.env.*` fragments. They replace the oversized `.env.runtime` file and eliminate the need to duplicate configuration blocks across `.env`, `.env.local`, and the worker-specific overrides. The new layout keeps production defaults in `.env` while letting end users compose their own environment by sourcing the fragments that match their use case.

| Fragment | Responsibility | Examples |
| --- | --- | --- |
| `.env.system` | Host defaults, build concurrency, cache paths | `MODEL_CACHE`, `MAKE_JOBS` |
| `.env.redis` | Redis topology, queue naming | `REDIS_URL`, `JOB_QUEUE_*`, `NODE_REGISTRY_BACKEND` |
| `.env.grpc` | TLS materials and core endpoints | `GRPC_CERT_FILE`, `ORCHESTRATOR_ADDR` |
| `.env.warp` | Retrieval, warp-store, persistent context | `CTX_*`, `WARP_*` |
| `.env.workers` | Worker tier wiring & timeouts | `JOB_TIMEOUT_*`, `WORKER_HEALTH_PORT_*` |
| `.env.timeouts` | Event-driven timeout rails | `INACTIVITY_TIMEOUT_*`, `ABSOLUTE_TIMEOUT_*` |
| `.env.energy` | Energy orchestration knobs | `ENERGY_MODE`, `ENG_ECO_THRESH`, `POWER_BUDGET` |
| `.env.models` | Model cache directories and latent assets | `LLAMA31_MODEL_PATH`, `LATENT_MODEL_PATH`, `EMBEDDING_MODEL_NAME` |

All fragments are tracked in git and ship with short usage hints (`# Include with: source .env.redis`). You can load as many fragments as needed at the top of `.env`, `.env.local`, or any operator-specific override.

## End-User Composition Pattern

1. Keep `.env` strictly for shared, version-controlled defaults. The file now sources the fragments so that tracked builds stay consistent across the team.
2. Create or update `.env.local` with the fragments first, then append machine-specific overrides:

```bash
# ~/.fluxibri/.env.local (example)
source .env.system
source .env.grpc
source .env.redis
source .env.workers
source .env.timeouts
source .env.models

HF_TOKEN=hf_example_token
HUGGINGFACE_TOKEN=${HF_TOKEN}
FLUXIBRI_BACKEND=llama.cpp
MODEL_CACHE=/data/fluxibri-models
```

3. Optional cluster or multi-node overrides can live in `.env.multinode`, following the same sourcing pattern.

Docker Compose ignores `source` directives when loading files with `env_file`, so runtime containers still receive the expanded list of variables. Shell tooling like `direnv` or `source .env.local` loads them correctly on the host.

## What Changed

- Removed stale `.env.runtime` instructions across the documentation set and replaced them with fragment composition examples.
- Normalised `.env`, `.env.example`, and `.env.local.example` to reference the fragments instead of duplicating variable blocks.
- Added front-matter updates plus clear guidance for end users on how to manage Hugging Face tokens, backend overrides, and cache paths without diverging from the tracked defaults.
- Ensured `ENV_FILES_PHASE1A_ITERATION2.md` captures the verification checklist (quickstart, stack launch, status, smoke query) so operators can confirm the new layout works end-to-end.

## Verification

- `docker compose config` completes successfully with the fragment list, confirming Compose expands every variable.
- `./scripts/quickstart.sh` rebuilds the stack and regenerates the Compose templates using the fragment inputs.
- `./fluxibri up --quick --non-interactive` starts the stack with no missing env keys, demonstrating parity with the previous `.env.runtime` approach.

## Next Steps

- Remove any residual references to `.env.runtime` from legacy docs or scripts during subsequent passes.
- Fold fragment duplication checks into `make precommit` so new env files remain DRY.
- Update onboarding material (README, quickstart guide) to point readers at the new composition pattern.

## References

- `ENV_FILES_AUDIT_2025-10-19.md` (updated with resolved status)
- `ENV_FILES_PHASE1A_ITERATION2.md` (phase completion log)
- `AGENTS.md` (configuration hierarchy requirements)
