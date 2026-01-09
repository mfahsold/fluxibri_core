---
title: "LocalAI Backend Integration Guide (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

> **Relevance assessment (2025-10-23):** Canonical reference for current
> backend workflow; keep active and expand with adapter lifecycles as
> needed.

# ollama Backend Integration Guide

# # Overview

Fluxibri now supports **ollama** and **Ollama** as alternative
inference backends, providing OpenAI-compatible APIs for local LLM
deployment. This guide covers setup, configuration, and usage.

# # Container Setup

ollama publishes multiple container images tailored to different
accelerators. The Fluxibri configuration defaults to the lightweight
`ollama/ollama:latest` image, while GPU variants can be selected via
`.env.local`.

# ## Container Images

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

# ## Docker Compose Integration

The stack includes dedicated `ollama` and `ollama` services in
`deploy/compose/docker-compose.yml`. They run alongside the core
services by default:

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

# ## Usage Commands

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

# ## Model Management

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

# ## Configuration Variables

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

# # Quick Start

# ## 1. Enable ollama

Add to `.env.local`:

``` bash
# ollama Configuration
ollama_ENABLED=true
ollama_URL=http://localhost:8080
ollama_MODEL=gpt-3.5-turbo  # Or your custom model name
ollama_TIMEOUT=30s
```

# ## 2. Start ollama Service

``` bash
# Using Docker Compose
docker compose up ollama -d

# Or standalone
docker run -p 8080:8080 \
  -v $HOME/fluxibri-models:/models \
  ollama/ollama:v3.0.0
```

# ## 3. Load a Model

Download a model (e.g., qwen3-0.6b) and place in `/models` directory:

``` bash
# Example: Download qwen3-0.6b
cd $HOME/fluxibri-models
wget https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/main/qwen3-0.6b-q4_k_m.gguf

# Create model config
cat > qwen3-0.6b.yaml <<EOF
name: gpt-3.5-turbo
backend: llama-cpp
parameters:
  model: qwen3-0.6b-q4_k_m.gguf
  context_size: 2048
  threads: 2
  gpu_layers: 0  # CPU only
EOF
```

# ## 4. Test Integration

``` bash
# Run integration tests
go test -tags=integration ./pkg/orchestrator -run TestollamaIntegration -v

# Or use E2E tests
go test -tags=e2e ./pkg/orchestrator -run TestE2E_ollama -v
```

# # Configuration

# ## ollama Backend

  Variable                 Default                   Description
  ------------------------ ------------------------- ----------------------------
  `ollama_URL`            `http://localhost:8080`   ollama service endpoint
  `ollama_MODEL`          `gpt-3.5-turbo`           Model name for generation
  `ollama_TIMEOUT`        `30s`                     Request timeout
  `ollama_ENABLED`        `true`                    Enable/disable backend
  `ollama_THREADS`        `2`                       CPU threads
  `ollama_CONTEXT_SIZE`   `2048`                    Context window
  `ollama_GPU_LAYERS`     `0`                       GPU offload layers (0=CPU)

# ## Ollama Backend

  Variable           Default                    Description
  ------------------ -------------------------- ---------------------------
  `OLLAMA_URL`       `http://localhost:11434`   Ollama service endpoint
  `OLLAMA_MODEL`     `qwen2.5:0.5b`             Model name for generation
  `OLLAMA_TIMEOUT`   `30s`                      Request timeout
  `OLLAMA_ENABLED`   `true`                     Enable/disable backend

# ## Worker Backend Routing

Map worker tiers to specific backends:

``` bash
# Intelligent routing configuration
WORKER_PICO_BACKEND=ollama    # Ultra-lightweight (Ollama)
WORKER_MICRO_BACKEND=ollama   # Lightweight inference
WORKER_SMALL_BACKEND=ollama  # Balanced performance
WORKER_BIG_BACKEND=ollama    # Powerful models (with GPU)
```

# # Architecture

# ## InferenceBackend Interface

All backends implement the unified `InferenceBackend` interface:

``` go
type InferenceBackend interface {
    Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
    GenerateStream(ctx context.Context, req GenerateRequest, callback func(string) bool) error
    Embed(ctx context.Context, text string) ([]float64, error)
    Health(ctx context.Context) error
    Capabilities() BackendCapabilities
}
```

# ## Features

-   **Streaming Support**: SSE (Server-Sent Events) for token-by-token
    generation
-   **Retry Logic**: 3 attempts with exponential backoff (1s, 2s, 4s)
    for 503/429 errors
-   **Health Checks**: Automatic service health monitoring
-   **Capability Reporting**: GPU support, streaming, functions,
    embeddings
-   **Timeout Handling**: Context-based cancellation for long-running
    requests

# # Usage Examples

# ## Direct Generation

``` go
import (
    "context"
    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

// Initialize client
client, err := orchestrator.NewollamaClient(
    "http://localhost:8080",
    "gpt-3.5-turbo",
    30*time.Second,
)
if err != nil {
    log.Fatal(err)
}

// Generate text
req := orchestrator.GenerateRequest{
    Prompt:      "What is 2+2?",
    MaxTokens:   50,
    Temperature: 0.3,
}

resp, err := client.Generate(context.Background(), req)
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Response: %s\n", resp.Text)
fmt.Printf("Tokens: %d\n", resp.TokensGenerated)
```

# ## Streaming Generation

``` go
req := orchestrator.GenerateRequest{
    Prompt:      "Count from 1 to 10.",
    MaxTokens:   100,
    Temperature: 0.5,
}

callback := func(token string) bool {
    fmt.Print(token) // Print each token as it arrives
    return true      // Continue streaming
}

err := client.GenerateStream(context.Background(), req, callback)
if err != nil {
    log.Fatal(err)
}
```

