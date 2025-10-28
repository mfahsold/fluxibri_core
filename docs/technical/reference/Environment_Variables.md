# Environment Variables Reference

*A single hummingbird's guide to all configuration variables.*

This document is the **single source of truth** for all Fluxibri
environment variables. Use this as your reference instead of scattered
examples across other documentation.

# # Configuration Loading

Fluxibri uses a hierarchical configuration system: 1. **Environment
variables** (highest priority) 2. `.env.local` file 3. `.env` file 4.
Built-in defaults

Use `config.LoadAll()` in Go code for proper loading.

# # Core System Variables

# ## Basic Configuration

  -------------------------------------------------------------------------
  Variable                 Default             Description
  ------------------------ ------------------- ----------------------------
  `FLUXIBRI_LOG_LEVEL`     `info`              Global log level (debug,
                                               info, warn, error)

  `FLUXIBRI_LOG_FORMAT`    `text`              Log format (text, json)

  `FLUXIBRI_CONFIG_PATH`   `.`                 Path to configuration files
  -------------------------------------------------------------------------

# ## Development Mode

  Variable              Default   Description
  --------------------- --------- -----------------------------
  `FLUXIBRI_DEV_MODE`   `false`   Enable development features
  `FLUXIBRI_DEBUG`      `false`   Enable debug logging
  `FLUXIBRI_TRACE`      `false`   Enable trace logging

# # Model Configuration

# ## Model Paths

  -----------------------------------------------------------------------------------------------
  Variable               Default                                     Description
  ---------------------- ------------------------------------------- ----------------------------
  `MODEL_CACHE`          `$HOME/fluxibri-models`                     Base directory for model
                                                                     storage

  `SMALL_MODEL_REPO`     `lm-kit/phi-3.5-mini-3.8b-instruct-gguf`    Small model repository

  `MICRO_MODEL_REPO`     `TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF`    Micro model repository

  `BIG_MODEL_REPO`       `microsoft/Phi-3-medium-4k-instruct-gguf`   Big model repository
  -----------------------------------------------------------------------------------------------

# ## Model Files

  ---------------------------------------------------------------------------------
  Variable               Default                       Description
  ---------------------- ----------------------------- ----------------------------
  `SMALL_MODEL_PATH`     `${MODEL_CACHE}/small.gguf`   Path to small model file

  `MICRO_MODEL_PATH`     `${MODEL_CACHE}/micro.gguf`   Path to micro model file

  `BIG_MODEL_PATH`       `${MODEL_CACHE}/big.gguf`     Path to big model file
  ---------------------------------------------------------------------------------

