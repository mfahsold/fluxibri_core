# Configuration Analysis Report

Repository: `.`

## Summary Statistics

- **Variables in .env**: 162
- **Viper defaults defined**: 315
- **Viper lookups**: 460 unique variables
- **os.Getenv lookups**: 83 unique variables
- **Hardcoded URLs found**: 201
- **Missing defaults**: 284

## Variables Without Defaults

These variables are used but have no default value defined:

- `ADRENO_MEMORY_MB`
  - Used in: 1 locations
- `ADRENO_MODEL`
  - Used in: 1 locations
- `ANN_DATASET`
  - Used in: 1 locations
- `ANN_FAISS_CMD`
  - Used in: 1 locations
- `ANN_HNSW_CMD`
  - Used in: 1 locations
- `ANN_K`
  - Used in: 1 locations
- `ANN_QUERIES`
  - Used in: 1 locations
- `ANN_SCANN_CMD`
  - Used in: 1 locations
- `ANN_TIMEOUT_SECONDS`
  - Used in: 1 locations
- `APP_VERSION`
  - Used in: 1 locations
- `AUTO_SETUP_LLAMA`
  - Used in: 2 locations
- `AXERA_WORKER_PORT`
  - Used in: 1 locations
- `BACKCHANNEL_CHANNEL`
  - Used in: 2 locations
- `BIG_MODEL_SHA256`
  - Used in: 1 locations
- `BITNET_CLI`
  - Used in: 1 locations
- `BITNET_STDIN`
  - Used in: 1 locations
- `BUILDX_BAKE_ENTITLEMENTS_FS`
  - Used in: 1 locations
- `CACHE_DIR`
  - Used in: 2 locations
- `CACHE_REGISTRY`
  - Used in: 1 locations
- `CACHE_TAG`
  - Used in: 1 locations
- `CGO_CFLAGS`
  - Used in: 2 locations
- `CGO_ENABLED`
  - Used in: 3 locations
- `CGO_LDFLAGS`
  - Used in: 2 locations
- `CI`
  - Used in: 4 locations
- `CTX_CACHE_REDIS`
  - Used in: 1 locations
- `CTX_CACHE_WARM`
  - Used in: 1 locations
- `DEBUG`
  - Used in: 3 locations
- `DEVSTACK_SKIP_PREREQS`
  - Used in: 4 locations
- `DEVUP_FORCE_BUILD`
  - Used in: 1 locations
- `DEVUP_SKIP_BUILD`
  - Used in: 1 locations
- `DEVUP_TEST`
  - Used in: 1 locations
- `EMBED_CA_FILE`
  - Used in: 1 locations
- `EMBED_ENDPOINT`
  - Used in: 1 locations
- `EMBED_ONNX_MODEL`
  - Used in: 3 locations
- `EMBED_TLS_CERT`
  - Used in: 1 locations
- `EMBED_TLS_KEY`
  - Used in: 1 locations
- `ENABLE_BACKCHANNEL`
  - Used in: 1 locations
- `ENABLE_CACHE_REGISTRY`
  - Used in: 1 locations
- `ENABLE_STREAMING`
  - Used in: 5 locations
- `ENERGY_MANAGER_GRPC_PORT`
  - Used in: 1 locations
- `ENFORCE_TIMING`
  - Used in: 1 locations
- `ENVIRONMENT`
  - Used in: 1 locations
- `FANTASY_WORLD`
  - Used in: 1 locations
- `FASHION_MNIST_PATH`
  - Used in: 1 locations
- `FFMPEG_ARGS`
  - Used in: 1 locations
- `FFMPEG_BIN`
  - Used in: 2 locations
- `FFMPEG_CODEC`
  - Used in: 1 locations
- `FFMPEG_SHARD_ARGS`
  - Used in: 1 locations
- `FLUXIBRI_AUTO_CLEAN`
  - Used in: 1 locations
- `FLUXIBRI_CONTROLLER`
  - Used in: 2 locations
- `FLUXIBRI_DIR`
  - Used in: 1 locations
- `FLUXIBRI_ENV`
  - Used in: 1 locations
- `FLUXIBRI_LOADENV_DIR`
  - Used in: 1 locations
- `FLUXIBRI_MULTINODE_ENABLED`
  - Used in: 2 locations
