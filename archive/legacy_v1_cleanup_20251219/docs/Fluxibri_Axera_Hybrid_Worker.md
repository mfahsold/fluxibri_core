---
title: "Fluxibri Hybrid Worker Integration: AX8850 NPU Primary + llama.cpp Fallback"
updated: 2026-01-09
---

# Fluxibri Hybrid Worker Integration: AX8850 NPU Primary + llama.cpp Fallback

# # Overview

This document describes **Scenario C: Hybrid Backend Architecture** for
integrating an Axera AX8850 NPU accelerator with Fluxibri's distributed
inference system on Raspberry Pi 5. The worker automatically prioritizes
native NPU acceleration via `ax-llm` (ONNX-based) and gracefully falls
back to CPU-only `llama.cpp` if NPU is unavailable.

# ## Hardware Target

-   **Device:** Raspberry Pi 5 (8GB RAM)
-   **Accelerator:** M5Stack LLM-8850 (Axera AX8850 NPU via PCIe)
-   **Storage:** 59.5GB SD-card (optimized, see
    `Raspberry_Pi_5_Setup.md`)
-   **Memory:** 15GB system RAM + 4GB zram swap (ZSTD compressed)

# ## Performance Targets

  ---------------------------------------------------------------------------------
  Backend        TTFT (Time to First Token        Latency Percentile  Energy
                 Token)              Throughput   (P95)               Efficiency
  -------------- ------------------- ------------ ------------------- -------------
  **AX8850 NPU   250-400ms           8-12 tok/s   80-120ms            2-4x over CPU
  (Primary)**                                                         

  **llama.cpp    1500-2000ms         2-3 tok/s    400-600ms           Baseline 1x
  CPU                                                                 
  (Fallback)**                                                        

  **Hybrid       *Adaptive*          *Adaptive*   \<150ms P95         *Optimized
  Selector**                                                          per job*
  ---------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Architecture

# ## Component Diagram

    ┌─────────────────────────────────────────────────────────────┐
    │ Fluxibri Orchestrator (gRPC on :9000)                       │
    │ - Job distribution                                          │
    │ - Capability matching                                       │
    │ - Load balancing                                            │
    └─────────────────────┬───────────────────────────────────────┘
                          │
                          ↓ (gRPC job routing)
    ┌─────────────────────────────────────────────────────────────┐
    │ Hybrid Worker (cmd/worker/main.go + backends)               │
    │                                                             │
    │ ┌─────────────────────────────────────────────────────┐   │
    │ │ Backend Selector (pkg/worker/selector.go)           │   │
    │ │ - Device detection                                  │   │
    │ │ - Health checks                                     │   │
    │ │ - Circuit breaker (NPU failures)                    │   │
    │ │ - Capability advertisement                         │   │
    │ └──────┬──────────────────────────────┬───────────────┘   │
    │        │                              │                   │
    │        ↓ (preferred)                  ↓ (fallback)        │
    │ ┌─────────────────┐          ┌──────────────────┐        │
    │ │ AX8850 NPU      │          │ llama.cpp CPU    │        │
    │ │ Backend         │          │ Backend          │        │
    │ │ (ax-llm/ONNX)   │          │ (HTTP server)    │        │
    │ │ - Model cache   │          │ - Model cache    │        │
    │ │ - Device mgmt   │          │ - Health check   │        │
    │ │ :8125 gRPC      │          │ :8126 HTTP       │        │
    │ └────────┬────────┘          └────────┬─────────┘        │
    │          │                           │                   │
    │          ↓ (axmodel + ONNX models)   ↓ (GGUF models)    │
    │ ┌──────────────────────────────────────────────────────┐ │
    │ │ Model Store (/models/axera/ + /models/llama/)        │ │
    │ │ - Quantized ONNX models (ax-llm)                      │ │
    │ │ - Quantized GGUF models (llama.cpp)                   │ │
    │ │ - Model metadata & manifests                          │ │
    │ └──────────────────────────────────────────────────────┘ │
    └──────────────────────────────────────────────────────────┘

