---
title: "Environment Variables"
updated: 2026-01-09
---

*A humble hummingbird ushers us in.*

# Environment Variables

Fluxibri uses a concise set of environment variables to configure each
component.

This guide collects all essential settings from `.env`. The values are
loaded by the `config` package (based on Viper) and can be overridden
with CLI flags if needed. Inline comments after an unescaped `#` are
ignored, so feel free to annotate your configuration. Like a hummingbird
aligning its flight path, `.env` now mirrors `.env.example` exactly. The
example groups settings by purpose while `.env` keeps the same order
without comments.

See the [Quickstart section](../../1_tutorials/quickstart_tldr.md) for when these
variables are required.

# ## Backend selection and CPU tuning

-   `FLUXIBRI_BACKEND`: selects the inference backend for workers.
    Common values:
    - `ollama` (default) -- OpenAI-compatible REST backend served by
        the ollama container (`ollama_ENDPOINT`).
    - `llama.cpp` -- CPU/Vulkan fallback for constrained nodes or
        embedding-only deployments.
    - `vllm` -- GPU-first backend with automatic batch sizing and
        streaming via the OpenAI-compatible server.
    - `onnx` -- worker_pico CPU inference path used for latent
        refinement and energy-aware guardrails.
    - `bitnet` -- CPU-first BitNet draft (requires building Go
        programs with `-tags=bitnet`).
-   `VLLM_ENDPOINT`: base URL of the vLLM OpenAI-compatible server
    (default `http://localhost:8000`).
-   `VLLM_GPU_MEMORY_UTILIZATION`: fraction of GPU memory (0-1) that
    vLLM may allocate. Lower this when sharing the GPU with other
    services.
-   `VLLM_MAX_MODEL_LEN`: hard cap on context length accepted by vLLM;
    set to match the model's supported window.
-   `VLLM_TENSOR_PARALLEL`: number of GPUs participating in tensor
    parallelism. Leave at `1` unless you deploy multi-GPU inference.
-   `BITNET_CLI`: optional path to an external BitNet CLI used to stream
    tokens when `FLUXIBRI_BACKEND=bitnet`.
-   `BITNET_STDIN=1`: write the prompt to stdin when using `BITNET_CLI`.
-   `WORKER_THREADS`: thread count hint propagated to the Go scheduler
    and native backends. The worker sets `GOMAXPROCS`, `OMP_NUM_THREADS`
    and `GGML_N_THREADS` to this value.

# # Automatic loading

A nimble hummingbird only sips from each bloom once. `config.LoadAll()`
uses the `godotenv` library to read `.env` and prepares Viper with sane
defaults. New commands simply call the helper:

``` go
if err := config.LoadAll(); err != nil {
    log.Fatal(err)
}
fmt.Println(config.DocsRoot())
```

Once the Go CLI invokes `config.LoadAll()`, shell scripts no longer need
to `source .env` directly. The helper relies on `godotenv` to populate
the environment for you.

# ## Configuration precedence

`config.LoadAll()` combines every supported source before Viper hands
out values. The precedence from lowest to highest is:

1.  Built-in defaults (`pkg/config/config.go`, `pkg/config/env.go`).
2.  `.env`, then `.env.local` -- merged and normalised by `LoadEnv`.
3.  Existing process environment variables (runtime overrides, CI
    exports, `dev-up`).
4.  Optional `config.toml` in the repository root.
5.  A final `viper.AutomaticEnv()` pass, so environment variables
    (including the sanitised `.env` values) win over TOML entries when
    both exist.

Leave a key out of `.env` if you want the shared `config.toml` value to
surface. Always reach for `config.GetStringWithFallback()` and its
siblings instead of `os.Getenv` so every call site respects the same
ordering.

# ## Simple helper

*A single flutter fetches the right value.*

Prefer the helpers in `pkg/config` when you need a single value with a
fallback:

``` go
port := config.GetStringWithFallback("PROM_PORT", "8000")
```

This keeps the value in sync with Viper's precedence order (env vars →
`.env.local` → `.env` → defaults) without touching `os.Getenv` directly.

Older setups relied on `scripts/loadenv.sh` to export every variable.
That file was removed. Use `fluxibri env-info` to print all active
settings after `config.LoadAll()` has prepared the environment.

# ## Clean test runs

*A fresh breeze sweeps away lingering secrets.*

Set `NO_DOTENV=1` when running `go test ./...` so `config.Load()` and
`config.LoadEnv()`/`config.LoadAll()` ignore `.env` and `.env.local`.
This keeps local values from interfering with `t.Setenv` calls or other
test settings.

**Takeaway:** run `NO_DOTENV=1 go test ./...` to keep tests predictable.

# ## Secrets (future-ready)

Fluxibri does not manage production secrets yet, but we already follow
the industry guidance from the Google SRE Workbook (2020) and AWS
re:Invent 2022 on config management:

-   **Single access point** -- application code reads runtime values
    exclusively through helpers in `pkg/config`. When we adopt a secrets
    manager we can swap the loader without touching call sites.
-   **No accidental leakage** -- helpers avoid logging raw values;
    `fluxibri   env-info` masks credentials, and panic paths never dump
    full env state.
-   **Defined precedence** -- future secrets will override `.env.local`
    / `.env` but still honour our existing hierarchy (Secrets Manager →
    env vars → `.env.local` → `.env` → defaults). The migration plan in
    `Config_Migration_Strategy.md` documents this order so deploys stay
    predictable.
-   **Rotation ready** -- long-lived services can rerun
    `config.LoadAll()`; once a remote backend supports refresh hooks we
    only need to trigger periodic reloads.

> Contributors: keep `.env.local` out of version control, avoid copying
> env snapshots into tickets, and prefer secret stores for anything
> sensitive.

# ## Proto/Tooling for LatentReasoner

-   Install Protocol Buffers compiler and Go plugins to generate
    LatentReasoner stubs:
    - `protoc --version` should print a version; install from your
        package manager if missing.
    - `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest`
    - `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest`
-   Generate Go stubs:
    - `protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latent/latent.proto`
-   Build tags: pass `-tags=latentpb` to enable the LatentReasoner
    client wrappers that depend on generated code.
-   Python worker (optional for dev):
    - `python -m pip install grpcio grpcio-tools torch`
    - `python -m grpc_tools.protoc -I proto --python_out=workers/latent_steer --grpc_python_out=workers/latent_steer proto/fluxibri/latent/latent.proto`

# ## Latent reasoning runtime

*A careful hover keeps decoder inputs aligned.*

-   `LATENT_MODEL_PROVIDER=cpu|cuda|tensorrt` --- selects the ONNX
    Runtime backend used by the latent runner.
-   `LATENT_MODEL_THREADS` --- optional override for intra-op threads
    (defaults to provider runtime).
-   `LATENT_MODEL_LATENT_SIZE` --- expected latent array length
    (defaults to `32`).
-   `LATENT_MODEL_VECTOR_DIM` --- panel/vector dimension expected by the
    ONNX graph (defaults to `256`).
-   `LATENT_MODEL_PANEL_INPUT` --- ONNX tensor name for the incoming
    panel vectors (default `panel`).
-   `LATENT_MODEL_LATENT_OUTPUT` --- ONNX tensor name that emits refined
    latents (default `latent`).
-   `LATENT_MODEL_DECODE_INPUT` --- tensor name fed into the decoder
    stage (default `latent`).
-   `LATENT_MODEL_DECODE_OUTPUT` --- tensor name carrying the short
    answer (default `short_answer`).
-   `LATENT_MODEL_DECODE_QUESTION` --- optional tensor name for question
    conditioning; leave empty when the model does not expose it.
-   `LATENT_DECODE_MODEL_PATH` --- path to an optional decoder ONNX
    file; leave unset to reuse the refine model for both stages.

# ## Performance & Timeouts

-   `WORKER_THREADS` --- override CPU threads used by workers. Defaults
    to logical cores; `ENERGY_MODE=eco|balanced` caps threads unless
    explicitly set.
-   `ENERGY_MODE` --- controls the global energy profile. The runtime
    now resolves this through `pkg/warpstore/energy` which exposes a
    typed `Profile` (`Eco`, `Balanced`, `Performance`). Services call
    `energy.SetCurrent(profile)` to propagate the canonical mode to the
    environment and to downstream helpers like `energy.Current()` /
    `energy.FromEnv()`. This ensures thread caps, scheduler tier
    selection, and refinement strategies consume a single source of
    truth instead of re-parsing strings.
-   `ENABLE_KV_CACHE=1` --- keep KV cache warm for faster repeated
    prompts.
-   `JOB_TIMEOUT_SEC` --- default per‑job timeout (seconds). Default:
    60.
-   `JOB_TIMEOUT_AUTO=1` --- enable dynamic timeout scaling from
    `max_tokens` and `WORKER_TARGET_TPS` (default 15). Adds a +5s margin
    and never reduces below `JOB_TIMEOUT_SEC`.
-   `WORKER_TARGET_TPS` --- hint for timeout autoscaling
    (tokens/second). Default: 15.
-   `STREAM_FLUSH_INTERVAL_MS` / `STREAM_FLUSH_CHARS` --- tune streaming
    flush cadence.
