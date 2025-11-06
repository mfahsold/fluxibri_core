# ollama Integration Guide

# # Overview

ollama is an open source, drop-in replacement for the OpenAI REST API
that can serve large language, audio, and vision models on consumer
hardware. Fluxibri adopts ollama in Phase 1 to deliver an OSS-first
inference lane alongside Ollama and llama.cpp. ollama is now the
default backend (`FLUXIBRI_BACKEND=ollama`), and this guide documents
the supported container images, configuration surfaces, and operational
workflow required to run ollama within the Fluxibri stack.

# # Reference Material

-   ollama README: <https://github.com/mudler/ollama>
-   Container documentation: <https://ollama.io/basics/container/>
-   Quickstart guide: <https://ollama.io/basics/getting_started/>
-   GPU acceleration matrix:
    <https://ollama.io/features/gpu-acceleration/>

# # Container Images

ollama publishes multiple images tailored to different accelerators.
The Fluxibri configuration defaults to the lightweight
`ollama/ollama:latest` image, while GPU variants can be selected via
`.env.local`.

  ---------------------------------------------------------------------------------------------
  Use Case                Image Tag                                     Notes
  ----------------------- --------------------------------------------- -----------------------
  CPU-only (default)      `ollama/ollama:latest`                      Smallest image,
                                                                        downloads backends on
                                                                        demand.

  Vulkan GPUs             `ollama/ollama:latest-gpu-vulkan`           Works across Intel,
                                                                        AMD, NVIDIA Vulkan
                                                                        drivers.

  NVIDIA CUDA 12          `ollama/ollama:latest-gpu-nvidia-cuda-12`   Requires `--gpus all`
                                                                        and CUDA 12 runtime.

  NVIDIA CUDA 11          `ollama/ollama:latest-gpu-nvidia-cuda-11`   Legacy CUDA stacks.

  AMD ROCm                `ollama/ollama:latest-gpu-hipblas`          Needs `/dev/kfd` and
                                                                        `/dev/dri` access.

  Intel oneAPI            `ollama/ollama:latest-gpu-intel`            Leverages Level Zero /
                                                                        oneAPI drivers.
  ---------------------------------------------------------------------------------------------

For turnkey demos, ollama also provides "AIO" images (for example
`ollama/ollama:latest-aio-cpu`) that ship with pre-downloaded models
at the cost of larger image sizes.

# # Fluxibri Docker Compose Profile

The stack now includes dedicated `ollama` and `ollama` services in
`deploy/compose/docker-compose.yml`. They run alongside the core
services by default, and you can manage them independently for debugging
or upgrades.

``` yaml
services:
  ollama:
    image: ${ollama_IMAGE:-ollama/ollama:latest}
    ports:
      - "${ollama_HTTP_PORT:-8080}:8080"
    environment:
      MODELS_PATH: "/models"
      ollama_API_KEY: "${ollama_API_KEY:-}"
    volumes:
      - ${MODEL_CACHE:-${HOME}/fluxibri-models}:/models

  ollama:
    image: ${OLLAMA_IMAGE:-ollama/ollama:latest}
    ports:
      - "${OLLAMA_PORT:-11434}:11434"
    volumes:
      - ${OLLAMA_DATA_DIR:-${HOME}/.ollama}:/root/.ollama
```

# ## Usage

``` bash
# Pull the ollama image (optional but recommended)
docker compose pull ollama  # COMPOSE_FILE is set to deploy/compose/docker-compose.yml via .env

# Start the ollama service on its own (Fluxibri up starts it automatically)
docker compose up -d ollama

# Or bring up the full stack
./fluxibri up --non-interactive --quick
```

> If your shell does not pick up `.env`, run commands with
> `COMPOSE_FILE=deploy/compose/docker-compose.yml docker compose ...`.

The service listens on `${ollama_HTTP_PORT}` (default `8080`) and
mounts the shared model cache under `/models`. The orchestrator adapter
discovers ollama via the backend registry
(`deploy/config/backends.yaml`) once Phase 1 adapter work is complete.

# # Model Management

ollama ships with the `local-ai` CLI inside the container. When
`command:` arguments are provided in Compose, they are passed directly
to the binary.

-   Install a model from the official gallery:

    ``` bash
    docker compose run --rm ollama local-ai run llama-3.2-1b-instruct:q4_k_m
    ```

-   Install from Hugging Face:

    ``` bash
    docker compose run --rm ollama \
      local-ai run huggingface://TheBloke/phi-2-GGUF/phi-2.Q4_K_M.gguf
    ```

-   List available gallery models:

    ``` bash
    docker compose run --rm ollama local-ai models list
    ```

Model configurations (`*.yaml`) placed under the mounted `/models`
directory allow you to predefine prompt templates, sampling parameters,
and role mappings. See <https://ollama.io/basics/configuration/> for
the full schema.

# # Configuration Variables

  ---------------------------------------------------------------------------------------
  Variable                  Default                    Description
  ------------------------- -------------------------- ----------------------------------
  `ollama_IMAGE`           `ollama/ollama:latest`   Container image used by the
                                                       Compose profile. Override in
                                                       `.env.local` for GPU variants.

  `ollama_HTTP_PORT`       `8080`                     Host port exposed for ollama's
                                                       OpenAI-compatible API.

  `ollama_API_KEY`         *(empty)*                  Optional API key. When set,
                                                       ollama requires the
                                                       `Authorization: Bearer` header.

  `ollama_STARTUP_MODEL`   `phi-2`                    Model identifier passed to the
                                                       container entrypoint. Use gallery
                                                       short names (e.g.,
                                                       `llama-3.2-1b-instruct:q4_k_m`).

  `ollama_EXTRA_ARGS`      *(empty)*                  Additional CLI flags appended to
                                                       the entrypoint (for example
                                                       `--threads 8 --debug`).
  ---------------------------------------------------------------------------------------

These variables live in `.env` (defaults) and `.env.example`, with
machine-specific overrides in `.env.local`.

# # Security and Networking

-   **API key**: Populate `ollama_API_KEY` to enforce bearer
    authentication. The orchestrator adapter must mirror the same key
    when issuing requests.
-   **TLS**: ollama does not provide TLS out of the box. Use Fluxibri's
    reverse proxy or service mesh if encrypted transport is required.
-   **Resource limits**: Compose users can add `deploy.resources`
    constraints in `.env.local` overlays to cap CPU and memory usage.
-   **Health checks**: ollama exposes a readiness endpoint at
    `/readyz`. The Fluxibri adapter and monitoring stack should poll
    this endpoint before routing traffic.

# # Observability

-   **Logs**: View runtime logs via `docker compose logs -f ollama`.
-   **Metrics**: ollama emits Prometheus metrics on `/metrics` when
    started with `--enable-metrics`. Append the flag through
    `ollama_EXTRA_ARGS`.
-   **Backends**: GPU backend downloads occur at first model execution.
    Watch the logs to confirm that the correct backend (e.g., Vulkan,
    CUDA) is selected.

# # Next Steps

1.  Implement the ollama backend adapter in `pkg/backend/ollama` with
    table-driven tests that use the OpenAI-compatible API as the
    contract.
2.  Extend `deploy/config/backends.yaml` with ollama targets (done as
    part of Phase 1 planning).
3.  Update the orchestrator to honor the `ollama_API_KEY` value when
    issuing requests.
4.  Capture performance metrics (tokens per second, average latency,
    energy per token) to feed the scheduler's energy-aware decision
    maker.
