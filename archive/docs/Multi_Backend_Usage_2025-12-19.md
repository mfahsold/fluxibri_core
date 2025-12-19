---
title: "Multi Backend Usage (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# Multi-Backend Inference Implementation

Fluxibri now supports multiple inference backends that can be selected
automatically based on workload requirements or manually configured per
worker.

# # Architecture Overview

    ┌──────────────────────────────────────────────────────────────┐
    │                      User Request                             │
    └───────────────────────┬──────────────────────────────────────┘
                            │
                            ▼
    ┌──────────────────────────────────────────────────────────────┐
    │                    Orchestrator                               │
    │  ┌────────────────────────────────────────────────────────┐  │
    │  │           Backend Selector                             │  │
    │  │  • Analyzes query complexity                           │  │
    │  │  • Checks hardware availability                        │  │
    │  │  • Evaluates energy/latency constraints                │  │
    │  │  • Selects optimal backend                             │  │
    │  └────────────────────────────────────────────────────────┘  │
    └───────────────────────┬──────────────────────────────────────┘
                            │
            ┌───────────────┼───────────────┬──────────────┐
            ▼               ▼               ▼              ▼
      ┌──────────┐    ┌──────────┐   ┌──────────┐  ┌──────────┐
      │Worker    │    │Worker    │   │Worker    │  │Worker    │
      │llama.cpp │    │vLLM      │   │SGLang    │  │PowerInfer│
      │(Vulkan)  │    │(CUDA)    │   │(CUDA)    │  │(Hybrid)  │
      └──────────┘    └──────────┘   └──────────┘  └──────────┘

# # Supported Backends

# ## 1. llama.cpp (Baseline)

-   **Best for**: Cross-platform, edge devices, AMD/Intel GPUs
-   **Performance**: \~35 tokens/s (RTX 4090 baseline)
-   **Devices**: CPU, CUDA, Vulkan, OpenCL, Metal
-   **Use cases**: Air-gap deployments, multi-platform support

# ## 2. vLLM (High Performance)

-   **Best for**: NVIDIA GPUs, production deployments
-   **Performance**: \~60 tokens/s (71% faster than llama.cpp)
-   **Devices**: CUDA only
-   **Use cases**: Maximum throughput, low latency on NVIDIA hardware

# ## 3. SGLang (Structured Outputs)

-   **Best for**: JSON schemas, function calling, batch processing
-   **Performance**: 6.4× throughput, 3.7× latency reduction
-   **Devices**: CUDA (primarily)
-   **Use cases**: API responses, data extraction, structured generation

# ## 4. PowerInfer (Hybrid CPU-GPU)

-   **Best for**: Consumer GPUs (RTX 4090, RTX 3080)
-   **Performance**: 11.69× speedup vs llama.cpp baseline
-   **Devices**: CUDA, Vulkan
-   **Use cases**: Memory-constrained GPUs, hybrid workloads

# ## 5. Bitnet.cpp (Ultra Low Power)

-   **Best for**: Edge inference, battery-powered devices
-   **Performance**: 6.25× speedup vs FP16 (CPU-only)
-   **Devices**: CPU only
-   **Use cases**: IoT, mobile, extreme power constraints

# # Quick Start

# ## Automatic Backend Selection (Recommended)

The orchestrator automatically selects the best backend:

``` bash
# Set selection mode in .env
echo "BACKEND_SELECTION_MODE=auto" >> .env.local

# Start the stack
./fluxibri up
```

The selector considers: - Available hardware (CPU, CUDA, Vulkan) - Query
complexity - Energy budget - Feature requirements (streaming, structured
output) - Latency/throughput constraints

# ## Manual Backend Selection

Specify backend per worker:

``` bash
# Use vLLM for worker_big
docker compose up -d worker_big
docker compose exec worker_big /app/worker_big --backend vllm

# Use llama.cpp with Vulkan for worker_small
docker compose exec worker_small /app/worker_small --backend llama.cpp --device vulkan
```

Or via environment variables:

``` bash
# In .env.local
WORKER_BIG_BACKEND=vllm
WORKER_SMALL_BACKEND=llama.cpp
WORKER_MICRO_BACKEND=bitnet
```

# # Configuration