-   OpenMP defaults --- the worker exports `OMP_NUM_THREADS`, plus
    `OMP_PROC_BIND=close` and `OMP_PLACES=cores` to reduce thread
    migration on SMP/NUMA.

# ### Event-Based Timeout System (NEW)

Fluxibri implements an event-based timeout system that accommodates
ARM64 cold starts (69s TTFT) while maintaining P95 \<15s latency:

-   `INACTIVITY_TIMEOUT_SIMPLE_SEC` --- Inactivity timeout for simple
    queries (default: 210s). Job is killed if no progress
    (tokens/status) for this duration.
-   `INACTIVITY_TIMEOUT_MEDIUM_SEC` --- Inactivity timeout for medium
    queries (default: 300s).
-   `INACTIVITY_TIMEOUT_COMPLEX_SEC` --- Inactivity timeout for complex
    queries (default: 420s).
-   `ABSOLUTE_TIMEOUT_SIMPLE_SEC` --- Absolute timeout for simple
    queries (default: 300s). Safety net for runaway jobs.
-   `ABSOLUTE_TIMEOUT_MEDIUM_SEC` --- Absolute timeout for medium
    queries (default: 600s).
-   `ABSOLUTE_TIMEOUT_COMPLEX_SEC` --- Absolute timeout for complex
    queries (default: 900s).

**Architecture**: Two-tier timeout system replaces rigid deadline-based
timeouts: 1. **Inactivity Timeout**: Sliding window that resets on each
token/status event (accommodates slow TTFT) 2. **Absolute Timeout**:
Safety net for runaway jobs (max total duration)

**ARM64 Optimization**: 210s inactivity timeout allows for 69s TTFT on
ARM64 CPU while maintaining performance on warm cache (9.4s avg).

# ## Reranker configuration

*A focused glide lets the hummingbird choose the right bloom first.* The
reranking stage shortlists search hits before the orchestrator spends
tokens explaining them.

-   `RERANK_ENABLE=1` --- turn on reranking; default is `0` so workers
    skip the extra scoring pass.
-   `RERANK_PROVIDER=overlap|rrf|onnx|llama-server` --- choose the
    implementation: the lightweight token-overlap heuristic, Reciprocal
    Rank Fusion, an ONNX cross-encoder, or an external llama.cpp rerank
    endpoint.
-   `RANKER_MODEL_NAME=cross-encoder/ms-marco-MiniLM-L-6-v2` ---
    required when `RERANK_PROVIDER=onnx`; the exporter downloads the
    specified Hugging Face cross-encoder.
-   `RERANK_WORKER_URL=http://localhost:8085` --- target URL for the
    llama.cpp rerank microservice; ignored by other providers.
-   `RERANK_CONCURRENCY` --- optional limit to parallel rerank requests
    when the provider runs out-of-process (defaults to number of logical
    cores).
-   `RERANK_SCORE_THRESHOLD` --- discard low-confidence documents early;
    0.0 keeps every candidate.

Pair reranking with `WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng` and
`WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp` when you want richer context
without overloading public engines.

# ## Chat memory

The API server can persist conversational context in Redis when clients
pass a `conversation_id` to `/v1/chat/completions`.

-   `CHAT_TTL_SEC` --- TTL of chat history per conversation (default
    86400).
-   `CHAT_HISTORY_MAX` --- limit of stored messages per conversation
    (default 30; newest kept).

# # Redis

*A quick wingbeat steadies our caches.*

  -------------------------------------------------------------------------------------
  Variable                     Description
  ---------------------------- --------------------------------------------------------
  `REDIS_HOST`                 Hostname of the Redis server

  `REDIS_PORT`                 Redis port number (default `6379`)

  `REDIS_DB`                   Database index used for connections

  `REDIS_URL`                  Full Redis URL (overrides host/port; may include
                               password and DB index)

  `REDIS_PASSWORD`             Password for the Redis server when `requirepass` is
                               enabled

  `REDIS_SKIP_START`           Skip starting `redis-stack-server` in `fluxibri up`;
                               wait for `REDIS_HOST`/`REDIS_PORT`

  `SKIP_INTEGRATION_TESTS`     Skip Docker-based integration tests when `1` (default).
                               Set to `0` to run them.

  `NO_DOTENV`                  Prevent `config.Load()` and `config.LoadEnv()` from
                               reading `.env`/`.env.local`

  `REDIS_AUTO_PORT`            Pick a free port when `REDIS_PORT` is already busy

  `REDIS_FORCE_FREE`           Kill the process occupying `REDIS_PORT` before starting
                               Redis

  `REDIS_RS_HOST`              Hostname for the RediSearch instance (fallback
                               `REDIS_HOST`)

  `REDIS_RS_PORT`              Port of the RediSearch instance (fallback `REDIS_PORT`)

  `RS_DISTANCE_METRIC`         Vector distance metric for RediSearch (`COSINE` or `L2`,
                               default `COSINE`)

  `RS_INITIAL_CAP`             Initial capacity for the HNSW index (default `1000`)

  `RS_HNSW_M`                  Number of bidirectional links per layer (default `16`)

  `RS_EF_CONSTRUCTION`         Search depth used when building the HNSW graph (default
                               `200`)

  `REDIS_MODULES_DIR`          Directory with optional Redis modules; defaults to
                               `/usr/lib/redis/modules/`

  `REDIS_PUBSUB_TIMEOUT`       Timeout in seconds for Redis PubSub commands

                               Use `config.RedisPubSubTimeout()` to read the value as a
                               duration.

  `REDIS_STREAM_BLOCK_MS`      Milliseconds `XREADGROUP` calls block while waiting for
                               new entries (default `5000`).

                               Increase to reduce idle wake-ups; use
                               `config.RedisStreamBlock()` for the parsed value.

  `REDIS_STREAM_BACKOFF_MS`    Maximum exponential backoff applied after Redis errors
                               before retrying (default `2000`).

                               Clamped to the block interval when larger; read via
                               `config.RedisStreamBackoff()`.

  `STREAM_FLUSH_INTERVAL_MS`   Milliseconds between partial publish flushes when
                               streaming tokens (default `120`).

                               Applies to simple/big workers via
                               `config.StreamFlushInterval()`; lower for latency,
                               higher for efficiency.

  `STREAM_FLUSH_CHARS`         Buffered character count that triggers a token flush
                               (default `64`, minimum clamp to `16`).

                               Tune alongside the interval so Redis Pub/Sub traffic
                               stays balanced (read with `config.StreamFlushChars()`).

  `REDIS_POOL_SIZE`            Maximum idle connections per client; defaults to `100`

  `REDIS_POOL_TIMEOUT_MS`      Milliseconds to wait for a free slot; defaults to
                               `30000`
  -------------------------------------------------------------------------------------