# ## Backend Priority Logic

        1. Detect: AX8850 NPU present?
       ├─ YES → Initialize ax-llm context
       │  ├─ Load ONNX model from /models/axera/
       │  ├─ Check device memory availability
       │  └─ Register as AXERA backend (advertise capabilities)
       │
       └─ NO → Continue

        2. Fallback: Initialize llama.cpp HTTP server
       ├─ Spawn subprocess: llama-server --port 8126 --model /models/llama/<model>.gguf
       ├─ Health check polling (max 30s wait)
       └─ Register as LLAMA_CPP backend

        3. Route: For each job from Orchestrator
       ├─ Check backend priority order (NPU first, CPU second)
       ├─ Try NPU inference:
       │  ├─ Success → Return result + NPU telemetry
       │  ├─ Timeout/Error → Circuit breaker: mark NPU unhealthy
       │  └─ Fallback to CPU (retry once)
       │
       └─ Try CPU inference:
          ├─ Success → Return result + CPU telemetry
          └─ Failure → Return error to Orchestrator

        4. Health Check (periodic, every 30s)
       ├─ NPU: Connect to ax-llm, send test inference
       ├─ CPU: GET /health from llama-server
       └─ Update circuit breaker state (healthy/degraded/offline)

------------------------------------------------------------------------

# # Implementation Phases

# ## Phase 1: Backend Interface & Detection (This Week)

**Deliverable:** `pkg/worker/backends/interface.go` + device detection
logic

**Files:** - `pkg/worker/backends/interface.go` - InferenceBackend
interface definition - `pkg/worker/backends/detector.go` - Device
detection (NPU + CPU) - `pkg/worker/selector.go` - Backend priority
selector with circuit breaker - `tests/backend_detection_test.go` - Unit
tests for device detection

**Key Components:**

``` go
// Interface all backends must implement
type InferenceBackend interface {
    // Core inference
    GenerateCompletion(ctx context.Context, prompt string, params GenerateParams) (*GenerateResult, error)
    StreamCompletion(ctx context.Context, prompt string, params GenerateParams) (<-chan TokenResult, error)

    // Lifecycle
    Initialize(ctx context.Context, modelPath string) error
    Shutdown(ctx context.Context) error

    // Observability
    Health(ctx context.Context) (HealthStatus, error)
    GetCapabilities() BackendCapabilities
    GetMetrics() BackendMetrics
}

// Detect available hardware
func DetectBackends(ctx context.Context) (available []BackendType, err error)
```

**Expected Timeline:** 1-2 days

------------------------------------------------------------------------

# ## Phase 2: AX8850 NPU Backend Implementation (Weeks 1-2)

**Deliverable:** `pkg/worker/backends/axera_npu.go` (\~400 lines)

**Files:** - `pkg/worker/backends/axera_npu.go` - ax-llm C++ wrapper via
cgo - `pkg/worker/backends/axera_models.go` - Model manifest &
quantization handling - `pkg/worker/backends/axera_context.go` - Context
management (tokenizer, cache) -
`scripts/model_ops/prepare_onnx_models.sh` - ONNX model download &
preparation - `tests/axera_backend_test.go` - NPU-specific integration
tests

**Key Components:**

``` go
// AX8850 backend implementation
type AxeraNPUBackend struct {
    axContext *C.ax_llm_context_t  // Opaque C++ context
    modelPath string
    modelMetadata AxeraModelMetadata
    circuitBreaker *CircuitBreaker
    metrics *BackendMetrics
}

// Model metadata structure
type AxeraModelMetadata struct {
    ModelName string       // "Qwen2.5-1.5B-Instruct"
    ONNXPath string        // "/models/axera/qwen2.5-1.5b.onnx"
    TokenizerURL string    // "http://127.0.0.1:12345" (Qwen tokenizer server)
    MaxContextLen int      // e.g., 2559
    MaxBatchSize int       // 1-4 depending on model
}
```

