# # Purpose

This snapshot captures the current state of Fluxibri's configuration
surface before any refactors. It documents where each key lives today,
how the tracked `.env` defaults are structured, and which keys are only
defined through Viper defaults in `pkg/config/config.go`. The counts and
key lists were generated directly from the repository on 2025-10-20.

# # Methodology

-   Parsed `.env` to preserve the documented section boundaries and
    original key order.
-   Collected Viper defaults via `viper.SetDefault` calls in
    `pkg/config/config.go`.
-   Classified keys into three disjoint buckets: `.env` only, Viper
    defaults only, and overlapping keys present in both sources.
-   Stored raw lists under `docs/technical/guides/.inventory_snapshots/`
    so future iterations can diff against this baseline.

# # Key Metrics (2025-10-20)

-   `.env` defines **214** unique keys; 45 of those also have a Viper
    default.
-   `pkg/config/config.go` declares **128** Viper defaults; 45 overlap
    with `.env`, leaving **83** code-default-only keys.
-   `.env` currently carries **22** top-level sections (see table below)
    with heavy concentrations in Worker, Warp-Core, and Web Research
    domains.

# # `.env` Sections

  -----------------------------------------------------------------------------------
  Section                 Keys                    Representative keys
  ----------------------- ----------------------- -----------------------------------
  Unlabelled              2                       `REGISTRY`, `TAG`

  Model storage           24                      `MODEL_CACHE`,
                                                  `MODEL_CACHE_SERVER`,
                                                  `PHI3_PATH`...

  Model repositories      26                      `MICRO_MODEL_REPO`,
                                                  `SMALL_MODEL_REPO`,
                                                  `BIG_MODEL_REPO`...

  Build Configuration     2                       `MAKE_JOBS`,
                                                  `CMAKE_BUILD_PARALLEL_LEVEL`

  Hugging Face            2                       `HF_TOKEN`, `HUGGINGFACE_TOKEN`

  Redis configuration     5                       `REDIS_AUTO_PORT`, `REDIS_PORT`,
                                                  `REDIS_RS_PORT`...

  Worker settings         38                      `WORKER_THREADS`,
                                                  `STREAM_STOP_SEQUENCES`,
                                                  `ENABLE_KV_CACHE`...

  Latent reasoning        11                      `LATENT_MODEL_PROVIDER`,
  runtime                                         `LATENT_MODEL_THREADS`,
                                                  `LATENT_MODEL_LATENT_SIZE`...

  Context builder         9                       `DOC_INDEX_PATH`,
                                                  `EMBEDDING_MODEL_NAME`,
                                                  `CTX_DOC_DIR`...

  Warp-Core Retrieval     45                      `WARP_STORE_PATH`,
  Configuration                                   `WARP_MEMVID_PATH`,
                                                  `WARP_SEGMENT_DIR`...

  Web research (optional) 30                      `WEB_RESEARCH_ENABLED`,
                                                  `WEB_RESEARCH_PROVIDER_PRIORITY`,
                                                  `WEB_RESEARCH_CACHE_TTL`...

  Latent Reasoner         4                       `LATENT_REASONER_ENABLED`,
  (experimental → stable)                         `LATENT_REASONER_PORT`,
                                                  `LATENT_REASONER_ADDR`...

  gRPC server             9                       `ORCHESTRATOR_HOST`,
                                                  `ORCHESTRATOR_GRPC_PORT`,
                                                  `ORCHESTRATOR_ADDR`...

  Health Check            3                       `HEALTH_CHECK_MAX_RETRIES`,
  Configuration                                   `HEALTH_CHECK_RETRY_DELAY`,
                                                  `HEALTH_CHECK_TIMEOUT`

  Node registry           6                       `NODES_FILE`,
                                                  `NODE_REGISTRY_BACKEND`,
                                                  `NODE_ZONE`...

  Batcher                 3                       `BATCHER_PORT`, `PROMPT_QUEUE`,
                                                  `BATCH_SIZE`

  Generation limits       5                       `MAX_NEW_TOKENS`,
                                                  `LLM_DEFAULT_MAX_TOKENS`,
                                                  `BIG_MODEL_WOL_MAC`...

  Energy manager          12                      `ENG_ECO_THRESH`,
                                                  `ENG_PERF_THRESH`, `ENG_ECO_PV`...

  Logging & monitoring    13                      `PROM_PORT`, `LOG_LEVEL`,
                                                  `LOG_FILE`...

  Binaries                5                       `REDIS_SERVER_BIN`, `REDIS_CONF`,
                                                  `RUN_SMOKE_TESTS`...

  Container registry      7                       `REGISTRY_HOST`, `REGISTRY_PORT`,
                                                  `KO_DOCKER_REPO`...
  -----------------------------------------------------------------------------------

The distribution highlights that most runtime tuning lives in `.env`,
while build and operational defaults often rely on Viper.

# # Bucketed Key Lists

-   `.env` **only** keys (214):
    `docs/technical/guides/.inventory_snapshots/env_only.txt`
-   Viper-default **only** keys (83):
    `docs/technical/guides/.inventory_snapshots/defaults_only.txt`
-   **Shared** keys (45):
    `docs/technical/guides/.inventory_snapshots/shared.txt`

Each file preserves the native ordering (for `.env`) or alphabetical
order (for defaults) to make future diffs easier.

# # Immediate Observations

-   `.env` contains a large number of operational knobs (e.g., worker
    concurrency, cascade tuning, Warp retrieval parameters) without
    matching Viper defaults, indicating potential drift if `.env` is not
    present.
-   Several Viper defaults (e.g., CoT toggles, temperature controls) are
    not documented in `.env`, so developers may be unaware of available
    overrides.
-   Secrets (`HF_TOKEN`, etc.) are still defined in `.env`, aligning
    with the current closed-network assumption but should be migrated
    once a secret store is introduced.

This snapshot provides the ground truth needed for the planned low-risk
configuration refactor.