- `FLUXIBRI_NODE_ID`
  - Used in: 2 locations
  - Used in: 1 locations
- `FLUXIBRI_NONINTERACTIVE`
  - Used in: 5 locations
- `FLUXIBRI_PLATFORMS`
  - Used in: 1 locations
- `FLUXIBRI_REPO_ROOT`
  - Used in: 1 locations
  - Used in: 2 locations
- `FLUXIBRI_RETRIEVER_TOPK`
  - Used in: 1 locations
- `FLUXIBRI_ROLE`
  - Used in: 1 locations
- `FLUXIBRI_ROOT`
  - Used in: 1 locations
- `FLUXIBRI_SERVICE`
  - Used in: 1 locations
- `FLUXIBRI_SHUTDOWN_FORCE`
  - Used in: 1 locations
- `FLUXIBRI_SHUTDOWN_GRACE`
  - Used in: 1 locations
- `FLUXIBRI_SKIP_COMPOSE_BUILD`
  - Used in: 1 locations
- `FLUXIBRI_SKIP_IMAGE_SYNC`
  - Used in: 1 locations
- `FLUXIBRI_TMP`
  - Used in: 5 locations
- `FLUXIBRI_TUI_DEBUG`
  - Used in: 1 locations
- `FLUXIBRI_TUI_NO_ALTSCREEN`
  - Used in: 1 locations
- `FLUXIBRI_TUI_NO_SCROLLBAR`
  - Used in: 1 locations
- `FLUXIBRI_TUI_PLAIN`
  - Used in: 1 locations
- `FLUXIBRI_VERSION`
  - Used in: 3 locations
- `FORMAT`
  - Used in: 1 locations
- `GIT_COMMIT`
  - Used in: 2 locations
- `GIT_SHA`
  - Used in: 2 locations
- `GLOVE_PATH`
  - Used in: 1 locations
- `GOARCH`
  - Used in: 1 locations
- `GOBIN`
  - Used in: 1 locations
- `GO_TAR`
  - Used in: 1 locations
- `GPU_BACKEND`
  - Used in: 2 locations
- `GPU_BACKEND_ONLY`
  - Used in: 1 locations
- `GPU_DEVICE`
  - Used in: 1 locations
- `GRPC_CA_FILE`
  - Used in: 4 locations
- `GRPC_CERT_FILE`
  - Used in: 4 locations
- `GRPC_CLIENT_CA`
  - Used in: 2 locations
- `GRPC_INSECURE`
  - Used in: 1 locations
- `GRPC_KEY_FILE`
  - Used in: 4 locations
- `GRPC_SERVER_NAME`
  - Used in: 1 locations
- `GRPC_SKIP_VERIFY`
  - Used in: 3 locations
- `HF_HUB_DOWNLOAD_TIMEOUT`
  - Used in: 1 locations
- `HNSW_DISTANCE`
  - Used in: 2 locations
- `HOME`
  - Used in: 1 locations
  - Used in: 3 locations
- `HW_INIT_UPDATE`
  - Used in: 1 locations
- `INTEGRATION_TEST`
  - Used in: 1 locations
- `IP_DETECT_HOST`
  - Used in: 1 locations
- `JOB_DEAD_STREAM`
  - Used in: 1 locations
- `JOB_TIMEOUT_AUTO`
  - Used in: 1 locations
- `KUBECONFIG`
  - Used in: 1 locations
- `LATENT_CONTEXT_TOPK`
  - Used in: 1 locations
- `LATENT_CONTEXT_VECTOR_LIMIT`
  - Used in: 1 locations
- `LATENT_DECODE_MODEL_PATH`
  - Used in: 2 locations
- `LATENT_DEFAULT_GAIN`
  - Used in: 1 locations
- `LATENT_HIDDEN_SIZE`
  - Used in: 1 locations
- `LATENT_MAX_LAYERS`
  - Used in: 1 locations
- `LATENT_MODEL_DECODE_INPUT`
  - Used in: 2 locations
- `LATENT_MODEL_DECODE_MODEL_PATH`
  - Used in: 1 locations
- `LATENT_MODEL_DECODE_OUTPUT`
  - Used in: 2 locations