# ## Hugging Face

  ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Variable               Default                                                                                                                             Description
  ---------------------- ----------------------------------------------------------------------------------------------------------------------------------- ----------------------------
  `HF_TOKEN`             \``| Hugging Face API token | |`HUGGINGFACE_TOKEN`|`\${HF_TOKEN}`| Alternative token variable | |`HF_HUB_DOWNLOAD_TIMEOUT`|`900\`   Download timeout in seconds

  ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

# # Worker Configuration

# ## Worker Selection

  -----------------------------------------------------------------------------
  Variable                     Default             Description
  ---------------------------- ------------------- ----------------------------
  `WORKER_THREADS`             `0` (auto)          Number of worker threads (0
                                                   = auto-detect)

  `WORKER_NAME`                `hostname`          Worker identifier

  `WORKER_MAX_RETRIES`         `3`                 Maximum job retry attempts

  `WORKER_CLAIM_MIN_IDLE_MS`   `500`               Minimum idle time before
                                                   retry
  -----------------------------------------------------------------------------

# ## Worker Types

  --------------------------------------------------------------------------------------------------------------
  Variable               Default                                                    Description
  ---------------------- ---------------------------------------------------------- ----------------------------
  `MICRO_MODEL_PATH`     `` | Micro worker model path | | `SMALL_MODEL_PATH` | ``   Small worker model path

  `BIG_MODEL_PATH`       \`\`                                                       Big worker model path
  --------------------------------------------------------------------------------------------------------------

# # Backend Configuration

# ## Backend Selection

  -----------------------------------------------------------------------------------
  Variable                    Default                    Description
  --------------------------- -------------------------- ----------------------------
  `FLUXIBRI_BACKEND`          `localai`                  Default backend (localai,
                                                         llama.cpp, vllm, sglang)

  `LOCALAI_ENDPOINT`          `http://localhost:8080`    Host endpoint for the
                                                         LocalAI OpenAI-compatible
                                                         API

  `LOCALAI_STARTUP_MODEL`     `phi-2`                    Model identifier loaded when
                                                         the LocalAI service starts

  `LOCALAI_MODEL`             *(empty)*                  Override model name used for
                                                         API requests (falls back to
                                                         startup model)

  `LOCALAI_API_KEY`           *(empty)*                  Optional bearer token
                                                         required by the LocalAI
                                                         service

  `OLLAMA_ENDPOINT`           `http://localhost:11434`   REST endpoint for the Ollama
                                                         service

  `OLLAMA_API_KEY`            *(empty)*                  Optional bearer token for
                                                         secured Ollama deployments

  `OLLAMA_MODELS`             *(empty)*                  Comma-separated list of
                                                         models to pre-pull via
                                                         automation

  `OLLAMA_IMAGE`              `ollama/ollama:latest`     Container image used for the
                                                         Ollama service

  `OLLAMA_PORT`               `11434`                    Host port exposed for the
                                                         Ollama REST API

  `OLLAMA_DATA_DIR`           `$HOME/.ollama`            Host directory mounted into
                                                         the Ollama container for
                                                         model storage

  `ENABLE_BACKEND_SELECTOR`   `0`                        Enable intelligent backend
                                                         selection

  `BACKEND_SELECTION_MODE`    `auto`                     Selection mode (auto,
                                                         manual, performance, energy)

  `DEFAULT_BACKEND`           `llama.cpp`                Fallback backend
  -----------------------------------------------------------------------------------

# ## vLLM Backend

  ------------------------------------------------------------------------------------------
  Variable               Default                                Description
  ---------------------- -------------------------------------- ----------------------------
  `VLLM_MODEL`           `mistralai/Mistral-7B-Instruct-v0.2`   vLLM model repository

  `VLLM_PORT`            `8000`                                 vLLM server port

  `VLLM_ENDPOINT`        `http://localhost:8000`                vLLM server URL

  `VLLM_GPU_MEMORY`      `0.9`                                  GPU memory utilization
                                                                (0.0-1.0)
  ------------------------------------------------------------------------------------------

# ## SGLang Backend

  ----------------------------------------------------------------------------------------
  Variable               Default                              Description
  ---------------------- ------------------------------------ ----------------------------
  `SGLANG_MODEL`         `meta-llama/Llama-3.1-8B-Instruct`   SGLang model repository

  `SGLANG_PORT`          `30000`                              SGLang server port

  `SGLANG_ENDPOINT`      `http://localhost:30000`             SGLang server URL
  ----------------------------------------------------------------------------------------

# # Warp-Core Configuration

# ## Core Settings

  --------------------------------------------------------------------------------
  Variable               Default                      Description
  ---------------------- ---------------------------- ----------------------------
  `WARP_STORE_PATH`      `$HOME/.fluxibri/warp.gob`   Warp-Core store file path

  `WARP_LOG_LEVEL`       `info`                       Warp-Core logging level

  `WARP_USE_MODULAR`     `0`                          Enable modular architecture
  --------------------------------------------------------------------------------

# ## Performance Tuning

  Variable                      Default   Description
  ----------------------------- --------- ----------------------------
  `WARP_CANDIDATE_MULTIPLIER`   `5`       IVF candidate multiplier
  `WARP_TAU_FLOOR`              `0.12`    Minimum adaptive threshold
  `WARP_TAU_SCALE`              `1.5`     Adaptive threshold scaling
  `WARP_CBCR_CACHE_SIZE`        `10000`   CbCr cache size