**Expected Timeline:** 7-10 days

------------------------------------------------------------------------

# ## Phase 3: llama.cpp Fallback Backend (Weeks 2-3)

**Deliverable:** `pkg/worker/backends/llamacpp_fallback.go` (\~300
lines)

**Files:** - `pkg/worker/backends/llamacpp_fallback.go` - HTTP client
wrapper - `pkg/worker/backends/llamacpp_subprocess.go` - Subprocess
lifecycle management - `scripts/build_llamacpp_http.sh` - Build
llama-server binary for ARM64 - `tests/llamacpp_backend_test.go` - CPU
fallback integration tests

**Key Components:**

``` go
// llama.cpp fallback backend (HTTP client)
type LLamaCPPFallback struct {
    serverAddr string        // "http://localhost:8126"
    modelPath string
    subprocess *exec.Cmd     // Handle to llama-server process
    health *HealthMonitor
    circuitBreaker *CircuitBreaker
    metrics *BackendMetrics
}

// Start subprocess with optimized parameters for ARM64
func (l *LLamaCPPFallback) StartServer(modelPath string) error {
    // Spawn: llama-server --port 8126 --model <modelPath>
    //        --threads $(nproc) --ctx-size 2048 --n-gpu-layers 0 (CPU-only)
    //        --log-level warn
}
```

**Expected Timeline:** 5-7 days

------------------------------------------------------------------------

# ## Phase 4: Model Conversion Pipeline (Weeks 3-4)

**Deliverable:** `cmd/model_converter/` utility + conversion scripts

**Files:** - `cmd/model_converter/main.go` - CLI tool for GGUF ↔ ONNX
conversion - `cmd/model_converter/gguf_to_onnx.go` -
Quantization-preserving conversion logic -
`scripts/model_ops/auto_convert_models.sh` - Batch conversion script -
Model conversion guide (TBD)

**Supported Conversions:** \| Source \| Target \| Tool \| Quantization
Preserved \| Notes \|
\|--------\|--------\|------\|------------------------\|-------\| \|
GGUF (llama.cpp Q4_0) \| ONNX (int8) \| Custom Go + ONNX Runtime \| Yes
\| 4-bit → int8 mapping \| \| ONNX (int8) \| GGUF (Q5_0) \| Custom Go +
ggml-pack \| Yes \| int8 → 5-bit mapping \| \| HuggingFace (fp32) \|
Both formats \| via intermediate ONNX \| No (re-quantize) \| Full model
download \|

**Expected Timeline:** 4-5 days

------------------------------------------------------------------------

# ## Phase 5: Fluxibri Integration & Testing (Weeks 4-5)

**Deliverable:** Modified `cmd/worker/main.go` + integration tests

**Files:** - `cmd/worker/main.go` - Modified to use new backend
selector - `internal/worker/hybrid_orchestrator.go` - Job routing to
backends - `tests/worker_hybrid_test.go` - End-to-end integration
tests - `tests/benchmark_axera_vs_cpu.go` - Performance comparison
suite - `infra/docker/worker-axera-hybrid.dockerfile` - Multi-stage
Docker image

**Key Changes:** - Replace single-backend hardcoding with dynamic
backend selector - Advertise both capabilities to Fluxibri
Orchestrator - Implement circuit breaker (fail-fast → fallback) - Track
backend-specific telemetry (TTFT, token/s, energy)

**Expected Timeline:** 6-8 days

------------------------------------------------------------------------

# ## Phase 6: Documentation & Deployment Guide (Weeks 5-6)

**Deliverable:** Complete deployment guide + troubleshooting

**Files to Create:** - Axera AX8850 setup guide (TBD) - Full
setup walkthrough -
Hybrid worker troubleshooting guide (TBD) - Common issues -
`docs/3_reference/Axera_Backend_API.md` - API reference -
`scripts/deploy/install_axera_worker.sh` - One-command deployment -
`scripts/deploy/health_check_hybrid_worker.sh` - Diagnostic script