# ## Health Check

``` go
if err := client.Health(context.Background()); err != nil {
    log.Printf("Service unhealthy: %v", err)
} else {
    log.Println("Service is healthy")
}
```

# ## Capability Reporting

``` go
caps := client.Capabilities()
fmt.Printf("GPU Support: %v\n", caps.SupportsGPU)
fmt.Printf("Streaming: %v\n", caps.SupportsStreaming)
fmt.Printf("Energy Profile: %s\n", caps.EnergyProfile)
```

# # Performance

# ## Benchmarks (i7-7500U, 2C/4T, CPU-only)

  Backend   Model          Throughput    Latency (50 tokens)
  --------- -------------- ------------- ---------------------
  ollama   qwen3-0.6b     8-11 tok/s    6-9s
  Ollama    qwen2.5:0.5b   10-15 tok/s   4-6s

# ## Optimization Tips

1.  **CPU Threads**: Set `ollama_THREADS` to match physical core count
2.  **Context Size**: Reduce `ollama_CONTEXT_SIZE` for faster inference
3.  **Model Size**: Use quantized models (Q4_K_M, Q4_0) for better
    performance
4.  **GPU Offload**: Set `ollama_GPU_LAYERS > 0` if GPU available (2-5×
    speedup)

# # Troubleshooting

# ## Issue: "could not load model"

**Symptom**: ollama returns 500 error: "all backends returned error"

**Solution**: 1. Check model file exists: `ls /models/*.gguf` 2. Verify
model config: `cat /models/*.yaml` 3. Check ollama logs:
`docker logs fluxibri-ollama-1` 4. Ensure model name matches config:
`ollama_MODEL=<name in .yaml>`

# ## Issue: Streaming timeout

**Symptom**: Streaming fails with "context deadline exceeded" after 30s

**Solution**: Streaming is **fixed** in latest version. If you still see
timeouts: 1. Increase `ollama_TIMEOUT` in `.env.local` 2. Check context
cancellation in your code 3. Verify streaming client uses `Timeout=0`
(handled automatically)

# ## Issue: High CPU usage

**Symptom**: ollama consumes 100% CPU during generation

**Solution**: 1. Reduce `ollama_THREADS` (default: 2) 2. Use smaller
model (e.g., qwen3-0.6b instead of 7b) 3. Enable GPU offload if
available: `ollama_GPU_LAYERS=20`

# ## Issue: Health check fails

**Symptom**: `Health() error: connection refused`

**Solution**: 1. Verify service is running: `docker ps | grep ollama`
2. Check port mapping: `curl http://localhost:8080/readiness` 3. Verify
URL configuration: `echo $ollama_URL` 4. Check Docker network:
`docker network inspect fluxibri_net`

# # Testing

# ## Unit Tests

``` bash
# ollama client tests (15 tests)
go test ./pkg/orchestrator -run TestollamaClient -v

# Ollama client tests (10 tests)
go test ./pkg/orchestrator -run TestOllamaClient -v
```

# ## Integration Tests

``` bash
# Requires ollama service running
go test -tags=integration ./pkg/orchestrator -run TestollamaIntegration -v

# Expected output:
# - health_check: ✅ 42ms
# - simple_generation: ✅ 6.18s, 50 tokens
# - streaming_generation: ✅ 9.94s, 50 tokens
```

# ## End-to-End Tests

``` bash
# Full stack validation
go test -tags=e2e ./pkg/orchestrator -run TestE2E_ollama -v

# Backend comparison
go test -tags=e2e ./pkg/orchestrator -run TestE2E_BackendComparison -v
```

# # Advanced Usage

# ## Custom Model Configuration

Create a custom model config in `/models`:

``` yaml
# /models/custom-model.yaml
name: my-custom-model
backend: llama-cpp
parameters:
  model: my-model.gguf
  context_size: 4096
  threads: 4
  gpu_layers: 10  # Offload to GPU
  temperature: 0.7
  top_p: 0.9
  top_k: 40
```

# ## Multi-Backend Setup

Run both ollama and Ollama simultaneously:

``` bash
# Start both services
docker compose up ollama ollama -d

# Configure routing
export WORKER_SMALL_BACKEND=ollama
export WORKER_MICRO_BACKEND=ollama
```

# ## GPU Support (NVIDIA)

Uncomment GPU section in `docker-compose.yml`:

``` yaml
ollama:
  deploy:
    resources:
      reservations:
        devices:
          - driver: nvidia
            count: 1
            capabilities: [gpu]
  environment:
    GPU_LAYERS: 20  # Offload layers to GPU
```

# # See Also

-   [Multi-Backend Strategy](./Multi_Backend_Strategy.md) - Architecture
    overview
-   [Energy-Aware
    Integration](../../docs/4_explanation/architecture/Energy_Aware_Open_Source_Integration.md) -
    Sustainability design
-   [Backend Selection](../../pkg/orchestrator/README.md) - Intelligent
    routing
-   [CHANGELOG.md](../../CHANGELOG.md) - Release notes

# # Contributing

Found a bug or have a feature request? Open an issue or PR:

-   Unit tests: Add to `pkg/orchestrator/*_test.go`
-   Integration tests: Add to `pkg/orchestrator/*_integration_test.go`
    (with `-tags=integration`)
-   E2E tests: Add to `pkg/orchestrator/e2e_*_test.go` (with
    `-tags=e2e`)

# # License

SPDX-FileCopyrightText: 2025 The Fluxibri Authors
SPDX-License-Identifier: AGPL-3.0-or-later