A nimble wing may carry a password. When `REDIS_URL` is set the Go code
parses it via `redis.ParseURL` to honour credentials and DB numbers.
logs to STDOUT. `fluxibri up` creates the folder automatically. The
developer helper `fluxibri up` now does the same, ensuring Redis starts
with a writable directory. When `REDIS_PORT` is occupied and
`REDIS_AUTO_PORT` is unset, it assumes an external instance and waits
for `REDIS_HOST`/`REDIS_PORT` to respond. When a free port is chosen
automatically, `fluxibri up` overrides the `port` setting in
`redis.conf` by passing `--port $REDIS_PORT` to `redis-stack-server`.
When `REDIS_PASSWORD` is set, the developer helper
`scripts/start_redis_stack.sh` appends `requirepass $REDIS_PASSWORD` to
`redis.conf` before launching the container. Run the helper from the
repository root (the same flow `fluxibri up` uses internally) or set
`REDIS_CONF` to an absolute path when running it elsewhere so Docker
mounts the file correctly. Manual `docker compose` commands are no
longer part of the supported workflow. `redis-stack-server` already
includes common modules like RediSearch. Additional libraries from
`REDIS_MODULES_DIR` are only loaded when the binary name does not
contain `redis-stack-server`. When the server prints
`overcommit_memory is set to 0`, follow the steps in
[Troubleshooting](Troubleshooting.md#docker-environment) to update the
kernel setting.

# # Model Paths

  ---------------------------------------------------------------------------
  Variable                 Description
  ------------------------ --------------------------------------------------
  `SMALL_MODEL_PATH`       Path to the small model. Tests default to Gemma-3n

  `MICRO_MODEL_PATH`       Path to micro models for low-power boards

  `BIG_MODEL_PATH`         Path to the large Mistral model

  `BIG_MODEL_NAME`         Internal alias for the large model

  `DOC_INDEX_PATH`         File for the document index

  `EMBEDDING_MODEL_NAME`   Hugging Face name of the embedding model

  `SMALL_MODEL_REPO`       Hugging Face repo for the small model (ID or full
                           URL)

  `MICRO_MODEL_REPO`       Repository for the micro model (ID or full URL)

  `BIG_MODEL_REPO`         Repo for the large model (ID or full URL)

  `MODEL_CACHE`            Base directory for all models

  `MODEL_CACHE_SERVER`     Optional network share for `MODEL_CACHE`

  `SAMBA_USER`             Username for the Samba share when using
                           `mount_model_cache.sh`

  `SAMBA_PASS`             Password for the Samba share when using
                           `mount_model_cache.sh`

  `PHI3_PATH`              Alias for `SMALL_MODEL_PATH` within `MODEL_CACHE`

  `MICRO_PATH`             Alias for `MICRO_MODEL_PATH` within `MODEL_CACHE`

  `MISTRAL_PATH`           Alias for `BIG_MODEL_PATH` within `MODEL_CACHE`

  `LLAMA31_PATH`           Alias for `LLAMA31_MODEL_PATH` within
                           `MODEL_CACHE`

  `QWEN25_PATH`            Alias for `QWEN25_MODEL_PATH` within `MODEL_CACHE`

  `QWEN25_CODER_PATH`      Alias for `CODER_MODEL_PATH` within `MODEL_CACHE`

  `DEEPSEEK_CODER_PATH`    Alias for `CODER_ALT_MODEL_PATH` within
                           `MODEL_CACHE`

  `GEMMA2_PATH`            Alias for `GEMMA2_MODEL_PATH` within `MODEL_CACHE`
  ---------------------------------------------------------------------------

When `PHI3_PATH` points to a directory the filename is derived from
`SMALL_MODEL_REPO`. Set `PHI3_PATH` to a file path to override
`SMALL_MODEL_PATH`. \| `MODEL_REGISTRY` \| Base URL for `fluxibri pull`
downloads \| \| `SMALL_MODEL_SHA256` \| Expected SHA256 sum for the
small model \| \| `MICRO_MODEL_SHA256` \| Expected SHA256 sum for the
micro model \| \| `BIG_MODEL_SHA256` \| Expected SHA256 sum for the
large model \| \| `ONNX_MODEL_SHA256` \| Expected SHA256 sum for the
ONNX model \| \| `MODELS_FILE` \| YAML file with `name`, `src`, `path`
and `sha256` entries \| The sample `generations.yaml` lists three base
models used by the workers. \| `MODEL_UPDATE_INTERVAL_SEC` \| Seconds
between automatic model pulls (default `3600`) \| \| `LLAMA_CPP_SHA256`
\| SHA256 for `llama.cpp.tar.gz` snapshots \| \| `LLAMA_CPP_REV` \| Git
revision for `llama.cpp` (default `master`) \| \| `VERIFY_MODEL_HEADER`
\| Set to `1` to validate the GGUF header \| \|
`MODEL_SYNC_INTERVAL_SEC` \| Seconds between orchestrator model sync
checks (default 3600) \|

Only `SMALL_MODEL_PATH` and `SMALL_MODEL_REPO` are required for a
minimal setup. \| `MICRO_MODEL_REPO` \| Repository for the micro model
(ID or full URL) \| Define the `BIG_MODEL_*` variables when you want to
run the large worker.

The sample `.env.example` stores weights under `${MODEL_CACHE}`
(defaults to `$HOME/fluxibri-models`). Set `MODEL_CACHE` to a different
directory or network share if needed: Our hummingbird needs a safe nest
for its weights. Ensure `${MODEL_CACHE}` points to a user-writable
directory and create it with `mkdir -p $MODEL_CACHE` before running
`fluxibri model env`. You can override the cache location per run by
prefixing the command with `MODEL_CACHE=/path/to/dir`.

``` bash
# Tiny sanity-check model
MICRO_MODEL_PATH=${MODEL_CACHE}/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf
# MICRO_MODEL_REPO=TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF

# Small general-purpose baseline
SMALL_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
# SMALL_MODEL_REPO=lm-kit/phi-3.5-mini-3.8b-instruct-gguf

# Large default for llama-server
BIG_MODEL_PATH=${MODEL_CACHE}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
# BIG_MODEL_REPO=TheBloke/Mistral-7B-Instruct-v0.2-GGUF

# Optional extras mirrored in .env.example
# LLAMA31_MODEL_PATH=${MODEL_CACHE}/meta-llama-3.1-8b-instruct/Meta-Llama-3.1-8B-Instruct-Q4_K_M.gguf
# QWEN25_MODEL_PATH=${MODEL_CACHE}/qwen2.5-7b-instruct/Qwen2.5-7B-Instruct-Q4_K_M.gguf
# CODER_MODEL_PATH=${MODEL_CACHE}/qwen2.5-coder-7b-instruct/Qwen2.5-Coder-7B-Instruct-Q4_K_M.gguf
# CODER_ALT_MODEL_PATH=${MODEL_CACHE}/deepseek-coder-6.7b-instruct/deepseek-coder-6.7b-instruct.Q4_K_M.gguf
```

The Compose example mounts `./models/mistral-7b-instruct-v0.2` to
`/models/mistral-7b-instruct-v0.2`. `worker_micro` then reads
`${MICRO_MODEL_PATH}` from this directory.

`fluxibri up` and `devstack` automatically download any missing weights.
The ONNX model is fetched only when that backend is selected. Both
helpers load `.env` with `set -u` temporarily disabled so variables can
reference each other without strict ordering. Leading and trailing
whitespace on each line is trimmed automatically so stray spaces at the
start will not break the parser. To fetch all configured models manually
for an offline build run:

``` bash
go run ./cmd/update_models
go run ./cmd/verify_models --check-architecture   # validate SMALL_MODEL_PATH, BIG_MODEL_PATH and ONNX_MODEL_PATH
```

*A quick wingbeat checks the architecture.* Run the verify command again
after fetching the Phi-3.5 and Mistral weights so both baseline tiers
are confirmed. The GGUF inspector now accepts the full curated set
(TinyLlama, Phi-3.5, Mistral, Llama 3.1, Qwen, DeepSeek Coder, Gemma 2).
Takeaway: verify your micro weights right after the download.

See [Dev Up Workflow](Dev_Up_Workflow.md) for the remaining setup steps
including `setup_llama_cpp.sh` and environment helpers. \## Context
Building

  -------------------------------------------------------------------------------------
  Variable                   Description
  -------------------------- ----------------------------------------------------------
  `CTX_DOC_DIR`              Folder containing documents to ingest

  `CTX_PERSIST_PATH`         Persistent index file of the context builder

  `CTX_ONESHOT`              Run the context builder once and exit (`1` to enable)

  `CTX_BUILD_WARP`           When `1`, `cmd/context_builder` also emits a Warp-Core
                             index (same as `--warp`)

  `CTX_EMBED_MODEL`          Embedding model for the context builder

  `RANKER_MODEL_NAME`        Cross-encoder for reranking retrieval results

  `CTX_TOP_K`                Number of returned documents

  `CTX_STORE`                Retrieval backend preference (tries `warp` → `memvid` →
                             `redissearch`; set `redissearch` to opt out)

  `CTX_INDEX_REDIS`          Push snippets into RediSearch when running
                             `context_builder` (`1` to enable)

  `MEMVID_PATH`              Location of the MP4 file used by the Memvid store (default
                             `CTX_DOC_DIR/memvid.mp4`)

  `WARP_STORE_PATH`          Location of the Warp metadata file (default
                             `<CTX_PERSIST_PATH>` with `.warp.gob` suffix). Alias:
                             `WARP_PATH`.

  `WARP_MEMVID_PATH`         Path to the MP4 container holding Cb/Cr residuals. Derived
                             automatically from `WARP_STORE_PATH`.

  `WARP_SEGMENT_DIR`         Directory where residual video segments and thumbnails are
                             staged. Auto-derived.

  `WARP_Y_INDEX_PATH`        Binary dump of the 1‑D Y index; used for warm restarts and
                             diagnostics. Auto-derived.

  `WARP_Y_INDEX_MODE`        Override the coarse index backend (`linear`, `learned`,
                             `quantised`). Empty = auto-select.

  `WARP_Y_INDEX_MAX_ERROR`   Learned index positional error bound (ε). Lower values
                             tighten anchor spacing; default `1024`.

  `WARP_Y_INDEX_WINDOW`      Learned index base candidate window. Higher widens the
                             scan radius; default `2048`.

  `WARP_DISABLE_MEMVID`      Set to `1` to skip Memvid video encoding and keep
                             residuals in-memory (useful in CI)

  `WARP_WARM_CACHE`          Warm-load residuals into RAM during build (`1` to enable)

  `WARP_FORCE_CPU_DECODE`    Force Memvid residual decoding to run on the CPU (`1` to
                             enable)

  `WARP_GPU_DECODER`         Preferred GPU decoder backend for residuals (`cuda`,
                             `vulkan`)

  `WARP_GPU_PROFILE`         GPU profile shortcut (for example `adreno` selects the
                             Vulkan decoder by default)

  `MEMVID_RS_BIN`            Path to the optional `memvid-rs` binary used for encoding
                             and searches

  `FFMPEG_PATH`              ffmpeg executable used by the Go implementation (default
                             `ffmpeg`, must be in `PATH`)

                             Tests rely on `testbin/ffmpeg-dummy` which simply invokes
                             `ffmpeg`.

  `FFMPEG_CODEC`             Video codec passed to ffmpeg (set `h264_nvenc` for GPU
                             acceleration, default `libx264rgb`)

  `FFMPEG_ARGS`              Extra ffmpeg arguments for encoding, e.g. `-c:v prores_ks`

  `MEMVID_JOBS`              Number of parallel workers when building the MP4 index
                             (defaults to CPU count)

  `MEMVID_KEEP_TEXT`         Keep segment text in memory after loading (`1`) or decode
                             on demand (`0`, default `1`)

  `MEMVID_CACHE_TTL`         Duration search results remain cached (`0` disables)

  `MEMVID_ENERGY_MONITOR`    Enable per-operation energy sampling for Memvid
                             (`auto`/`1` to activate, default off)

  `MEMVID_ENERGY_FILE`       Override the energy counter path used for sampling
                             (defaults to first detected RAPL sensor)

  `MEMVID_ENERGY_WRAP_UJ`    Override wraparound range in microjoules when the energy
                             counter resets (optional)

  `MEMVID_PREVIEW`           When `1`/`true`, emit a playback-friendly copy
                             (`*.preview.mp4`) next to the primary Memvid file

  `MEMVID_PREVIEW_PATH`      Absolute/relative path for the preview output; setting
                             this also enables preview generation

  `MEMVID_PREVIEW_DISABLE`   Force-disable previews even when other settings request
                             them

  `MEMVID_PREVIEW_FILTER`    Optional ffmpeg filter graph for the preview transcode
                             (`scale=256:-2:flags=neighbor` default)

  `MEMVID_PREVIEW_CODEC`     Codec for the preview (`libx264` default). Use `_CRF`,
                             `_PRESET`, `_FPS` for fine tuning
  -------------------------------------------------------------------------------------

*A quick wingbeat brings video support.* The base Docker image installs
`ffmpeg` via `apt-get`, readying the CLI for MP4 encoding. Local runs
should `apt-get install ffmpeg` if the binary is missing.

*Keep that CLI handy for the Memvid tests.* Run
`scripts/check_prereqs.sh` to confirm the dependency. On Debian-based
systems use `sudo apt-get install ffmpeg`; macOS users can
`brew install ffmpeg`. You must have `ffmpeg` installed before running
`fluxibri devstack` or the integration tests. Missing it leads to early
failures in `fluxibri check` and `TestSmokeStartupShutdown`. With
`--strict` the command returns an error like `'ffmpeg' not found` so CI
jobs fail fast. `CTX_DOC_DIR` can point to a mounted share or any folder
synced from another system. The import script and Go services read from
this location.

If `CTX_STORE` is blank or set to `warp`, the retriever now prefers the
Warp-Core store. It first attempts to load `WARP_STORE_PATH` /
`WARP_PATH` (default `<CTX_PERSIST_PATH>.warp.gob`). `config.LoadAll()`
now auto-populates `WARP_STORE_PATH`, `WARP_MEMVID_PATH`,
`WARP_SEGMENT_DIR`, and `WARP_Y_INDEX_PATH` so all tooling shares a
consistent view of the store layout. When the build was compiled without
the `warp_core` tag or the metadata is missing, the service
automatically falls back to Memvid and, finally, RediSearch.

`WARP_CORE_FORCE=1` forces the CLI to include the `warp_core` build tag
even when `CTX_STORE` stays on another backend. Conversely,
`WARP_CORE_DISABLE=1` skips the tag, useful when debugging a misbehaving
MP4/warp artefact without editing `.env`.

When `CTX_STORE=memvid`, the retriever tries the Memvid MP4 artefacts
first. If the file is absent the Go stub builds a temporary index from
`CTX_DOC_DIR` by piping PNG frames into `ffmpeg` (configurable via
`FFMPEG_PATH`). Each frame keeps a 64-pixel width and rounds heights to
even numbers so the default `-pix_fmt yuv420p` succeeds. You can pass
custom `FFMPEG_ARGS` or point `MEMVID_RS_BIN` to the Rust encoder for
GPU acceleration. Should Memvid fail to load or build, the service still
proceeds with the RedisSearch fallback so requests keep flowing.

Set `CTX_STORE=redissearch` to skip the experimental backends entirely.
This keeps compatibility with the original setup, which simply waits for
the Redis Stack container to report healthy status. Unknown values log a
warning and follow the default warp → memvid → redis order.

The bundled `.env` now opts into Warp-Core (`CTX_STORE=warp`). Switch
back to `redissearch` if you need the legacy behaviour during incident
response.

For distributed deployments mount `CTX_PERSIST_PATH`, the derived
`WARP_PATH`, and the Memvid MP4 directory on a shared volume (NFS,
Samba, FluxShare). Workers then load identical artefacts regardless of
host. When `MEMVID_PREVIEW=1` the additional `*.preview.mp4` file offers
a quick VLC-friendly sanity check without touching the lossless primary
archive.

# # gRPC Server

  ------------------------------------------------------------------------------------
  Variable                       Description
  ------------------------------ -----------------------------------------------------
  `ORCHESTRATOR_HOST`            Hostname of the gRPC orchestrator

  `ORCHESTRATOR_GRPC_PORT`       gRPC port of the orchestrator (default `9000`)

  `GRPC_CERT_FILE`               Path to the TLS certificate for incoming connections

  `GRPC_KEY_FILE`                Private key paired with `GRPC_CERT_FILE`

  `GRPC_CA_FILE`                 CA bundle used to verify client certificates

  `GRPC_KEEPALIVE_TIME_SEC`      Seconds between keepalive pings (default `300`)

  `GRPC_KEEPALIVE_TIMEOUT_SEC`   Timeout in seconds for keepalive responses (default
                                 `20`)
  ------------------------------------------------------------------------------------

Clients also use these values when dialing other gRPC services so idle
connections drop quickly.

A tiny helper signs the wings for local flights. Run
`scripts/ops/setup_tls.sh` to generate self-signed certs. Integration
tests rely on the resulting files.

| `RETRIEVER_ADDR` \| gRPC address of the retriever service (default
  `localhost:9001`) \|
| `JOB_TIMEOUT_SEC` \| Maximum time in seconds to wait for job results.
  The orchestrator and workers share this deadline (default `60`) \|
| `RETRIEVER_TIMEOUT_SEC` \| Timeout in seconds for retrieval requests
  (default `10`) \|
| `REDIS_HEALTH_INTERVAL_SEC` \| Seconds between Redis health checks
  (default `10`) \|
| `CTX_TOP_K` \| How many documents the orchestrator requests from the
  retriever (default `4`) \|
| `PEP_TALK` \| Short motivational line prefixed to the user query \|
| `FANTASY_WORLD` \| Optional story framing inserted before the question
  \|
| `JOB_QUEUE_SMALL` \| Redis stream for the small worker queue (default
  `jobs.small`) \|
| `JOB_QUEUE_MICRO` \| Redis stream for the micro worker queue (default
  `jobs.micro`) \|
| `JOB_QUEUE_BIG` \| Redis stream for the big worker queue (default
  `jobs.big`) \|
| `JOB_QUEUE_VOICE` \| Redis stream for the voice worker queue (default
  `jobs.voice`) \|
| `FLUXIBRI_BACKEND` \| Backend used by the workers (`ollama`,
  `llama.cpp`, `onnx`, `vllm`, `tensorrt`, `llama-server`, `bitnet`) \|
| `VLLM_ENDPOINT` \| URL of the vLLM/TensorRT server (default
  `http://localhost:8000`) \|
| `LLAMA_SERVER_ENDPOINT` \| URL of the llama-server backend (default
  `http://localhost:8081`) \|
| `PHI_MINI_ENDPOINT` \| URL of the phi-mini embedding service (default
  `http://localhost:8123`; see `DefaultEndpoint` in
  `pkg/embedding/phi_mini.go`). Quickstart/`fluxibri up` launch the
  local stub automatically when unset unless a gRPC embed address is
  provided. \|
| `PHI_MINI_STUB_DISABLE` \| Set to `1`/`true` to skip starting the
  local phi-mini stub even when `CTX_STORE=warp`. \|
| `PHI_MINI_STUB_PORT` \| Override the listening port for the local
  phi-mini stub (default `8123`). \|

Set this variable when the retriever should fetch embeddings from a tiny
phi-mini container. Memvid automatically calls `/embed` on that URL for
each segment once the endpoint is present.

When you deploy a production-grade embedding service, set
`PHI_MINI_ENDPOINT` before running Quickstart or `fluxibri up` (or
export `PHI_MINI_STUB_DISABLE=1`) so the automation skips the local
stub.

# ## Embedding gRPC

When `CTX_STORE=warp`, Dev Up prefers a local gRPC embedding service. If
none is configured, it starts `cmd/embed_server` automatically on a free
port and exports `EMBED_GRPC_ADDR`. When this variable is present, the
CLI adds the `embed_grpc` build tag for dependent binaries and
suppresses the HTTP phi‑mini stub.

  -----------------------------------------------------------------------
  Variable                                     Description
  -------------------------------------------- --------------------------
  `EMBED_GRPC_ADDR`                            Address of the embedding
                                               gRPC server
                                               (e.g. `127.0.0.1:8125`).
                                               When set, clients prefer
                                               gRPC for embeddings and
                                               the build includes tag
                                               `embed_grpc`.

  `EMBED_INSECURE`                             Set to `1`/`true` to
                                               disable TLS and use
                                               plaintext gRPC (default
                                               `0`).

  `EMBED_CA_FILE`                              Path to a CA bundle for
                                               verifying the server
                                               certificate. Optional;
                                               defaults to system roots
                                               when unset.

  `EMBED_TLS_CERT`                             Client TLS certificate for
                                               mutual TLS, when required
                                               by the server. Optional.

  `EMBED_TLS_KEY`                              Private key matching
                                               `EMBED_TLS_CERT`.
                                               Optional.

  `EMBED_ONNX_MODEL`                           Optional override for the
                                               ONNX embedding model used
                                               by `cmd/embed_server`
                                               (defaults to
                                               `ONNX_MODEL_PATH`).
  -----------------------------------------------------------------------

The embedding server (`cmd/embed_server`, behind the `embed_grpc` tag)
also accepts `--addr`, `--ca`, `--cert`, `--key`, and `--model` flags.
TLS is enabled by default; pass `--insecure` (or set `EMBED_INSECURE=1`)
only when debugging. When compiled with the `onnx` tag, `--model` (or
`EMBED_ONNX_MODEL` / `ONNX_MODEL_PATH`) selects the ONNX Runtime model
used for SnapDragon/ARM64 deployments.

# # Voice worker

*A gentle trill keeps the audio path in tune.*

  ----------------------------------------------------------------------------------------
  Variable                       Description
  ------------------------------ ---------------------------------------------------------
  `VOICE_QUEUE`                  Redis stream read by `worker_voice` (default
                                 `jobs.voice`).

  `WHISPER_BIN`                  Path to the `whisper` executable compiled from
                                 `whisper.cpp`. Required for transcription.

  `WHISPER_MODEL_PATH`           GGML model used by the voice worker. Required for
                                 transcription.

  `WHISPER_THREADS`              Optional worker thread count forwarded to the binary;
                                 defaults to the energy-aware cap and inherits
                                 `WORKER_THREADS` when set.

  `WHISPER_ARGS`                 Extra CLI flags appended when invoking the binary.

  `VOICE_SAMPLE_RATE`            Target sample rate (Hz) when normalising audio with
                                 ffmpeg (default `16000`).

  `VOICE_CHANNELS`               Target channel count when normalising audio (default
                                 `1`).

  `VOICE_STT_BACKEND`            Selects the transcription backend (`whisper`, future
                                 backends like `granite`).

  `VOICE_CORRECTOR`              Transcript correction stage (`none`, `llm`).

  `VOICE_CORRECTOR_MODEL_PATH`   Override GGUF path for the LLM corrector (falls back to
                                 `SMALL_MODEL_PATH`).

  `VOICE_CORRECTOR_PROMPT`       Custom prompt shown to the LLM corrector (defaults to a
                                 Fluxibri-specific instruction).

  `VOICE_CORRECTOR_MAX_TOKENS`   Maximum tokens the corrector may emit (default `64`).

  `VOICE_WAKE_FILE`              Path to a watched file updated by the wake-word detector;
                                 touches mark activation.

  `VOICE_SERVICE_ADDR`           gRPC listen address for the standalone voice service
                                 (overrides `VOICE_SERVICE_HOST/PORT`).

  `VOICE_SERVICE_HOST`           Hostname for the voice service when `VOICE_SERVICE_ADDR`
                                 is unset (default `0.0.0.0`).

  `VOICE_SERVICE_PORT`           Port for the voice service when `VOICE_SERVICE_ADDR` is
                                 unset (default `59052`).

  `VOICE_SIGNAL_ADDR`            Optional HTTP listen address for WebRTC signalling
                                 (`/webrtc/offer`).

  `VOICE_SIGNAL_URL`             Base URL of the signalling endpoint used by the API
                                 server bridge (e.g., `http://127.0.0.1:59100`).

  `VOICE_SIGNAL_TOKEN`           Shared bearer token required by signalling endpoints
                                 (HTTP + REST bridge).

  `VOICE_WEBRTC_ENABLED`         Enables WebRTC features in the API server/voice service
                                 when set (`true`/`1`).

  `PIPER_BIN`                    Path to the Piper TTS executable for `SynthesizeSpeech`.

  `PIPER_MODEL_PATH`             Path to the Piper voice model (`.onnx`) for TTS
                                 synthesis.

  `SILERO_VAD_MODEL_PATH`        Optional Silero ONNX model path; when set, the voice
                                 service prefers Silero VAD.
  ----------------------------------------------------------------------------------------

| `LLAMA_SERVER_MODEL` \| GGUF file loaded by the llama-server container
  (default `/models/llama-2-13b-chat.Q4_K_M.gguf`) \|
| `LLAMA_SERVER_IMAGE` \| Container image for the llama server (default
  `ghcr.io/ggml-org/llama.cpp:server-cuda`) \|
| `LLAMA_GPU_LAYERS` \| Number of model layers to offload to the GPU
  (`0` keeps everything on CPU) \|
| `LLAMA_ARG_MODEL_DRAFT` \| Optional GGUF path for the speculative
  decoding draft model. When unset, llama-server skips drafts entirely.
  \|
| `LLAMA_ARG_DRAFT_MAX` \| Maximum tokens produced per speculative
  decoding step (leaves llama.cpp default when empty). \|
| `LLAMA_ARG_DRAFT_MIN` \| Minimum tokens per speculative decoding step
  (default `0`). \|
| `LLAMA_ARG_DRAFT_P_MIN` \| Minimum acceptance probability for
  speculative tokens (default `0.80`). \|
| `ONNX_MODEL_PATH` \| Path to the ONNX model when
  `FLUXIBRI_BACKEND=onnx` (default
  `${MODEL_CACHE}/phi-3-mini-4k-instruct/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx`)
  \|
| `ONNX_MODEL_REPO` \| Hugging Face repo with the ONNX weights (default
  `microsoft/Phi-3-mini-4k-instruct-onnx`) \|
| `ORCHESTRATOR_ADDR` \| Address of the orchestrator gRPC service
  (`$ORCHESTRATOR_HOST:$ORCHESTRATOR_GRPC_PORT`) \|
| `API_PORT` \| Port for the optional OpenAI-compatible server (default
  `8100`; the server exits when busy) \|
| `GRPC_CERT_FILE` \| Path to the TLS certificate used by the gRPC
  server \|
| `GRPC_KEY_FILE` \| Private key matching `GRPC_CERT_FILE` \|
| `GRPC_CA_FILE` \| CA bundle for verifying client certificates \|

`PEP_TALK` and `FANTASY_WORLD` are loaded during startup. Restart the
orchestrator to apply any changes.

The quantized Phi‑3 ONNX model consists of two files: the `.onnx` graph
and an accompanying `.onnx.data` file. Place them in the same directory
and set `ONNX_MODEL_PATH` to the `.onnx` file. The download helpers now
expand `microsoft/Phi-3-mini-4k-instruct-onnx` (and compatible
overrides) to the nested `cpu_and_mobile/...` location automatically, so
Quickstart, `fluxibri model env`, and the orchestrator use the same
source without manual tweaks. The helper links the `.onnx.data`
companion automatically when the variable contains a filename, even if
the `.onnx` file already exists.

Fluxibri uses the `ollama` backend by default so workers talk to the
ollama container via its OpenAI-compatible REST API. Set
`FLUXIBRI_BACKEND=llama.cpp` to switch back to the in-process CGO
backend, or `FLUXIBRI_BACKEND=onnx` when you want to experiment with
ONNX or point the workers to a remote GPU server.

Embeddings are served via `/v1/embeddings` on the same endpoint when
using `llama-server` as a fallback. Workers also accept a `--backend`
flag to override the variable for a single run. Our tiny flier can still
rely on ONNX for pure CPU runs when no GPU server is available. Set
`FLUXIBRI_BACKEND=llama.cpp` to stick with the CGO library. If you need
a different server, set `FLUXIBRI_BACKEND` accordingly. For instance:
`FLUXIBRI_BACKEND=llama.cpp ./fluxibri up` forces the helper to compile
`llama.cpp` and run without a GPU server. To offload layers to a GPU,
set `LLAMA_GPU_LAYERS` to a small number. Values around `20` work for a
7B model with 8 GB of VRAM. The helper detects available GPUs via
`workerutil.GPUNames`, which first calls `nvidia-smi`, then tries
`rocm-smi --showproductname`, and finally scans `lspci` when both tools
are missing.

Set `LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server` for a pure
CPU build. The default `server-cuda` variant expects an NVIDIA GPU.
`fluxibri` detects this automatically---when `nvidia-smi` is missing and
the variable remains unset it falls back to the CPU image and logs the
choice. When you know no GPU is available, export the variable yourself
before running `fluxibri devstack` to skip the check entirely. Variables
exported in the shell override values from `.env`, allowing quick
experiments without editing the file.

# ## llama-server model path

Like a hummingbird returning to its favourite bloom, the llama-server
expects `/models/llama-2-13b-chat.Q4_K_M.gguf` when `LLAMA_SERVER_MODEL`
stays unset. Compose mounts the local `./models` directory to `/models`
inside the container. Set `LLAMA_SERVER_MODEL=/models/your-model.gguf`
before running `fluxibri up` to load other weights.

`fluxibri up` exposes the service on `http://localhost:8081` while
containers communicate via `http://llama_server:8080`. Keep that mapping
in mind when overriding the endpoint.

The retriever service itself listens on `RETRIEVER_PORT`. When
`fluxibri up` assigns a free port, it also sets `RETRIEVER_ADDR` to
`localhost:$RETRIEVER_PORT`. See the [Retriever guide](Retriever.md) for
a full list of options.

# ## Prompt and retrieval toggles

  -----------------------------------------------------------------------
  Variable                      Description
  ----------------------------- -----------------------------------------
  `PROMPT_PREPROCESSOR`         When set to `1`, the orchestrator runs
                                the prompt preprocessor before each
                                request. It canonicalises the question,
                                emits sub-tasks and guidance, and appends
                                the plan to the final prompt.

  `FOCUS_MODE_SENTENCES`        Enable sentence-level Focus Mode (`1`) so
                                the orchestrator keeps only the highest
                                scoring sentences from each document.

  `FOCUS_MODE_MAX_SENTENCES`    Upper bound for sentences per document
                                when Focus Mode is active (default `3`,
                                valid range `1–8`).

  `RERANK_ENABLE`               Set to `1` to invoke the cross-encoder
                                reranker when multiple snippets are
                                returned. Falls back to lexical overlap
                                when disabled or on error.

  `RERANK_PROVIDER`             Choose the reranker backend.
                                `llama-server` (default) calls
                                `${LLAMA_SERVER_ENDPOINT}/v1/rerank`; set
                                `overlap` to fall back to lexical
                                scoring.
  -----------------------------------------------------------------------

# ## Web research providers

  -------------------------------------------------------------------------------------------
  Variable                              Description
  ------------------------------------- -----------------------------------------------------
  `WEB_RESEARCH_ENABLED`                Toggle (`1`) that lets the planner call the
                                        experimental web research pipeline for fresh context.

  `WEB_RESEARCH_PROVIDER_PRIORITY`      Comma-separated provider order (`brave,searxng` by
                                        default). The first available provider handles the
                                        query.

  `WEB_RESEARCH_CACHE_TTL`              Cache retention for fetched pages (Go duration
                                        syntax, default `5m`).

  `WEB_RESEARCH_MAX_PARALLEL_FETCHES`   Upper bound for concurrent HTTP fetches per query
                                        (default `3`).

  `WEB_RESEARCH_MAX_SNIPPETS`           Maximum number of snippets returned to the
                                        planner/LLM (default `6`).

  `WEB_RESEARCH_USER_AGENT`             User-Agent string advertised by the fetcher; set it
                                        to an internal contact address/domain. Default
                                        `"FluxibriWebResearch/1.0 (+https://fluxibri.ai)"`;
                                        keep the quotes if you source the file in a shell.

  `WEB_RESEARCH_FRESHNESS_DEFAULT`      Pipeline-wide fallback freshness window
                                        (e.g. `past_week`). Provider-specific overrides can
                                        still apply.

  `WEB_RESEARCH_DEFAULT_LANGUAGE`       Optional default language hint (IETF BCP 47)
                                        propagated to providers.

  `WEB_RESEARCH_DEFAULT_COUNTRY`        Optional ISO 3166-1 alpha‑2 country hint propagated
                                        to providers.

  `WEB_RESEARCH_ALLOW_ROBOTS_BYPASS`    Leave at `0`. When set to `1`, robots.txt denials are
                                        ignored (only for controlled offline tests).

  `WEB_RESEARCH_DEFAULT_TIER`           Default quality tier (`cheap`, `balanced`,
                                        `max_fidelity`).

  `WEB_RESEARCH_ARCHIVE_TTL`            TTL for the on-disk/Redis archive (inherits cache TTL
                                        when empty).

  `WEB_RESEARCH_ARCHIVE_MAX_DOCS`       Maximum number of archived documents kept before
                                        trimming (default `200`).

  `WEB_RESEARCH_ARCHIVE_BACKENDS`       Comma list of archive backends; supports `redis` and
                                        `warp`.

  `WEB_RESEARCH_WARP_PATH`              Optional override for the Warp archive metadata
                                        (`.warp.gob`).

  `WEB_RESEARCH_DOMAIN_ALLOWLIST`       Optional comma-separated allowlist (hostnames). When
                                        set, only listed domains are fetched.

  `WEB_RESEARCH_DOMAIN_DENYLIST`        Optional comma-separated denylist (hostnames) that
                                        will be dropped before fetching.

  `WEB_RESEARCH_ENABLE_PII_FILTER`      Drop snippets containing basic PII patterns (emails,
                                        SSNs) when set to `1`.

  `WEB_RESEARCH_ENABLE_MODERATION`      Enable a lightweight keyword moderation guardrail
                                        (`1`) to filter potentially sensitive content.

  `BRAVE_API_KEY`                       API key for the Brave Search integration. Required
                                        when Brave is the primary provider.

  `BRAVE_ENDPOINT`                      Optional Brave base URL override (default
                                        `https://api.search.brave.com`).

  `BRAVE_FRESHNESS_DEFAULT`             Freshness window passed to Brave (e.g. `past_day`,
                                        `past_week`). Falls back to
                                        `WEB_RESEARCH_FRESHNESS_DEFAULT`.

  `BRAVE_DEFAULT_LANGUAGE`              Preferred language hint for Brave queries (overrides
                                        `WEB_RESEARCH_DEFAULT_LANGUAGE`).

  `BRAVE_DEFAULT_COUNTRY`               Two-letter country code biasing Brave Search results
                                        (`US`, `DE`, etc.). Falls back to
                                        `WEB_RESEARCH_DEFAULT_COUNTRY`.

  `SEARXNG_ENDPOINT`                    Base URL of the SearxNG fallback instance
                                        (e.g. `https://search.example.com`).

  `SEARXNG_API_KEY`                     Optional SearxNG token when the endpoint enforces
                                        per-client authentication.
  -------------------------------------------------------------------------------------------

# ## Latent Space Computing (LSC)

Fluxibri's LSC infrastructure implements continuous latent reasoning
based on Meta's Coconut paper. See [Latent Space
Computing](../concepts/Latent_Space_Computing.md) for architecture
details.

  -------------------------------------------------------------------------
  Variable                        Description
  ------------------------------- -----------------------------------------
  `REASON_MODE`                   Select reasoning mode: `classic` for
                                  traditional chain-of-thought, `latent`
                                  for LSC pipeline (default `classic`).

  `LATENT_STORE_MAX_SESSIONS`     Maximum number of latent panels cached in
                                  memory (default `1000`). Each session
                                  uses \~35KB.

  `JOB_QUEUE_PICO`                Redis stream name for worker_pico jobs
                                  (default `jobs.pico`).

  `LATENT_PANEL_SIZE`             Target number of vectors per latent panel
                                  (default `64`, range `16-128`).

  `LATENT_VECTOR_DIM`             Embedding dimensionality for latent
                                  panels (default `512`, typical range
                                  `256-768`).

  `LATENT_ITERATIONS`             Number of pico-level iterations (k-NN
                                  hops, clustering) before decoding
                                  (default `3`).

  `LATENT_KNN_K`                  k value for k-nearest neighbor searches
                                  within panels (default `5`).

  `LATENT_CLUSTER_K`              k value for k-means clustering when
                                  summarizing panels (default `8`).

  `LATENT_PROJECT_TARGET_DIM`     Target dimensionality for
                                  Johnson-Lindenstrauss projection (default
                                  `256`).

  `LATENT_ENABLE_PERCEIVER`       Enable Perceiver-lite refinement in
                                  worker_micro (`1` to enable, default
                                  `0`).

  `LATENT_PERCEIVER_ARRAY_SIZE`   Fixed latent array size for
                                  Perceiver-lite (default `32`).

  `LATENT_BENCHMARK_MODE`         Enable A/B benchmarking: `both` runs both
                                  classic and latent, `latent_only` or
                                  `classic_only` for single mode (default
                                  empty = no benchmarking).
  -------------------------------------------------------------------------

