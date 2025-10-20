---
title: "Configuration Default Placement Proposal"
summary: First-pass recommendation for Viper defaults vs. `.env` ownership.
updated: 2025-10-20
---

## Context

- Inventory baseline captured in `Config_Inventory_2025-10-20.md`.
- Goals: keep the stack operational without relying on `.env`, reduce drift risks, and align with Fluxibri’s “exactly three `.env` files” policy.
- Assumption: secrets are still handled via `.env` because the network remains closed; migration to a secrets manager is deferred.

## Decision Criteria

| Scenario | Preferred Home | Rationale |
| --- | --- | --- |
| Machine-specific paths, hardware toggles, credentials | `.env.local` | These vary per workstation and must stay gitignored. |
| Shared development defaults (needed for Quickstart, documentation) | `.env` | Keeps onboarding simple and documents the expected shape. |
| Behavior-critical knobs that must exist even without `.env` | Viper default + helper accessor | Guarantees safe fallbacks in CI/production and enables typed access. |
| Feature flags graduating from experiment to baseline | Viper default (with `.env` override if useful) | Avoid silent disabling when `.env` missing; feature gating lives in code. |
| Container/network overrides (host vs. compose) | `.env` (host) + docker-compose override | Mirrors existing pattern: host uses localhost, compose injects service names. |

## Add Viper Defaults (Keep `.env` override optional)

| Domain | Keys / Patterns | Rationale |
| --- | --- | --- |
| Worker routing & queues | `WORKER_THREADS`, `WORKER_INSECURE`, `JOB_TIMEOUT_*`, `JOB_QUEUE_*`, `ABSOLUTE_TIMEOUT_*`, `INACTIVITY_TIMEOUT_*` | Prevent runtime panics when `.env` is absent; maintain consistent latency envelopes across stages. |
| Token & generation caps | `MAX_NEW_TOKENS`, `PROMPT_QUEUE` | Critical safety guardrails for orchestrator; should never rely on external file. |
| Debug / instrumentation toggles | `ENABLE_PPROF`, `GRPC_LOGGING`, `FLUXIBRI_DEBUG`, `LOG_LEVEL`, `LOG_FILE`, `LOG_TOKEN_STREAM`, `EXPOSE_RETRIEVER` | Defaults should reflect “verbose dev mode” even without `.env`; typed access allows suppressing in prod with fewer surprises. |
| Redis connection helpers | `REDIS_URL`, `REDIS_AUTO_PORT`, `REDIS_RS_PORT`, `REDIS_HEALTH_INTERVAL_SEC`, `REDIS_CONF`, `REDIS_SERVER_BIN` | Keep `.env` for documentation, but make orchestrator resilient when these entries are missing. |
| Reranker / web research safety | `WEB_RESEARCH_ENABLE_PII_FILTER`, `WEB_RESEARCH_ENABLE_MODERATION`, `WEB_RESEARCH_RERANK_PROVIDER`, `WEB_RESEARCH_RERANK_ENDPOINT`, `WEB_RESEARCH_ARCHIVE_BACKENDS`, `WEB_RESEARCH_DOMAIN_ALLOWLIST/DENYLIST`, `WEB_RESEARCH_WARP_PATH` | Guardrails should always have sane defaults; Viper fallback avoids regressions for new deployments. |
| Latent reasoner runner | `LATENT_REASONER_PORT`, `LATENT_REASONER_GRACEFUL_STOP_SEC`, `LATENT_STEERING_VECTOR` | Keeps experimental service aligned with orchestrator defaults during rollout. |
| Model runtime behavior | `LLAMA_BATCH_SIZE`, `LLAMA_KEEP_ALIVE`, `LLAMA_CACHE_PROMPT`, `LLAMA_N_PARALLEL`, `LLAMA_N_GPU_LAYERS`, `LLAMA_CONTEXT_LEN`, `LLAMA_RERANK_ENDPOINT`, `ENABLE_KV_CACHE`, `VLLM_*` | These represent baseline heuristics; relying on `.env` makes CLI/server start fragile. |
| Energy scheduler defaults | `ENG_ECO_*`, `ENG_PERF_*`, `ENG_TARIFF_*`, `ENG_PV_FORECAST_URL`, `ENERGY_MODE`, `ENERGY_ENDPOINT` | Provide deterministic behavior when energy manager is enabled; `.env` can still override for pilots. |
| Warp retrieval tuning | `WARP_*` family except path settings | Algorithmic defaults belong in code so revisions can be versioned and tested. Paths remain `.env` because they depend on host storage. |

**Implementation note:** introduce typed helpers (e.g., `config.JobTimeouts()`, `config.WorkerThreadCount()`) while adding defaults to avoid scattering raw key strings.

## Keep in `.env` (Tracked Defaults)

| Domain | Keys / Patterns | Rationale |
| --- | --- | --- |
| Model caches & repos | `MODEL_CACHE`, `*_PATH`, `*_MODEL_PATH`, `*_MODEL_REPO`, SHA checksums | Shared onboarding defaults that Quickstart expects; paths are documented and easily discoverable. |
| Registry & tagging | `REGISTRY`, `TAG`, `REGISTRY_HOST`, `REGISTRY_PORT`, `KO_DOCKER_REPO`, `DEFAULT_KO_REPO` | These defaults affect Docker workflows and need to stay explicit for auditability. |
| Compose host addresses | `ORCHESTRATOR_ADDR`, `RETRIEVER_ADDR`, `PROM_PORT`, etc. | Host-centric values stay in `.env`; compose overrides provide container variants. |
| Feature preview toggles still in flux | e.g., `LATENT_MODEL_EXPORT_ENABLED`, `WEB_RESEARCH_ENABLED`, `ENABLE_BACKCHANNEL` | Keep easily discoverable in `.env` until stabilized; revisit after telemetry proves maturity. |
| Hugging Face token placeholders | `HF_TOKEN`, `HUGGINGFACE_TOKEN` | Documented for onboarding; real values belong in `.env.local`. |

## `.env.local` Only (Remove from `.env` after migration)

| Domain | Keys / Patterns | Rationale |
| --- | --- | --- |
| Hardware-specific overrides | `LATENT_MODEL_PATH`, `LATENT_DECODE_MODEL_PATH`, `WORKER_MICRO_LATENT_MODEL`, GPU toggles once moved to defaults | Developers differ in hardware/storage; keep personal only. |
| Experimental model builds | `LLAMA_CPP_SHA256`, `LLAMA_CPP_REV`, custom model SHA overrides | Avoids churn in git when experimenting with local builds. |
| File-system overrides | `WARP_STORE_PATH`, `WARP_MEMVID_PATH`, `WEB_RESEARCH_WARP_PATH`, custom log locations | These depend on personal directories; document pattern, but keep out of tracked defaults once Viper fallbacks exist. |

## Suggested Rollout (Non-breaking)

1. Add Viper defaults + helper getters for the domains listed above (no `.env` changes yet).  
2. Backfill docs (`Config_Pattern_Comparison.md`) with new ownership rules; reference this proposal.  
3. Update `scripts/quickstart/prepare.sh` to warn when keys move to `.env.local`.  
4. After defaults land and tests cover them, prune relocated keys from `.env` and `.env.example`.

This proposal focuses on stabilizing behavior without forcing immediate environment changes. Further iterations can tackle structured config or secrets migration once the basic defaulting is in place.