**Expected Timeline:** 3-4 days

------------------------------------------------------------------------

# # SDK & Dependency Setup

# ## Prerequisites on Raspberry Pi 5

``` bash
# 1. AXERA AXCL SDK (provided by AXERA-TECH)
# Contact: support@axera-tech.com OR download from internal repo
# Expected path: /opt/axcl/ (or customize via AXCL_ROOT env var)

# 2. ax-llm source (clone from GitHub)
git clone https://github.com/AXERA-TECH/ax-llm.git
cd ax-llm
# Branch: ax-context (for Host CPU running LLM)
# Build requirements: CMake 3.18+, GCC 9+ (ARM64), ~5GB disk

# 3. llama.cpp (already in Fluxibri tree)
# Path: third_party/llama.cpp
# Build flag: -DGGML_OPENMP=ON for ARM64 multi-threaded performance

# 4. Go dependencies
go get github.com/AXERA-TECH/ax-llm/go  # Hypothetical wrapper (if exists)
# Otherwise: Use cgo to call C++ ax-llm directly
```

# ## Environment Variables (`.env.local`)

``` bash
# AX8850 NPU Configuration
AXERA_ENABLE=1
AXCL_ROOT=/opt/axcl
AX_LLM_MODEL_DIR=/models/axera
AX_LLM_TOKENIZER_URL=http://127.0.0.1:12345
AX_LLM_DEFAULT_MODEL=Qwen2.5-1.5B-Instruct
AX_LLM_MAX_BATCH_SIZE=1

# llama.cpp Fallback Configuration
LLAMACPP_ENABLE=1
LLAMACPP_MODEL_DIR=/models/llama
LLAMACPP_HTTP_PORT=8126
LLAMACPP_THREADS=4
LLAMACPP_CTX_SIZE=2048
LLAMACPP_ENABLE_GPU=0  # CPU-only on fallback

# Hybrid Selector Configuration
BACKEND_PRIORITY=axera,llamacpp
CIRCUIT_BREAKER_FAILURE_THRESHOLD=5
CIRCUIT_BREAKER_RESET_TIMEOUT=60s
HEALTH_CHECK_INTERVAL=30s

# Monitoring
WORKER_METRICS_PORT=8127
WORKER_LOG_LEVEL=info
```

------------------------------------------------------------------------

# # Building & Testing

# ## Local Build (on Raspberry Pi 5)

``` bash
# 1. Prepare environment
source .env.local
export PKG_CONFIG_PATH="/opt/axcl/lib/pkgconfig:$PKG_CONFIG_PATH"
export CGO_CFLAGS="-I${AXCL_ROOT}/include"
export CGO_LDFLAGS="-L${AXCL_ROOT}/lib -laxcl -lstdc++"

# 2. Build Go worker
make build-worker-hybrid

# 3. Build ax-llm C++ components (if needed)
cd cmd/worker/backends && make build-axera-bridge && cd ../../..

# 4. Run tests
make test-worker-hybrid
make benchmark-worker-hybrid

# 5. Start worker
./bin/worker-hybrid \
  --backend-priority=axera,llamacpp \
  --orchestrator-addr=localhost:9000 \
  --metrics-port=8127
```

# ## Docker Build

``` bash
# Build multi-stage Dockerfile
docker build -f infra/docker/worker-axera-hybrid.dockerfile \
  --tag fluxibri-worker-axera:latest \
  --build-arg AXCL_VERSION=latest \
  --build-arg ARM_BASELINE=armv8-a \
  .

# Run in container
docker run -d \
  --privileged \
  --device /dev/axcl0 \
  -e AXERA_ENABLE=1 \
  -e ORCHESTRATOR_ADDR=orchestrator:9000 \
  -v /models:/models:ro \
  -p 8127:8127 \
  fluxibri-worker-axera:latest
```

------------------------------------------------------------------------

# # Model Management