- `LATENT_MODEL_DECODE_PATH`
  - Used in: 1 locations
- `LATENT_MODEL_DECODE_QUESTION`
  - Used in: 2 locations
- `LATENT_MODEL_LATENT_OUTPUT`
  - Used in: 2 locations
- `LATENT_MODEL_LATENT_SIZE`
  - Used in: 2 locations
- `LATENT_MODEL_PANEL_INPUT`
  - Used in: 2 locations
- `LATENT_PANEL_CAPACITY`
  - Used in: 1 locations
- `LATENT_PANEL_DECAY`
  - Used in: 1 locations
- `LATENT_PANEL_DIM`
  - Used in: 1 locations
- `LATENT_PLAN_LIMIT`
  - Used in: 1 locations
- `LATENT_REASONER_MODES`
  - Used in: 1 locations
- `LATENT_REFINE_MODEL_PATH`
  - Used in: 1 locations
- `LATENT_STORE_MAX_SESSIONS`
  - Used in: 2 locations
- `LATENT_SUMMARY_SIZE`
  - Used in: 1 locations
- `LATENT_WARP_STORE_PATH`
  - Used in: 4 locations
  - Used in: 1 locations
- `LATENT_WEBRESEARCH_TIMEOUT`
  - Used in: 1 locations
- `LLAMA_FLASH_ATTN`
  - Used in: 1 locations
- `LLAMA_RERANK_ENDPOINT`
  - Used in: 1 locations
- `LLAMA_ROPE_FREQ_BASE`
  - Used in: 1 locations
- `LLAMA_ROPE_FREQ_SCALE`
  - Used in: 1 locations
- `LLAMA_SERVER_HOST_PORT`
  - Used in: 1 locations
- `LLAMA_SERVER_MODEL`
  - Used in: 2 locations
- `LLMD_GATEWAY_URL`
  - Used in: 1 locations
- `LLMD_NAMESPACE`
  - Used in: 1 locations
- `LOG_FORCE_CONSOLE`
  - Used in: 1 locations
- `LOG_FORCE_JSON`
  - Used in: 1 locations
- `MCP_GATEWAY_PORT`
  - Used in: 1 locations
- `MDNS_DISCOVER_TIMEOUT`
  - Used in: 1 locations
- `MDNS_DISCOVER_TIMEOUT_MS`
  - Used in: 1 locations
- `MDNS_DOMAIN`
  - Used in: 1 locations
- `MDNS_HOSTNAME`
  - Used in: 1 locations
- `MDNS_SERVICE`
  - Used in: 1 locations
- `MEMVID_BENCH`
  - Used in: 1 locations
- `MEMVID_CACHE_TTL`
  - Used in: 1 locations
- `MEMVID_ENERGY_FILE`
  - Used in: 1 locations
- `MEMVID_ENERGY_MONITOR`
  - Used in: 1 locations
- `MEMVID_ENERGY_SOURCE`
  - Used in: 1 locations
- `MEMVID_ENERGY_WRAP_UJ`
  - Used in: 1 locations
- `MEMVID_HWACCEL`
  - Used in: 4 locations
- `MEMVID_JOBS`
  - Used in: 1 locations
- `MEMVID_KEEP_TEXT`
  - Used in: 1 locations
- `MEMVID_PATH`
  - Used in: 1 locations
- `MEMVID_PREVIEW`
  - Used in: 4 locations
- `MEMVID_PREVIEW_CODEC`
  - Used in: 1 locations
- `MEMVID_PREVIEW_CRF`
  - Used in: 1 locations
- `MEMVID_PREVIEW_DISABLE`
  - Used in: 3 locations
- `MEMVID_PREVIEW_FILTER`
  - Used in: 1 locations
- `MEMVID_PREVIEW_FPS`
  - Used in: 1 locations
- `MEMVID_PREVIEW_PATH`
  - Used in: 5 locations
- `MEMVID_PREVIEW_PRESET`
  - Used in: 1 locations
- `MEMVID_RS_BIN`
  - Used in: 1 locations
- `MICRO_MODEL_SHA256`
  - Used in: 1 locations
- `MODELS_FILE`
  - Used in: 2 locations
- `MODEL_CACHE_SERVER`
  - Used in: 1 locations
- `MODEL_PATH`
  - Used in: 1 locations