**Memory estimation**: With `LATENT_STORE_MAX_SESSIONS=1000`,
`LATENT_PANEL_SIZE=64`, and `LATENT_VECTOR_DIM=512`, expect \~35MB RAM
for the panel store. Reduce max sessions or panel size for
memory-constrained environments.

**Performance targets**: Worker_pico operations run in \~100μs-1ms on
CPU. LSC aims for 50-80% token reduction vs. classic CoT while
maintaining accuracy.

# # Monitoring

  ---------------------------------------------------------------------------------
  Variable                   Description
  -------------------------- ------------------------------------------------------
  `PROM_PORT`                Port of the Prometheus exporter. Metrics are available
                             at `http://localhost:$PROM_PORT/metrics`. Tests set
                             `PROM_PORT=0` to pick a free port

  `CONKY_METRICS_FILE`       Path to the JSON snapshot written by Conky (default
                             `/tmp/fluxi_metrics.json`)

  `GRAFANA_URL`              URL used by the FluxiDesk monitor tab (default
                             `http://localhost:3000`)

  `PPROF_PORT`               Port of the optional pprof server (default `6060`)

  `ENABLE_PPROF`             Start the pprof server when set to `true` (default
                             `false`)

  `ENABLE_FLIGHT_RECORDER`   Capture the last few seconds of execution via the
                             FlightRecorder (Go 1.25+ only)
  ---------------------------------------------------------------------------------