# ## Supported Models (AX8850 via ax-llm)

  Model Name              Size   Quantization   Source        Expected TTFT
  ----------------------- ------ -------------- ------------- ----------------------------
  Qwen2.5-1.5B-Instruct   1.5B   int8/int4      HuggingFace   250-350ms
  MiniCPM                 2.8B   int8           HuggingFace   300-400ms
  SmolLM2                 1.7B   int8           HuggingFace   280-380ms
  Llama3-8B               8B     int4           Community     500-700ms (limited by RAM)

# ## Supported Models (llama.cpp via CPU)

Any GGUF-quantized model (Q4_0, Q5_0, Q8_0, etc.): - Qwen2.5 series (any
quantization) - Llama2/3 series - Mistral 7B - Neural Chat - Other
community models

# ## Model Download & Preparation

``` bash
# !/bin/bash
# scripts/deploy/download_hybrid_models.sh

# Download ONNX models (for AX8850)
mkdir -p /models/axera
huggingface-cli download AXERA-TECH/Qwen2.5-1.5B-Instruct \
  --repo-type model \
  --local-dir /models/axera/qwen2.5-1.5b

# Download GGUF models (for llama.cpp fallback)
mkdir -p /models/llama
huggingface-cli download TheBloke/Qwen2.5-1.5B-Instruct-GGUF \
  --repo-type model \
  --filename "qwen2.5-1.5b-q4_0.gguf" \
  --local-dir /models/llama

# Validate models
./scripts/model_ops/validate_models.sh
```

------------------------------------------------------------------------

# # Health Checks & Monitoring

# ## Health Check Endpoints

``` bash
# Query backend health (Fluxibri will use this)
curl -s http://localhost:8127/health | jq .

# Expected response:
{
  "status": "healthy",
  "backends": {
    "axera": {
      "status": "healthy",
      "device": "AX8850",
      "model": "Qwen2.5-1.5B-Instruct",
      "last_success": "2025-10-27T14:32:15Z",
      "avg_ttft_ms": 310,
      "avg_token_rate": 9.8
    },
    "llamacpp": {
      "status": "healthy",
      "model": "Qwen2.5-1.5B-GGUF",
      "last_success": "2025-10-27T14:25:42Z",
      "avg_ttft_ms": 1850,
      "avg_token_rate": 2.3
    }
  },
  "circuit_breaker": {
    "axera": "closed",    // Ready to serve
    "llamacpp": "closed"
  }
}
```

# ## Prometheus Metrics

Worker exposes metrics at `http://localhost:8127/metrics`:

# HELP fluxibri_worker_backend_requests_total Total requests by backend
# TYPE fluxibri_worker_backend_requests_total counter
    fluxibri_worker_backend_requests_total{backend="axera",status="success"} 1523
    fluxibri_worker_backend_requests_total{backend="axera",status="timeout"} 2
    fluxibri_worker_backend_requests_total{backend="llamacpp",status="success"} 45

# HELP fluxibri_worker_backend_ttft_ms Time to First Token
# TYPE fluxibri_worker_backend_ttft_ms histogram
    fluxibri_worker_backend_ttft_ms_bucket{backend="axera",le="100"} 120
    fluxibri_worker_backend_ttft_ms_bucket{backend="axera",le="300"} 1420
    fluxibri_worker_backend_ttft_ms_bucket{backend="axera",le="1000"} 1523

# HELP fluxibri_worker_backend_health Backend health status (1=healthy, 0=unhealthy)
# TYPE fluxibri_worker_backend_health gauge
    fluxibri_worker_backend_health{backend="axera"} 1
    fluxibri_worker_backend_health{backend="llamacpp"} 1

# ## Logging