- `MODEL_REGISTRY`
  - Used in: 7 locations
- `NODE_BACKENDS`
  - Used in: 1 locations
- `NODE_MODELS`
  - Used in: 1 locations
- `NODE_REGISTRY_TTL`
  - Used in: 1 locations
- `NODE_TIER`
  - Used in: 1 locations
- `NODE_WARM_CACHE`
  - Used in: 1 locations
- `NO_DOTENV`
  - Used in: 4 locations
- `NO_ON_THE_FLY_BUILD`
  - Used in: 1 locations
- `OLLAMA_EMBED_MODEL`
  - Used in: 2 locations
- `OLLAMA_EMBED_URL`
  - Used in: 1 locations
- `ONNX_MODEL_PATH`
  - Used in: 5 locations
- `ONNX_MODEL_REPO`
  - Used in: 1 locations
- `ONNX_MODEL_SHA256`
  - Used in: 1 locations
- `OPENAI_API_KEY`
  - Used in: 1 locations
- `ORCHESTRATOR_ADVERTISE_ADDR`
  - Used in: 1 locations
- `ORCHESTRATOR_PORT`
  - Used in: 3 locations
- `OTEL_EXPORTER_OTLP_ENDPOINT`
  - Used in: 1 locations
- `OTEL_EXPORTER_OTLP_HEADERS`
  - Used in: 1 locations
- `OTEL_EXPORTER_OTLP_INSECURE`
  - Used in: 1 locations
- `OTEL_SERVICE_NAME`
  - Used in: 2 locations
- `OUT_FILE`
  - Used in: 2 locations
- `PATH`
  - Used in: 28 locations
- `PEP_TALK`
  - Used in: 1 locations
- `PHI_MINI_ENDPOINT`
  - Used in: 9 locations
- `PHI_MINI_STUB_DISABLE`
  - Used in: 1 locations
- `PHI_MINI_STUB_PORT`
  - Used in: 1 locations
- `PIPER_BIN`
  - Used in: 1 locations
- `PIPER_MODEL_PATH`
  - Used in: 1 locations
- `PROMPT_PREPROCESSOR_ENABLED`
  - Used in: 1 locations
- `REDIS_DB`
  - Used in: 4 locations
- `REDIS_FORCE_FREE`
  - Used in: 1 locations
- `REDIS_RS_HOST`
  - Used in: 5 locations
- `REDIS_SKIP_START`
  - Used in: 1 locations
- `REDIS_STREAMING_HOST`
  - Used in: 1 locations
- `REGISTRY_HOST`
  - Used in: 4 locations
- `REGISTRY_PORT`
  - Used in: 5 locations
- `REPO_ROOT`
  - Used in: 1 locations
- `REPO_URL`
  - Used in: 1 locations
- `REQUIRED_GO`
  - Used in: 1 locations
- `RETRIEVER_CA`
  - Used in: 1 locations
- `RETRIEVER_CERT`
  - Used in: 1 locations
- `RETRIEVER_ENDPOINT`
  - Used in: 1 locations
- `RETRIEVER_HOST`
  - Used in: 1 locations
- `RETRIEVER_HOST_PORT`
  - Used in: 4 locations
- `RETRIEVER_INSECURE`
  - Used in: 2 locations
- `RETRIEVER_KEY`
  - Used in: 1 locations
- `RETRIEVER_SERVER_NAME`
  - Used in: 1 locations
- `RS_INDEX_NAME`
  - Used in: 4 locations
- `RUN_DEVSTACK_TESTS`
  - Used in: 9 locations
- `RUN_SMOKE_TESTS`
  - Used in: 2 locations
- `RUN_TESTS`
  - Used in: 1 locations
- `RUN_WARP_BENCHMARKS`
  - Used in: 1 locations
- `SCHEDULER_STRATEGY`
  - Used in: 1 locations
- `SEARXNG_API_KEY`
  - Used in: 1 locations
  - Used in: 2 locations
- `SEARXNG_DISCOVER`
  - Used in: 1 locations
- `SERVICE_INSTANCE_ID`
  - Used in: 1 locations
- `SERVICE_NAME`
  - Used in: 1 locations
- `SERVICE_REGISTRY_DISCOVER_TIMEOUT`
  - Used in: 1 locations