# # Logging

  ------------------------------------------------------------------------------------
  Variable             Description
  -------------------- ---------------------------------------------------------------
  `LOG_LEVEL`          Console log level for the root logger

  `LOG_TOKEN_STREAM`   Emit every streamed token to the worker logs when `1`; keep
                       disabled in production to avoid excessive log volume.

  `GRPC_LOGGING`       Enable gRPC logging interceptors (0 to disable). When active
                       the interceptors log method name, status code, duration and
                       remote address.

  `FLUXIBRI_DEBUG`     Enable debug output in dev scripts (also respected by
                       `ONNX_DEBUG`)

  `VERBOSE`            Print each executed command in helper scripts
  ------------------------------------------------------------------------------------

See [Logging](Logging.md) for more details. `LOG_FILE` sets the path to
the log file written by `fluxibri up`.

Fluxibri follows 12-factor logging guidance: services write structured
logs to stdout/stderr, leaving aggregation and retention to the
platform. Use `LOG_TOKEN_STREAM` only for short-lived diagnostics so
logs remain concise.

# # Binaries

  ---------------------------------------------------------------------------------
  Variable                   Description
  -------------------------- ------------------------------------------------------
  `REDIS_SERVER_BIN`         Path to the `redis-stack-server` binary

  `REDIS_USE_DOCKER`         Set `1` to force the Redis container even when
                             `REDIS_SERVER_BIN` exists

  `REDIS_CONF`               Redis configuration file. Use an absolute path or
                             prefix it with `./` so Docker treats the value as a
                             bind mount.

  `FLUXIBRI_DIR`             Directory containing the `fluxibri` CLI sources

  `FLUXIBRI_LOADENV_DIR`     Path to the `cmd/loadenv` directory that also

  contains                   
  `local_env/llama_env.sh`   

  `GO_BINARY`                Path to the go executable (default `go`)

  `PKG_CONFIG_BIN`           pkg-config executable used for CGO (default
                             `pkg-config`)

  `WEBUI_PORT`               Port for the optional llama.cpp Web UI served by
                             quickstart helpers (default `8080`)
  ---------------------------------------------------------------------------------