# ## Backend Profiles

Edit `deploy/config/backends.yaml` to configure available backends:

``` yaml
backends:
  - name: llama_cpp_vulkan
    type: llama.cpp
    priority: 6
    models:
      - Qwen2.5-7B-Instruct-Q4_K_M.gguf
    hardware:
      devices:
        - vulkan
        - cuda
      gpu_memory_gb: 4
    config:
      num_gpu_layers: 33  # Full GPU offload
      device_type: vulkan
```

# ## Selection Criteria

Control how backends are chosen:

``` yaml
selection:
  default: llama_cpp_small
  mode: balanced  # or: performance, energy, manual

  routes:
    - name: voice_mode
      conditions:
        voice_mode: true
      prefer:
        - vllm_gpu
        - llama_cpp_vulkan
```

# # Environment Variables

Key configuration options:

``` bash
# Backend Selection
BACKEND_SELECTION_MODE=auto          # auto, manual, performance, energy
DEFAULT_BACKEND=llama.cpp            # Fallback if selection fails

# vLLM Configuration
VLLM_ENDPOINT=http://vllm-server:8000
VLLM_MODEL=mistralai/Mistral-7B-Instruct-v0.2
VLLM_TENSOR_PARALLEL_SIZE=1

# SGLang Configuration
SGLANG_ENDPOINT=http://sglang-server:30000
SGLANG_MODEL=meta-llama/Llama-3.1-8B-Instruct

# llama.cpp Configuration
LLAMA_DEVICE_TYPE=vulkan             # cpu, cuda, vulkan, opencl
LLAMA_NUM_GPU_LAYERS=33
LLAMA_CONTEXT_SIZE=8192

# Performance Tuning
MAX_LATENCY_MS=100                   # Reject backends exceeding this
MIN_THROUGHPUT_TPS=30                # Minimum acceptable throughput
ENERGY_BUDGET_MJ=5000                # For battery-powered devices
```

# # Docker Compose Services

Start backend servers:

``` yaml
# In deploy/compose/docker-compose.yml

services:
# vLLM GPU server
  vllm-server:
    image: vllm/vllm-openai:latest
    command: --model mistralai/Mistral-7B-Instruct-v0.2
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]

# SGLang server
  sglang-server:
    image: lmsysorg/sglang:latest
    command: --model-path meta-llama/Llama-3.1-8B-Instruct
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]
```

Start specific services:

``` bash
# Start vLLM server
docker compose up -d vllm-server

# Start SGLang server
docker compose up -d sglang-server

# Check logs
docker compose logs -f vllm-server
```

# # Performance Benchmarks

From research and internal testing:

  ----------------------------------------------------------------------------
  Backend      Latency (ms) Throughput (TPS)  Energy Efficiency  GPU Required
  ------------ ------------ ----------------- ------------------ -------------
  llama.cpp    120          15                ⭐⭐⭐⭐           No
  (CPU)                                                          

  llama.cpp    50           35                ⭐⭐⭐⭐           Optional
  (Vulkan)                                                       

  vLLM (CUDA)  35           60                ⭐⭐⭐             Yes

  SGLang       30           224               ⭐⭐⭐             Yes
  (CUDA)                                                         

  PowerInfer   45           75                ⭐⭐⭐⭐           Partial
  (Hybrid)                                                       

  Bitnet.cpp   80           25                ⭐⭐⭐⭐⭐         No
  (CPU)                                                          
  ----------------------------------------------------------------------------

*Benchmarked on RTX 4090 (GPU) and Ryzen 9 7950X (CPU)*

# # Use Case Examples

# ## Voice Chat (Low Latency)

``` bash
# Optimizes for minimal time-to-first-token
BACKEND_SELECTION_MODE=auto
VOICE_MODE=true
MAX_LATENCY_MS=50

# Will prefer: vLLM > llama.cpp (Vulkan) > llama.cpp (CPU)
```

# ## Structured Data Extraction

``` bash
# Route to SGLang for JSON schema support
BACKEND_SELECTION_MODE=auto
REQUIRED_FEATURES=structured_output

# Will prefer: SGLang > vLLM
```

# ## Air-Gapped Deployment