- `SERVICE_REGISTRY_DISCOVER_TIMEOUT_MS`
  - Used in: 1 locations
- `SERVICE_REGISTRY_ENABLED`
  - Used in: 4 locations
- `SERVICE_REGISTRY_HEARTBEAT_INTERVAL`
  - Used in: 1 locations
- `SERVICE_REGISTRY_TTL`
  - Used in: 1 locations
- `SERVICE_REGISTRY_TTL_SEC`
  - Used in: 1 locations
- `SIFT1M_DATA_DIR`
  - Used in: 1 locations
- `SIFT1M_PATH`
  - Used in: 7 locations
- `SILERO_VAD_MODEL_PATH`
  - Used in: 1 locations
- `SKIP_INTEGRATION_TESTS`
  - Used in: 10 locations
- `SKIP_RS_INDEX`
  - Used in: 1 locations
- `SMALL_MODEL_SHA256`
  - Used in: 1 locations
- `STREAM_PROGRESS_INTERVAL_MS`
  - Used in: 1 locations
- `STREAM_PROGRESS_TOKENS`
  - Used in: 1 locations
- `TERM_PROGRAM`
  - Used in: 4 locations
- `TEST_CATEGORY`
  - Used in: 2 locations
- `TEST_PROFILE`
  - Used in: 2 locations
- `TLS_CERT`
  - Used in: 3 locations
- `TLS_KEY`
  - Used in: 3 locations
- `VERIFY_MODEL_HEADER`
  - Used in: 5 locations
- `VERSION`
  - Used in: 1 locations
- `VIRTUAL_ENV`
  - Used in: 1 locations
- `VLLM_TIMEOUT`
  - Used in: 1 locations
- `VOICE_CHANNELS`
  - Used in: 2 locations
- `VOICE_SAMPLE_RATE`
  - Used in: 2 locations
- `VOICE_SERVICE_ADDR`
  - Used in: 5 locations
- `VOICE_SERVICE_HOST`
  - Used in: 2 locations
- `VOICE_SERVICE_PORT`
  - Used in: 3 locations
- `VOICE_SIGNAL_ADDR`
  - Used in: 3 locations
- `VOICE_SIGNAL_TOKEN`
  - Used in: 1 locations
- `VOICE_SIGNAL_URL`
  - Used in: 1 locations
- `VULKAN_ADRENO_DETECTED`
  - Used in: 1 locations
- `WARP_ANALYSIS_GRPC_PORT`
  - Used in: 1 locations
- `WARP_ANALYSIS_METRICS_PORT`
  - Used in: 1 locations
- `WARP_BENCH_FULL`
  - Used in: 1 locations
- `WARP_BENCH_RESULTS`
  - Used in: 1 locations
- `WARP_DISABLE_MEMVID`
  - Used in: 1 locations
- `WARP_EMBED_ENDPOINT`
  - Used in: 6 locations
- `WARP_FALLBACK_REDIS`
  - Used in: 2 locations
- `WARP_FORCE_CPU_DECODE`
  - Used in: 1 locations
- `WARP_GPU_DECODER`
  - Used in: 1 locations
- `WARP_MEMVID_ENCODER`
  - Used in: 2 locations
- `WARP_MEMVID_ENCODER_STRICT`
  - Used in: 1 locations
- `WARP_PATH`
  - Used in: 3 locations
- `WARP_REFINER_MODE`
  - Used in: 2 locations
  - Used in: 1 locations
- `WARP_THREESTAGE_M1`
  - Used in: 1 locations
  - Used in: 1 locations
- `WARP_THREESTAGE_M2`
  - Used in: 1 locations
  - Used in: 1 locations
- `WARP_WARM_CACHE`
  - Used in: 1 locations
- `WEB_RESEARCH_ARCHIVE_BACKENDS`
  - Used in: 1 locations
- `WHISPER_ARGS`
  - Used in: 2 locations
- `WHISPER_BIN`
  - Used in: 2 locations
- `WHISPER_INTEGRATION_AUDIO`
  - Used in: 2 locations
- `WHISPER_INTEGRATION_BIN`
  - Used in: 2 locations
- `WHISPER_INTEGRATION_MODEL`
  - Used in: 2 locations