The project focuses on the TUI and CLI flows; there is no web UI. \|
`KOCACHE` \| Cache directory used by `ko build` (default `~/.cache/ko`)
\|

# # Smoke Test Variables

*A rapid flutter verifies our nests.*

These variables hook into `devstack` and the integration tests:

  -----------------------------------------------------------------------
  Variable                      Description
  ----------------------------- -----------------------------------------
  `RUN_SMOKE_TESTS`             Run smoke tests automatically when
                                starting `devstack`. Example:
                                `RUN_SMOKE_TESTS=1 ./fluxibri devstack`

  `DEVUP_TEST`                  Exit integration tests after startup.
                                Example:
                                `DEVUP_TEST=1 ./fluxibri devstack`
  -----------------------------------------------------------------------

# # Node Registry

  -------------------------------------------------------------------------------
  Variable                   Description
  -------------------------- ----------------------------------------------------
  `NODES_FILE`               Path to the YAML file with registered worker nodes;
                             validated on start

  `NODE_IP`                  Override the auto-detected IP address for node
                             registration

  `IP_DETECT_HOST`           UDP address used by `DetectIP`; set `0` to disable

  `HW_INIT_UPDATE`           Skip the initial hardware update when set to `1`

  `HEARTBEAT_INTERVAL_SEC`   Seconds between worker heartbeats (default `30`)

  `HW_UPDATE_INTERVAL_SEC`   Interval in seconds between hardware info updates
                             (default `300`)

  `NODE_TTL_SEC`             TTL in seconds for worker entries in Redis (default
                             `90`)

  `NODE_BACKENDS`            Comma-separated list of supported backends (`llama`,
                             `bitnet`, `onnx`, `llama-server`, `vllm`,
                             `tensorrt`). Guides the scheduler when picking a
                             node.
  -------------------------------------------------------------------------------