Worker logs to `logs/worker-hybrid-*.log`:

    2025-10-27T14:30:15Z [INFO] Backend Selector: Initializing dual-backend worker
    2025-10-27T14:30:16Z [INFO] AX8850 NPU: Device detected, loading Qwen2.5-1.5B model...
    2025-10-27T14:30:18Z [INFO] AX8850 NPU: Model loaded successfully (TTFT calibration: 310ms avg)
    2025-10-27T14:30:19Z [INFO] llama.cpp: Spawning HTTP server subprocess (PID 12345)
    2025-10-27T14:30:22Z [INFO] llama.cpp: Health check passed, server ready at http://localhost:8126
    2025-10-27T14:30:22Z [INFO] Worker: Both backends ready. Registering with Orchestrator...
    2025-10-27T14:32:01Z [INFO] Job accepted from Orchestrator: job_id=abc123
    2025-10-27T14:32:01Z [INFO] Backend Selector: Routing to AX8850 NPU (priority 1)
    2025-10-27T14:32:01Z [INFO] AX8850 NPU: Inference started (tokens=21)
    2025-10-27T14:32:01Z [INFO] AX8850 NPU: TTFT=310ms, Token rate=9.8 tok/s
    2025-10-27T14:32:03Z [INFO] Job completed: job_id=abc123, backend=axera, total_time=2100ms

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: "AX8850 device not detected"

**Symptoms:**

    [ERROR] AX8850 NPU: Device detection failed (AXCL_ERR_DEVICE_NOT_FOUND)
    [WARN] Falling back to CPU-only mode (llama.cpp)

**Solutions:** 1. Verify device is recognized: `lspci | grep -i axera` -
Expected: `PCIe card: Axera AX8850 / M5Stack LLM-8850`

2.  Check AXCL SDK installation:

    ``` bash
    ls -la /opt/axcl/lib/libaxcl.so*
    pkg-config --cflags --libs axcl
    ```

3.  Verify kernel driver is loaded:

    ``` bash
    lsmod | grep axcl  # Should see axcl_pcie or similar
    dmesg | tail -20   # Check for device probing errors
    ```

4.  Update AXCL SDK to latest version from AXERA-TECH

# ## Issue: "Circuit breaker: AX8850 marked unhealthy"

**Symptoms:**

    [WARN] AX8850 NPU: Inference timeout (>5s), circuit breaker OPEN
    [INFO] Routing to llama.cpp fallback

**Solutions:** 1. Check model is correctly loaded:
`bash    curl -s http://localhost:8125/health    # Should show: device_memory_used < device_memory_total`

2.  Check device memory pressure:

    ``` bash
# SSH into Pi and run:
    free -h  # System RAM
# Add: custom ax-llm memory query if available
    ```

3.  Increase timeouts in `.env.local`:

    ``` bash
    AX_LLM_TIMEOUT_MS=10000  # Increase from default 5000ms
    ```

4.  Reduce batch size or model size if OOM:

    ``` bash
    AX_LLM_MAX_BATCH_SIZE=1  # Further reduce parallelism
    ```

# ## Issue: "llama.cpp fallback not starting"

**Symptoms:**

    [ERROR] llama.cpp: Subprocess failed to start
    [ERROR] Health check timeout (30s) waiting for http://localhost:8126/health

**Solutions:** 1. Verify llama-server binary exists and is executable:
`bash    file $(which llama-server)    ./bin/llama-server --version`

2.  Check port 8126 is not already in use:

    ``` bash
    netstat -tlnp | grep 8126
    ```

3.  Check model file permissions:

    ``` bash
    ls -la /models/llama/*.gguf
# Should be readable by worker process user
    ```

4.  Verify disk space for model caching:

    ``` bash
    df -h /models/
# Need ~3-4GB free for model cache + tmp buffers
    ```

------------------------------------------------------------------------

# # Performance Tuning

# ## For AX8850 NPU (Primary Backend)

1.  **Optimize Context Size:**

    ``` bash
# In .env.local:
    AX_LLM_MAX_CONTEXT_LEN=2048  # Balance: higher = more cache, slower prefill
    ```

2.  **Enable Batch Processing (if supported):**

    ``` bash
    AX_LLM_MAX_BATCH_SIZE=4  # Experiment: 1-4 depending on model + memory
    ```