# ## Memory Optimization

  Variable                Default    Description
  ----------------------- ---------- -------------------------------
  `WARP_MEMVID_CRF`       `23`       Video encoding quality (0-51)
  `WARP_MEMVID_PRESET`    `medium`   Encoding speed preset
  `WARP_MAX_LATENCY_MS`   `120`      Maximum acceptable latency
  `WARP_MIN_RESULTS`      `1`        Minimum results threshold

# ## GPU Settings

  Variable                Default   Description
  ----------------------- --------- ---------------------------------
  `WARP_ENABLE_GPU`       `0`       Enable GPU acceleration
  `WARP_GPU_DECODE`       `0`       Enable GPU video decoding
  `WARP_REFINE_INFLATE`   `3`       Refinement candidate multiplier

# # Redis Configuration

# ## Connection

  -----------------------------------------------------------------------------------------------------------
  Variable               Default                                                 Description
  ---------------------- ------------------------------------------------------- ----------------------------
  `REDIS_HOST`           `localhost`                                             Redis server hostname

  `REDIS_PORT`           `6379`                                                  Redis server port

  `REDIS_PASSWORD`       \``| Redis authentication password | |`REDIS_DB`|`0\`   Redis database number
  -----------------------------------------------------------------------------------------------------------

# ## Streams

  Variable            Default           Description
  ------------------- ----------------- --------------------------
  `JOB_STREAM`        `jobs.small`      Job stream name
  `JOB_DEAD_STREAM`   `jobs.dead`       Dead letter queue stream
  `CHAT_STREAM`       `chat.messages`   Chat message stream

# # Voice Services

# ## WebRTC

  Variable                 Default                    Description
  ------------------------ -------------------------- --------------------------
  `VOICE_WEBRTC_ENABLED`   `false`                    Enable WebRTC support
  `VOICE_SIGNAL_ADDR`      `:59100`                   Signaling server address
  `VOICE_SIGNAL_URL`       `http://localhost:59100`   Signaling server URL

# ## TTS (Piper)

  -----------------------------------------------------------------------------------------------------------
  Variable               Default                                                 Description
  ---------------------- ------------------------------------------------------- ----------------------------
  `PIPER_BIN`            `` | Path to Piper binary | | `PIPER_MODEL_PATH` | ``   Path to Piper model

  `PIPER_VOICE`          `en_US-amy-medium`                                      Voice to use
  -----------------------------------------------------------------------------------------------------------