You can override this path in the environment, for example in `.env`:

``` bash
NODES_FILE=/home/user/custom_nodes.yaml
```

# # File Shares

  Variable       Description
  -------------- -----------------------------------------------
  `SAMBA_USER`   Samba username for optional share mounting
  `SAMBA_PASS`   Password for the Samba share
  `CACHE_DIR`    Local path used to cache models via the share

# ## GPU detection order

Like a hummingbird inspecting every bloom, the worker scans for GPUs in
a specific sequence via `workerutil.GPUNames`. `nvidia-smi` is queried
first, followed by `rocm-smi --showproductname`. If both tools are
unavailable the code parses `lspci` for common GPU hints.

This order keeps the setup flexible across NVIDIA and AMD hardware while
still working on minimal systems.

# # Container Registry

  ----------------------------------------------------------------------------------
  Variable            Description
  ------------------- --------------------------------------------------------------
  `REGISTRY`          Container registry in the form `host[:port]`; defaults to
                      `127.0.0.1:5000`

  `REGISTRY_HOST`     Hostname for the local registry; defaults to `127.0.0.1`

  `REGISTRY_PORT`     Port of the local registry; defaults to `5000`

  `KO_DOCKER_REPO`    Registry for `ko build`; falls back to
                      `${REGISTRY_HOST}:${REGISTRY_PORT}/llm` when unset or missing
                      a repository path

  `DEFAULT_KO_REPO`   Default value used by `fluxibri build` when `KO_DOCKER_REPO`
                      is not fully specified

  `CACHE_DIR`         Directory for Buildx layers and local images
  ----------------------------------------------------------------------------------

The `.env` file is sourced, so variable references are resolved
automatically. Specify `REGISTRY` and `KO_DOCKER_REPO` explicitly, for
example:

``` bash
REGISTRY=127.0.0.1:5000
KO_DOCKER_REPO=127.0.0.1:5000/llm
```

`fluxibri build` aborts when `KO_DOCKER_REPO` still contains
placeholders such as `${REGISTRY_HOST}`. The command sources `.env`
automatically when present, so variables are usually expanded already.

Example build command:

