# # Context

-   Inventory baseline captured in `Config_Inventory_2025-10-20.md`.
-   Goals: keep the stack operational without relying on `.env`, reduce
    drift risks, and align with Fluxibri's "exactly three `.env` files"
    policy.
-   Assumption: secrets are still handled via `.env` because the network
    remains closed; migration to a secrets manager is deferred.

# # Decision Criteria

  -----------------------------------------------------------------------
  Scenario                Preferred Home          Rationale
  ----------------------- ----------------------- -----------------------
  Machine-specific paths, `.env.local`            These vary per
  hardware toggles,                               workstation and must
  credentials                                     stay gitignored.

  Shared development      `.env`                  Keeps onboarding simple
  defaults (needed for                            and documents the
  Quickstart,                                     expected shape.
  documentation)                                  

  Behavior-critical knobs Viper default + helper  Guarantees safe
  that must exist even    accessor                fallbacks in
  without `.env`                                  CI/production and
                                                  enables typed access.

  Feature flags           Viper default (with     Avoid silent disabling
  graduating from         `.env` override if      when `.env` missing;
  experiment to baseline  useful)                 feature gating lives in
                                                  code.

  Container/network       `.env` (host) +         Mirrors existing
  overrides (host         docker-compose override pattern: host uses
  vs. compose)                                    localhost, compose
                                                  injects service names.
  -----------------------------------------------------------------------

# # Add Viper Defaults (Keep `.env` override optional)

  -------------------------------------------------------------------------------------------
  Domain                  Keys / Patterns                             Rationale
  ----------------------- ------------------------------------------- -----------------------
  Worker routing & queues `WORKER_THREADS`, `WORKER_INSECURE`,        Prevent runtime panics
                          `JOB_TIMEOUT_*`, `JOB_QUEUE_*`,             when `.env` is absent;
                          `ABSOLUTE_TIMEOUT_*`,                       maintain consistent
                          `INACTIVITY_TIMEOUT_*`                      latency envelopes
                                                                      across stages.

  Token & generation caps `MAX_NEW_TOKENS`, `PROMPT_QUEUE`            Critical safety
                                                                      guardrails for
                                                                      orchestrator; should
                                                                      never rely on external
                                                                      file.

  Debug / instrumentation `ENABLE_PPROF`, `GRPC_LOGGING`,             Defaults should reflect
  toggles                 `FLUXIBRI_DEBUG`, `LOG_LEVEL`, `LOG_FILE`,  "verbose dev mode" even
                          `LOG_TOKEN_STREAM`, `EXPOSE_RETRIEVER`      without `.env`; typed
                                                                      access allows
                                                                      suppressing in prod
                                                                      with fewer surprises.

  Redis connection        `REDIS_URL`, `REDIS_AUTO_PORT`,             Keep `.env` for
  helpers                 `REDIS_RS_PORT`,                            documentation, but make
                          `REDIS_HEALTH_INTERVAL_SEC`, `REDIS_CONF`,  orchestrator resilient
                          `REDIS_SERVER_BIN`                          when these entries are
                                                                      missing.

  Reranker / web research `WEB_RESEARCH_ENABLE_PII_FILTER`,           Guardrails should
  safety                  `WEB_RESEARCH_ENABLE_MODERATION`,           always have sane
                          `WEB_RESEARCH_RERANK_PROVIDER`,             defaults; Viper
                          `WEB_RESEARCH_RERANK_ENDPOINT`,             fallback avoids
                          `WEB_RESEARCH_ARCHIVE_BACKENDS`,            regressions for new
                          `WEB_RESEARCH_DOMAIN_ALLOWLIST/DENYLIST`,   deployments.
                          `WEB_RESEARCH_WARP_PATH`                    

  Latent reasoner runner  `LATENT_REASONER_PORT`,                     Keeps experimental
                          `LATENT_REASONER_GRACEFUL_STOP_SEC`,        service aligned with
                          `LATENT_STEERING_VECTOR`                    orchestrator defaults
                                                                      during rollout.

  Model runtime behavior  `LLAMA_BATCH_SIZE`, `LLAMA_KEEP_ALIVE`,     These represent
                          `LLAMA_CACHE_PROMPT`, `LLAMA_N_PARALLEL`,   baseline heuristics;
                          `LLAMA_N_GPU_LAYERS`, `LLAMA_CONTEXT_LEN`,  relying on `.env` makes
                          `LLAMA_RERANK_ENDPOINT`, `ENABLE_KV_CACHE`, CLI/server start
                          `VLLM_*`                                    fragile.

  Energy scheduler        `ENG_ECO_*`, `ENG_PERF_*`, `ENG_TARIFF_*`,  Provide deterministic
  defaults                `ENG_PV_FORECAST_URL`, `ENERGY_MODE`,       behavior when energy
                          `ENERGY_ENDPOINT`                           manager is enabled;
                                                                      `.env` can still
                                                                      override for pilots.

  Warp retrieval tuning   `WARP_*` family except path settings        Algorithmic defaults
                                                                      belong in code so
                                                                      revisions can be
                                                                      versioned and tested.
                                                                      Paths remain `.env`
                                                                      because they depend on
                                                                      host storage.
  -------------------------------------------------------------------------------------------