# ## STT (Whisper)

  ------------------------------------------------------------------------------------------------------------------
  Variable                  Default                                                     Description
  ------------------------- ----------------------------------------------------------- ----------------------------
  `WHISPER_BIN`             `` | Path to Whisper binary | | `WHISPER_MODEL_PATH` | ``   Path to Whisper model

  `SILERO_VAD_MODEL_PATH`   \`\`                                                        Path to VAD model
  ------------------------------------------------------------------------------------------------------------------

# # Web Research

# ## Provider Configuration

  -----------------------------------------------------------------------------------
  Variable                           Default             Description
  ---------------------------------- ------------------- ----------------------------
  `WEB_RESEARCH_ENABLED`             `0`                 Enable web research

  `WEB_RESEARCH_PROVIDER_PRIORITY`   `brave,searxng`     Provider priority order

  `WEB_RESEARCH_DEFAULT_TIER`        `balanced`          Quality tier (cheap,
                                                         balanced, max_fidelity)
  -----------------------------------------------------------------------------------

# ## Brave Search

  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Variable               Default                                                                                                                                                                                                   Description
  ---------------------- --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- ----------------------------
  `BRAVE_API_KEY`        \``| Brave Search API key | |`BRAVE_ENDPOINT`|`https://api.search.brave.com/res/v1/web/search`| API endpoint | |`BRAVE_DEFAULT_LANGUAGE`|`en`| Default search language | |`BRAVE_DEFAULT_COUNTRY`|`US\`   Default search country

  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

# ## SearxNG

  -------------------------------------------------------------------------------
  Variable               Default                     Description
  ---------------------- --------------------------- ----------------------------
  `SEARXNG_ENDPOINT`     `https://searx.be/search`   SearxNG instance URL

  `SEARXNG_API_KEY`      \`\`                        Optional API key
  -------------------------------------------------------------------------------

# ## Reranking

  --------------------------------------------------------------------------------------------
  Variable               Default                                  Description
  ---------------------- ---------------------------------------- ----------------------------
  `RERANK_ENABLE`        `0`                                      Enable reranking

  `RERANK_PROVIDER`      `llama-server`                           Reranking provider (overlap,
                                                                  rrf, onnx, llama-server)

  `RANKER_MODEL_NAME`    `cross-encoder/ms-marco-MiniLM-L-6-v2`   ONNX model name
  --------------------------------------------------------------------------------------------

# # Latent Reasoning

# ## Core Settings

  ----------------------------------------------------------------------------
  Variable                    Default             Description
  --------------------------- ------------------- ----------------------------
  `LATENT_REASONER_ENABLED`   `0`                 Enable latent reasoning

  `LATENT_REASONER_ADDR`      `localhost:9105`    Latent reasoner address

  `LATENT_MODEL_PROVIDER`     `cpu`               Model provider (cpu, cuda,
                                                  tensorrt)
  ----------------------------------------------------------------------------

# ## Steering Vectors

  --------------------------------------------------------------------------------------------
  Variable                    Default                             Description
  --------------------------- ----------------------------------- ----------------------------
  `LATENT_STEERING_PATH`      `/models/cot_steering_vector.bin`   Steering vector path

  `LATENT_STEERING_ENABLED`   `0`                                 Enable steering vectors

  `LATENT_STEERING_WEIGHT`    `1.0`                               Steering weight multiplier
  --------------------------------------------------------------------------------------------

# # Orchestrator Configuration

# ## Core Settings

  Variable                   Default       Description
  -------------------------- ------------- -----------------------
  `ORCHESTRATOR_HOST`        `localhost`   Orchestrator hostname
  `ORCHESTRATOR_PORT`        `9000`        Orchestrator port
  `ORCHESTRATOR_GRPC_PORT`   `9001`        gRPC server port

# ## Job Management

  Variable              Default   Description
  --------------------- --------- --------------------------------------
  `JOB_TIMEOUT_AUTO`    `1`       Enable automatic timeout calculation
  `JOB_TIMEOUT_SEC`     `300`     Default job timeout
  `WORKER_TARGET_TPS`   `15`      Target tokens per second

# ## Session Management

  ---------------------------------------------------------------------------------
  Variable                         Default             Description
  -------------------------------- ------------------- ----------------------------
  `SESSION_MEMORY_ENABLED`         `0`                 Enable session memory

  `SESSION_MEMORY_MAX_SENTENCES`   `100`               Maximum sentences per
                                                       session

  `SESSION_MEMORY_TTL_SEC`         `86400`             Session memory TTL
  ---------------------------------------------------------------------------------

# # Network Configuration

# ## gRPC

  --------------------------------------------------------------------------------------------------------
  Variable               Default                                              Description
  ---------------------- ---------------------------------------------------- ----------------------------
  `GRPC_INSECURE`        `0`                                                  Disable TLS for gRPC

  `GRPC_CERT_FILE`       `` | TLS certificate file | | `GRPC_KEY_FILE` | ``   TLS private key file

  `GRPC_CA_FILE`         \`\`                                                 TLS CA certificate file
  --------------------------------------------------------------------------------------------------------

# ## HTTP/API

  Variable             Default       Description
  -------------------- ------------- ---------------------
  `API_HOST`           `localhost`   API server hostname
  `API_PORT`           `8100`        API server port
  `API_CORS_ENABLED`   `1`           Enable CORS

# # Monitoring

# ## Prometheus

  Variable               Default      Description
  ---------------------- ------------ ---------------------------
  `PROMETHEUS_ENABLED`   `1`          Enable Prometheus metrics
  `PROMETHEUS_PORT`      `8000`       Prometheus metrics port
  `PROMETHEUS_PATH`      `/metrics`   Metrics endpoint path

# ## Health Checks

  Variable                  Default     Description
  ------------------------- ----------- -----------------------
  `HEALTH_CHECK_ENABLED`    `1`         Enable health checks
  `HEALTH_CHECK_PATH`       `/health`   Health check endpoint
  `HEALTH_CHECK_INTERVAL`   `30s`       Health check interval

# # Build Configuration

# ## Go Build

  ----------------------------------------------------------------------------------------------------------------------------------------------------
  Variable               Default                                                                                          Description
  ---------------------- ------------------------------------------------------------------------------------------------ ----------------------------
  `GO_BUILD_TAGS`        \``| Additional build tags | |`GO_BUILD_RACE`|`0`| Enable race detection | |`CGO_ENABLED`|`1\`   Enable CGO

  ----------------------------------------------------------------------------------------------------------------------------------------------------

# ## Llama.cpp Build

  Variable               Default                Description
  ---------------------- ---------------------- ------------------
  `LLAMA_ARM_BASELINE`   `armv8-a`              ARM CPU baseline
  `LLAMA_LTO`            `1` (x86), `0` (ARM)   Enable LTO
  `LLAMA_OPENMP`         `1`                    Enable OpenMP
  `LLAMA_VULKAN`         `1`                    Enable Vulkan

# ## Docker Build

  Variable            Default       Description
  ------------------- ------------- -------------------
  `DOCKER_BUILDKIT`   `1`           Enable BuildKit
  `KO_DOCKER_REPO`    `ko.local`    Ko repository
  `REGISTRY_HOST`     `127.0.0.1`   Registry hostname
  `REGISTRY_PORT`     `5000`        Registry port

# # Development Variables

# ## Testing

  Variable           Default                    Description
  ------------------ -------------------------- -------------------------
  `TEST_ENV`         `0`                        Enable test environment
  `TEST_REDIS_URL`   `redis://localhost:6379`   Test Redis URL
  `TEST_TIMEOUT`     `30s`                      Test timeout