``` bash
# Only local backends
BACKEND_SELECTION_MODE=manual
DEFAULT_BACKEND=llama.cpp
REQUIRES_AIR_GAP=true
LLAMA_DEVICE_TYPE=vulkan

# Will use: llama.cpp (Vulkan/CPU) or Bitnet.cpp only
```

# ## Batch Processing

``` bash
# Maximize throughput for many requests
BACKEND_SELECTION_MODE=performance
MIN_THROUGHPUT_TPS=100

# Will prefer: SGLang > vLLM > PowerInfer
```

# ## Mobile/Edge Device

``` bash
# Minimize power consumption
BACKEND_SELECTION_MODE=energy
ENERGY_BUDGET_MJ=3000
MAX_LATENCY_MS=200

# Will prefer: Bitnet.cpp > llama.cpp (CPU)
```

# # Programmatic API

Use backends directly in Go code:

``` go
import (
    "context"
    "github.com/mfahsold/fluxibri_core/pkg/backends"
    _ "github.com/mfahsold/fluxibri_core/pkg/backends/llamacpp"
    _ "github.com/mfahsold/fluxibri_core/pkg/backends/vllm"
)

func main() {
    // Create backend selector
    selector := backends.NewBackendSelector(
        backends.DefaultProfiles(),
        backends.BackendLlamaCpp,
    )

    // Define selection criteria
    criteria := backends.SelectionCriteria{
        QueryComplexity: 0.5,
        AvailableDevices: []string{"cuda", "vulkan"},
        MaxLatencyMS: 50,
        RequiredFeatures: []string{"streaming"},
    }

    // Select optimal backend
    backendType, err := selector.SelectBackend(context.Background(), criteria)

    // Create and initialize backend
    backend, err := backends.Create(backendType, backends.BackendConfig{
        ModelPath: "/models/Qwen2.5-7B-Instruct-Q4_K_M.gguf",
        DeviceType: "vulkan",
        ContextSize: 8192,
    })

    err = backend.Initialize(context.Background(), config)

    // Generate text
    resp, err := backend.Generate(context.Background(), backends.GenerateRequest{
        Prompt: "Explain quantum computing",
        MaxTokens: 500,
        Temperature: 0.7,
        Stream: true,
        StreamCallback: func(token string) error {
            fmt.Print(token)
            return nil
        },
    })
}
```

# # Testing

Run backend integration tests:

``` bash
# Test all backends
make test-backends

# Test specific backend
go test -v ./pkg/backends/vllm/...

# Run with actual models (requires GPU)
INTEGRATION_TESTS=1 go test -v ./pkg/backends/...
```

# # Troubleshooting

# ## vLLM Server Not Starting

``` bash
# Check GPU availability
nvidia-smi

# Check Docker GPU access
docker run --rm --gpus all nvidia/cuda:12.1.0-base-ubuntu22.04 nvidia-smi

# View vLLM logs
docker compose logs vllm-server
```

# ## llama.cpp Vulkan Issues

``` bash
# List Vulkan devices
vulkaninfo --summary

# Check Vulkan ICD
echo $VK_ICD_FILENAMES

# Test llama.cpp Vulkan
llama-server --model /models/test.gguf --n-gpu-layers 1 --device vulkan
```

# ## Backend Selection Failing

``` bash
# Enable debug logging
export BACKEND_SELECTOR_DEBUG=1

# Check available backends
./fluxibri backends list

# Validate configuration
./fluxibri backends validate deploy/config/backends.yaml
```

# # Future Backends

Planned additions:

-   **TensorRT-LLM**: NVIDIA-optimized inference
-   **OpenVINO**: Intel CPU/GPU optimization
-   **AMD ROCm**: Direct AMD GPU support
-   **ONNX Runtime**: Cross-platform optimization
-   **Tokasaurus**: Multi-GPU prefix sharing

# # References

-   [Multi-Backend Strategy
    Doc](../4_explanation/architecture/Multi_Backend_Strategy.md)
-   [vLLM Documentation](https://docs.vllm.ai/)
-   [SGLang Documentation](https://docs.sglang.ai/)
-   [llama.cpp Repository](https://github.com/ggerganov/llama.cpp)
-   [Performance Benchmarks](../benchmarks/vllm_vs_llamacpp.md)