**Implementation note:** introduce typed helpers (e.g.,
`config.JobTimeouts()`, `config.WorkerThreadCount()`) while adding
defaults to avoid scattering raw key strings.

# # Keep in `.env` (Tracked Defaults)

  --------------------------------------------------------------------------------
  Domain                  Keys / Patterns                  Rationale
  ----------------------- -------------------------------- -----------------------
  Model caches & repos    `MODEL_CACHE`, `*_PATH`,         Shared onboarding
                          `*_MODEL_PATH`, `*_MODEL_REPO`,  defaults that
                          SHA checksums                    Quickstart expects;
                                                           paths are documented
                                                           and easily
                                                           discoverable.

  Registry & tagging      `REGISTRY`, `TAG`,               These defaults affect
                          `REGISTRY_HOST`,                 Docker workflows and
                          `REGISTRY_PORT`,                 need to stay explicit
                          `KO_DOCKER_REPO`,                for auditability.
                          `DEFAULT_KO_REPO`                

  Compose host addresses  `ORCHESTRATOR_ADDR`,             Host-centric values
                          `RETRIEVER_ADDR`, `PROM_PORT`,   stay in `.env`; compose
                          etc.                             overrides provide
                                                           container variants.

  Feature preview toggles e.g.,                            Keep easily
  still in flux           `LATENT_MODEL_EXPORT_ENABLED`,   discoverable in `.env`
                          `WEB_RESEARCH_ENABLED`,          until stabilized;
                          `ENABLE_BACKCHANNEL`             revisit after telemetry
                                                           proves maturity.

  Hugging Face token      `HF_TOKEN`, `HUGGINGFACE_TOKEN`  Documented for
  placeholders                                             onboarding; real values
                                                           belong in `.env.local`.
  --------------------------------------------------------------------------------

# # `.env.local` Only (Remove from `.env` after migration)

  ------------------------------------------------------------------------------
  Domain                  Keys / Patterns                Rationale
  ----------------------- ------------------------------ -----------------------
  Hardware-specific       `LATENT_MODEL_PATH`,           Developers differ in
  overrides               `LATENT_DECODE_MODEL_PATH`,    hardware/storage; keep
                          `WORKER_MICRO_LATENT_MODEL`,   personal only.
                          GPU toggles once moved to      
                          defaults                       

  Experimental model      `LLAMA_CPP_SHA256`,            Avoids churn in git
  builds                  `LLAMA_CPP_REV`, custom model  when experimenting with
                          SHA overrides                  local builds.

  File-system overrides   `WARP_STORE_PATH`,             These depend on
                          `WARP_MEMVID_PATH`,            personal directories;
                          `WEB_RESEARCH_WARP_PATH`,      document pattern, but
                          custom log locations           keep out of tracked
                                                         defaults once Viper
                                                         fallbacks exist.
  ------------------------------------------------------------------------------

# # Suggested Rollout (Non-breaking)

1.  Add Viper defaults + helper getters for the domains listed above (no
    `.env` changes yet).
2.  Backfill docs (`Config_Pattern_Comparison.md`) with new ownership
    rules; reference this proposal.
3.  Update `scripts/quickstart/prepare.sh` to warn when keys move to
    `.env.local`.
4.  After defaults land and tests cover them, prune relocated keys from
    `.env` and `.env.example`.

This proposal focuses on stabilizing behavior without forcing immediate
environment changes. Further iterations can tackle structured config or
secrets migration once the basic defaulting is in place.