# ## Debugging

  Variable         Default   Description
  ---------------- --------- -------------------------------
  `DEBUG_HTTP`     `0`       Enable HTTP request debugging
  `DEBUG_GRPC`     `0`       Enable gRPC debugging
  `DEBUG_WORKER`   `0`       Enable worker debugging

# # Deprecated Variables

> **Note:** These variables are deprecated and will be removed in future
> versions.

  Variable            Replacement                   Deprecation Date
  ------------------- ----------------------------- ------------------
  `FLUXIBRI_LOG`      `FLUXIBRI_LOG_LEVEL`          2025-10-01
  `WORKER_INSECURE`   `GRPC_INSECURE`               2025-10-01
  `REDIS_URL`         `REDIS_HOST` + `REDIS_PORT`   2025-10-01

# # Usage Examples

# ## Basic Setup

``` bash
# Essential variables
export HF_TOKEN="hf_your_token_here"
export MODEL_CACHE="$HOME/fluxibri-models"
export FLUXIBRI_LOG_LEVEL="info"

# Start Fluxibri
./fluxibri up
```

# ## Development Mode

``` bash
# Enable development features
export FLUXIBRI_DEV_MODE="1"
export FLUXIBRI_DEBUG="1"
export FLUXIBRI_LOG_LEVEL="debug"

# Use local models
export SMALL_MODEL_PATH="/path/to/local/model.gguf"
export FLUXIBRI_BACKEND="localai"
```

# ## Production Mode

``` bash
# Production settings
export FLUXIBRI_LOG_LEVEL="warn"
export FLUXIBRI_LOG_FORMAT="json"
export GRPC_INSECURE="0"
export GRPC_CERT_FILE="/path/to/cert.pem"
export GRPC_KEY_FILE="/path/to/key.pem"
```

# # Related Documentation

-   **[Configuration System
    Guide](../guides/Configuration_System.md)** - How to use the
    configuration system
-   **[Commands Reference](../reference/Commands.md)** - CLI commands
    and patterns
-   **[Setup Decision Tree](../guides/Setup_Decision_Tree.md)** - Choose
    the right setup approach
-   **[Troubleshooting
    Guide](../guides/Troubleshooting_Consolidated.md)** - Common
    configuration issues

------------------------------------------------------------------------

*This environment variables reference is the single source of truth. If
you find conflicting information elsewhere, this document takes
precedence.*