``` bash
REGISTRY_HOST=127.0.0.1
REGISTRY_PORT=5000
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
TAG=dev
Refer to [Multi-Arch Build](Multi_Arch_Build.md) when compiling for different architectures. Common commands:
```bash
fluxibri build -p linux/amd64
fluxibri build -p linux/arm64
# or
docker buildx bake --set *.platform=linux/amd64,linux/arm64 --push
```

If port 5000 is already used, pick a different `REGISTRY_PORT` and
update `KO_DOCKER_REPO` when the automatic fallback is insufficient. The
`/llm` suffix is required; omit it and `ko` fails to publish.
Alternatively, check for a running registry with `docker ps` and stop it
before retrying.

Buildx **0.11** or newer is required so `${target}` works inside the
`--set` expression.

# # Generation

  ----------------------------------------------------------------------------
  Variable                Description
  ----------------------- ----------------------------------------------------
  `MAX_NEW_TOKENS`        Maximum number of tokens per answer

  `ENABLE_BACKCHANNEL`    Connect workers to the gRPC backchannel for dynamic
                          context

  `BACKCHANNEL_CHANNEL`   Pub/Sub channel for context requests
  ----------------------------------------------------------------------------

# # Worker Settings

  -------------------------------------------------------------------------------
  Variable              Description
  --------------------- ---------------------------------------------------------
  `WORKER_THREADS`      Number of CPU threads each worker uses. Values ≤ 0 or an
                        empty variable make both workers fall back to
                        `runtime.NumCPU()`

  `WORKER_NAME`         Override the default binary name when registering with
                        the orchestrator

  `WORKER_SMALL_PATH`   Optional override for `SMALL_MODEL_PATH` when testing

  `ENABLE_KV_CACHE`     Reuse the loaded model between jobs to keep its KV cache
  -------------------------------------------------------------------------------

# # Batcher

  -----------------------------------------------------------------------------
  Variable         Description
  ---------------- ------------------------------------------------------------
  `BATCHER_PORT`   HTTP port of the prompt batcher (default `8091`)

  `PROMPT_QUEUE`   Redis list used to store pending prompts (default `prompts`)

  `MODEL_PATH`     Model weights used by the batcher when not relying on the
                   worker paths

  `REDIS_ADDR`     Full Redis address when host and port are combined (fallback
                   `localhost:6379`)

  `BATCH_SIZE`     Number of prompts handled per batch (default `4`)
  -----------------------------------------------------------------------------

A nimble worker dances through queued prompts---see
[Worker_Batcher.md](Worker_Batcher.md) for the prototype.

# # Wake-on-LAN

  Variable               Description
  ---------------------- ------------------------------
  `BIG_MODEL_WOL_MAC`    MAC address for Wake-on-LAN
  `BIG_MODEL_WOL_IP`     Broadcast address to wake up
  `BIG_MODEL_WOL_PORT`   UDP port for Wake-on-LAN

# # Energy Control

  ---------------------------------------------------------------------------------------------------------------------------------------
  Variable                          Description
  --------------------------------- -----------------------------------------------------------------------------------------------------
  `ENG_ECO_THRESH`                  Battery threshold for eco mode

  `ENG_PERF_THRESH`                 Battery threshold for performance

  `ENG_ECO_PV`                      PV threshold for eco mode

  `ENG_PERF_PV`                     PV threshold for performance

  `ENG_PV_FORECAST_URL`             Optional endpoint for a 24h PV forecast
                                    (e.g. `https://api.open-meteo.com/v1/forecast?latitude=52&longitude=13&hourly=shortwave_radiation`)

  `ENG_TARIFF_URL`                  Endpoint for the current electricity price

  `ENG_TARIFF_CACHE_MIN`            Minutes to cache tariff data (default `10`)

  `ENG_ECO_PRICE`                   Price threshold (cents) for eco mode

  `ENG_PERF_PRICE`                  Price threshold (cents) for performance

  `ENERGY_ENDPOINT`                 Endpoint for retrieving energy data

  `ENERGY_ENDPOINT_TOKEN`           Optional bearer token when the inverter/Home Assistant API requires authentication

  `ENERGY_ENDPOINT_USERNAME`        Username for basic authentication (optional)

  `ENERGY_ENDPOINT_PASSWORD`        Password for basic authentication (optional)

  `ENERGY_TELEMETRY_ENABLED`        Enable hybrid inverter telemetry polling and SSE streaming (`0`/`1`, default `0`)

  `ENERGY_TELEMETRY_INTERVAL`       Polling interval for telemetry updates (e.g. `5s`)

  `ENERGY_TELEMETRY_CACHE`          Cache duration shared between solar/battery/price requests so multiple subscribers reuse a single
                                    poll

  `ENERGY_TELEMETRY_HTTP_TIMEOUT`   HTTP timeout when calling the inverter or tariff endpoints

  `ENERGY_SOLAR_KEY`                JSON key (or dotted path) containing the current PV output in watts (default `pv_w`)

  `ENERGY_BATTERY_PERCENT_KEY`      JSON key/path for the battery state of charge in percent (default `battery_soc`)

  `ENERGY_BATTERY_AVAILABLE_KEY`    JSON key/path for the remaining battery energy; values in kWh are converted to MWh automatically

  `ENERGY_PRICE_KEY`                JSON key/path providing the electricity price in €/kWh (falls back to cents fields when present)

  `ENERGY_MODE`                     Override the current mode (`eco` or `performance`)

  `ENERGY_MONITOR_HEAVY`            Global toggle for enabling per-operation energy sampling in heavy code paths (`auto`/`1` enables,
                                    default off)

  `POWER_BUDGET`                    Default global power budget forwarded to Honey Badger (watts-like units, `0` keeps the previous
                                    budget)

  `ENERGY_MANAGER_GRPC_PORT`        Port for the SetEnergyMode RPC (default `9101`)
  ---------------------------------------------------------------------------------------------------------------------------------------

`ENG_TARIFF_URL` typically points to an hourly market price API, for
example `https://api.awattar.de/v1/marketdata?format=json`. The reader
expects a JSON field like `price` or `cents_per_kwh` and caches the
result for the duration specified by `ENG_TARIFF_CACHE_MIN`.

`ENG_PV_FORECAST_URL` should return JSON with a `pv_w` array or
`hourly.shortwave_radiation` values. The energy manager picks the
highest forecasted wattage within the next 24 hours.

For inverters that expose different field names, point
`ENERGY_SOLAR_KEY`, `ENERGY_BATTERY_PERCENT_KEY`, and friends to the
appropriate JSON paths. Dot notation is supported, so a Home Assistant
payload containing `{"battery": {"state": {"soc": 55}}}` can be mapped
via `ENERGY_BATTERY_PERCENT_KEY=battery.state.soc`.

Set `ORCHESTRATOR_HOST` and `ORCHESTRATOR_GRPC_PORT` so the energy
manager can \| `GRPC_CERT_FILE` \| Path to the TLS certificate for
incoming connections \| \| `GRPC_KEY_FILE` \| Private key paired with
`GRPC_CERT_FILE` \| \| `GRPC_CA_FILE` \| CA bundle used to verify client
certificates \| reach the orchestrator's `APIFetcher` service. All
sensor URLs are requested through this gRPC endpoint to centralise
outbound traffic.

# # External Services

  Variable              Description
  --------------------- ---------------------------------------------
  `BRIGHTDATA_KEY`      API key for external scraping
  `HF_TOKEN`            Hugging Face API token
  `HUGGINGFACE_TOKEN`   Defaults to `${HF_TOKEN}` for compatibility

Store these tokens in environment variables or in your `.env` file. At
the moment the project keeps `.env` under version control because it
contains no secrets. When we move towards a production release we will
add the file to `.gitignore` again.

Your hummingbird can't visit a locked garden. Ensure the token can read
each repository referenced under `*_MODEL_REPO` so model sync succeeds.

When setting them in `.env`, wrap the values in quotes to avoid parsing
errors:

``` bash
HF_TOKEN="abc123"
```

# # Custom Paths

When `MODEL_CACHE` is unset the download helpers place weights in
`./models/<repo>` by default. Set `MODEL_CACHE` to change this base
directory and adjust `PHI3_PATH`/`MISTRAL_PATH` (or the `*_MODEL_PATH`
\| `MICRO_PATH` \| Alias for `MICRO_MODEL_PATH` within `MODEL_CACHE` \|
variables) accordingly. The helper scripts create the folders
automatically.

``` bash
MODEL_CACHE=/mnt/ssd/models
SMALL_MODEL_PATH=/mnt/ssd/models/phi3.gguf
# BIG_MODEL_PATH=/mnt/ssd/models/mistral.gguf
```

Storing the models outside the repository avoids repeated scans of large
`.git/lfs` folders by your editor.

# ## Network share

*Our birds gather around FluxShare for a steady supply of weights.*

Mount the shared volume and record its location:

``` bash
sudo mount -t nfs4 raspi:/srv/fluxshare/models /mnt/fluxibri-models
MODEL_CACHE=/mnt/fluxibri-models
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models
# Example Samba share
SAMBA_USER=nasuser
SAMBA_PASS=changeme
```

Takeaway: point `MODEL_CACHE_SERVER` to your FluxShare path so each node
stays in sync.

# ## Loading priority

A nimble bird checks `${MODEL_CACHE}` first. When a model is missing,
`scripts/mount_model_cache.sh` mounts `${MODEL_CACHE_SERVER}` and looks
in the shared folder. Only then will `fluxibri devstack --auto-download`
fetch the weights. SMALL and MICRO models auto-download; BIG models
require an uncommented `BIG_MODEL_PATH`.

# ## Local path with spaces

Quote the variable when the folder contains spaces:

``` bash
MODEL_CACHE="/mnt/shared models"
```

`scripts/mount_model_cache.sh` mounts `MODEL_CACHE_SERVER` when set.
Point this variable to an NFS or SMB share so several nodes can access
the same weights. Logs are written to `logs/mount_cache.log` with
timestamps.

The tables above list all available path variables.

# # systemd Services

Unit files for the orchestrator and both workers live in
`infra/systemd/`. To enable auto-start after login copy them to your
user configuration:

``` bash
mkdir -p ~/.config/systemd/user
cp infra/systemd/orchestrator.service ~/.config/systemd/user/
cp infra/systemd/worker_small.service ~/.config/systemd/user/
cp infra/systemd/worker_big.service ~/.config/systemd/user/
cp infra/systemd/conky_exporter.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable orchestrator.service worker_small.service worker_big.service conky_exporter.service
```

Start the services with `systemctl --user start orchestrator.service`.

# ## Shared Environment File

Our hummingbird keeps its secrets in one `.env` file. Let
`orchestrator.service` read the same values with a drop-in:

``` bash
mkdir -p ~/.config/systemd/user/orchestrator.service.d
cat <<'EOF' > ~/.config/systemd/user/orchestrator.service.d/env.conf
[Service]
EnvironmentFile=/path/to/fluxibri/.env
EOF
systemctl --user daemon-reload
```

This works with `infra/systemd/orchestrator.service` unchanged. A simple
`systemctl --user restart orchestrator.service` applies new variables.

Both workers handle `SIGINT` and `SIGTERM` gracefully. When these
signals are received the main loop stops and any active backchannel
connection is closed before the process exits.

With these settings Fluxibri runs steadily in the background.

# # Environment Checklist

*A swift flutter validates our nest before takeoff.*

Run `scripts/dev_check.sh` right after installing dependencies. The
helper spins up a temporary `redis-stack` container and now calls
`scripts/check_prereqs.sh` to verify `gcc`, `pkg-config` and the Redis
service. For a quicker pass use `scripts/env_check.sh`, which reuses the
same prerequisite check and runs a short Go test suite after validating
`testbin/ffmpeg-dummy`. The container is removed automatically.

**Takeaway:** run the checklist after any toolchain update to catch
missing dependencies early.