3.  **Tokenizer Server Optimization:**

    - Run Qwen tokenizer server on separate core:

    ``` bash
    taskset -c 2 python scripts/qwen2.5_tokenizer_uid.py &
    ```

# ## For llama.cpp CPU Fallback

1.  **Thread Allocation:**

    ``` bash
    LLAMACPP_THREADS=4  # Match CPU cores available (not all 8, reserve for system)
    ```

2.  **Context Size (llama.cpp):**

    ``` bash
    LLAMACPP_CTX_SIZE=2048  # Reasonable for 15GB RAM + 4GB swap
    ```

3.  **Enable Vulkan GPU (if available):**

    ``` bash
    LLAMACPP_ENABLE_GPU=1
    LLAMACPP_GPU_BACKEND=vulkan  # For ARM Mali/Adreno (if present)
    ```

# ## Backend Selection Heuristics

In `pkg/worker/selector.go`, implement dynamic backend selection based
on:

``` go
type BackendSelectionCriteria struct {
    QueryComplexity float32  // 0.0-1.0 (simple Q&A vs. complex reasoning)
    EnergyBudget    float32  // Watt-seconds available before timeout
    LatencySLA      int      // Milliseconds (e.g., 500ms for web UI, 10000ms for batch)
}

// Example heuristic:
// - ComplexQuery + LowEnergyBudget → NPU (energy efficient)
// - SimpleQuery + HighLatencySLA → CPU (saves power, accepts 5-10s latency)
// - ComplexQuery + HighLatencySLA → NPU with large context
```

------------------------------------------------------------------------

# # References

# ## AXERA-TECH Official Resources

-   **ax-llm GitHub:** https://github.com/AXERA-TECH/ax-llm (branch:
    `ax-context`)
-   **AXCL SDK Docs:** https://pulsar2-docs.readthedocs.io/zh_CN/latest/
-   **HuggingFace Model Zoo:** https://huggingface.co/AXERA-TECH
-   **Community QQ Group:** 139953715

# ## Fluxibri Architecture

-   **Orchestrator:** `cmd/orchestrator/main.go`
-   **Worker Interface:** `internal/worker/worker.proto`
-   **Backend Registry:** `pkg/orchestrator/backend_registry.go`

# ## Related Documentation

-   `Raspberry_Pi_5_Setup.md` - System optimization for Raspi 5
-   `Raspberry_Pi_5_Quick_Setup.md` - Quick reference
-   `AGENTS.md` - AI agent development guidelines (includes Fluxibri
    specifics)

------------------------------------------------------------------------

# # Timeline & Milestones

  Phase       Tasks                                  Duration           Completion Date
  ----------- -------------------------------------- ------------------ ----------------------------
  1           Backend interface + device detection   1-2d               \~2025-10-29
  2           AX8850 NPU backend implementation      7-10d              \~2025-11-06
  3           llama.cpp fallback backend             5-7d               \~2025-11-13
  4           Model conversion pipeline              4-5d               \~2025-11-18
  5           Fluxibri integration + testing         6-8d               \~2025-11-26
  6           Documentation & deployment guide       3-4d               \~2025-11-30
  **Total**                                          **\~26-37 days**   **\~End of November 2025**

------------------------------------------------------------------------

# # Next Steps

1.  **Confirm SDK Availability:** Ensure AXERA-TECH provides AXCL SDK
    binary + documentation
2.  **Setup Build Environment:** Install CMake, GCC 9+, AXCL on
    Raspberry Pi 5
3.  **Clone Dependencies:**
    `git clone https://github.com/AXERA-TECH/ax-llm.git`
4.  **Start Phase 1:** Begin backend interface design + device detection
    tests
5.  **Iterate:** Move through phases 2-6 with weekly check-ins on
    progress

------------------------------------------------------------------------

**Last Updated:** 2025-10-27 **Status:** Approved for implementation
**Owner:** Fluxibri Core Team + Raspi 5 Infrastructure