- `WHISPER_INTEGRATION_PROMPT`
  - Used in: 1 locations
- `WHISPER_MODEL_PATH`
  - Used in: 2 locations
- `WORKER_CLAIM_MIN_IDLE_MS`
  - Used in: 1 locations
- `WORKER_ENABLE_STREAMING`
  - Used in: 1 locations
- `WORKER_EXIT_AFTER_JOB`
  - Used in: 1 locations
- `WORKER_MAX_RETRIES`
  - Used in: 1 locations
- `WORKER_MICRO_LATENT_DECODE_MODEL`
  - Used in: 2 locations
- `WORKER_MICRO_LATENT_MODEL`
  - Used in: 2 locations
- `WORKER_NAME`
  - Used in: 1 locations
- `WORKER_ONESHOT`
  - Used in: 1 locations
- `WORKER_TARGET_TPS`
  - Used in: 1 locations
- `backend_registry`
  - Used in: 1 locations

## Hardcoded URLs (Top 20)

These should be replaced with configuration variables:

| File | Line | URL |
|------|------|-----|
| `cmd/api_server/main.go` | 242 | `localhost:9000")` |
| `cmd/api_server/main.go` | 378 | `http://"` |
| `cmd/axera_quick_prompt/main.go` | 121 | `http://localhost:11434"` |
| `cmd/axera_quick_prompt/main.go` | 187 | `http://localhost:8080"` |
| `cmd/axera_quick_prompt/main.go` | 235 | `http://localhost:11434/api/tags")` |
| `cmd/axera_quick_prompt/main.go` | 243 | `http://localhost:8080/v1/models")` |
| `cmd/config_helper/main.go` | 51 | `localhost:5000")` |
| `cmd/conky_exporter/main.go` | 73 | `127.0.0.1:"+port)` |
| `cmd/embed_server/main.go` | 159 | `http://localhost:8123"` |
| `cmd/energy_manager/main.go` | 252 | `127.0.0.1:"` |
| `cmd/envcompose-helper/main.go` | 17 | `localhost:5000",` |
| `cmd/envcompose-helper/main.go` | 17 | `localhost:5000,` |
| `cmd/envcompose-helper/main.go` | 35 | `localhost:5000")` |
| `cmd/fluxibri/bootstrap_worker.go` | 37 | `https://github.com/mfahsold/fluxibri_core.git"` |
| `cmd/fluxibri/bootstrap_worker.go` | 96 | `0.0.0.0:2375")` |
| `cmd/fluxibri/bootstrap_worker.go` | 100 | `0.0.0.0:2376")` |
| `cmd/fluxibri/build.go` | 90 | `http://localhost:8088")` |
| `cmd/fluxibri/build.go` | 100 | `http://localhost:8088"` |
| `cmd/fluxibri/build.go` | 136 | `http://localhost:8088"` |
| `cmd/fluxibri/check.go` | 165 | `https://github.com",` |

## Most Used Configuration Variables

| Variable | Usage Count |
|----------|-------------|
| `PATH` | 28 |
| `FFMPEG_PATH` | 17 |
| `REDIS_HOST` | 13 |
| `FLUXIBRI_BACKEND` | 12 |
| `REDIS_PORT` | 12 |
| `REDIS_PASSWORD` | 12 |
| `REDIS_HOST` | 11 |
| `SMALL_MODEL_PATH` | 10 |
| `SKIP_INTEGRATION_TESTS` | 10 |
| `ORCHESTRATOR_HOST` | 9 |
| `PHI_MINI_ENDPOINT` | 9 |
| `RUN_DEVSTACK_TESTS` | 9 |
| `CTX_STORE` | 8 |
| `REGISTRY` | 8 |
| `MODEL_REGISTRY` | 7 |
| `SIFT1M_PATH` | 7 |
| `LLAMA_SERVER_ENDPOINT` | 6 |
| `WARP_EMBED_ENDPOINT` | 6 |
| `REDIS_PORT` | 6 |
| `CTX_STORE` | 6 |

## Configuration Coverage Analysis

- **Coverage**: 194.4% (315/162)
- **Viper-managed**: 460 variables
- **Direct os.Getenv**: 83 variables

### Recommendation

✅ Excellent configuration coverage!

