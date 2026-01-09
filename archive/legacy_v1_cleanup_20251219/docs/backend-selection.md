---
title: "Backend Selection Setup"
updated: 2026-01-09
---

# Backend Selection Setup

*Complete workflow to configure, test, and optimize multi-backend
inference*

This guide provides operational steps to set up and verify multi-backend
inference, enabling automatic selection between llama.cpp, vLLM, and
SGLang based on workload requirements and hardware capabilities.

# # Prerequisites

-   Fluxibri core system running (`./scripts/quickstart.sh` completed)
-   GPU optional (required for vLLM/SGLang high performance)
-   Hugging Face token configured (`HF_TOKEN` in `.env`)

# # Hardware Requirements Assessment

# ## Determine Your Backend Options

``` bash:diagnostic
# Check available hardware
nvidia-smi || echo "No NVIDIA GPU detected"
lsmod | grep -i amdgpu || echo "No AMD GPU detected"

# Check available RAM for CPU fallback
free -h | grep "Mem:"
```

**Backend Compatibility Matrix:**

  -----------------------------------------------------------------------
  Backend         Hardware         Performance           Use Case
  --------------- ---------------- --------------------- ----------------
  llama.cpp       Any              Baseline              Universal
                                                         compatibility

  vLLM            NVIDIA GPU       71% faster            High throughput

  SGLang          NVIDIA GPU       Best structured       JSON/schema
                                   output                generation
  -----------------------------------------------------------------------

# # Option 1: Baseline - llama.cpp Setup

**Universal compatibility - works on any hardware**

# ## Configuration

``` bash:setup
# Disable backend selector for direct llama.cpp control
echo "ENABLE_BACKEND_SELECTOR=0" >> .env.local

# Optional: Configure model parameters
echo "MICRO_MODEL_REPO=meta-llama/Llama-3.2-3B-Instruct" >> .env.local
echo "WORKER_THREADS=$(nproc)" >> .env.local
```

# ## Launch and Verification

``` bash:startup
# Start Fluxibri stack
./fluxibri up --non-interactive

# Wait for startup
./fluxibri check

# Test basic inference
./fluxibri ask "Hello world, test llama.cpp backend"
```

# ## Performance Benchmark

``` bash:benchmark
# Measure baseline performance
time ./fluxibri ask "Write a short poem about technology"

# Expected: Response in 5-15 seconds on modern CPU
```

# # Option 2: High Performance - vLLM Setup

**71% performance improvement for GPU-equipped systems**

# ## Prerequisites Verification

``` bash:prereq-check
# Verify GPU availability
nvidia-smi --query-gpu=name,memory.total --format=csv,noheader

# Check CUDA version compatibility
nvcc --version || echo "CUDA toolkit not found"

# Verify Python/CUDA environment
python3 -c "import torch; print('PyTorch:', torch.__version__, '| CUDA available:', torch.cuda.is_available())"
```

# ## Configuration Setup

``` bash:configuration
# Enable backend selector with performance focus
cat >> .env.local << 'EOF'
ENABLE_BACKEND_SELECTOR=1
BACKEND_SELECTION_MODE=performance
VLLM_MODEL=mistralai/Mistral-7B-Instruct-v0.2
VLLM_PORT=8000
VLLM_GPU_MEMORY=0.9
EOF

# Alternative smaller model for resource constraints
echo "VLLM_MODEL=microsoft/DialoGPT-small" >> .env.local
```

# ## Service Launch Sequence

``` bash:startup
# 1. Start vLLM inference server
docker compose --profile backends up -d vllm_server

# 2. Monitor model download and warmup (2-5 minutes first time)
docker logs -f vllm_server

# 3. Verify vLLM health
curl -s http://localhost:8000/v1/models | jq .

# 4. Launch Fluxibri workers (auto-select vLLM)
./fluxibri up --non-interactive

# 5. Process health verification
./fluxibri check
```

# ## End-to-End Testing

``` bash:testing
# Test vLLM backend utilization
./fluxibri ask "Explain quantum computing in simple terms"

# Verify backend selection in logs
docker logs orchestrator 2>&1 | grep -i "selected.*vllm" | tail -3

# Performance comparison
time ./fluxibri ask "What is machine learning?"
```

# # Option 3: Structured Output - SGLang Setup

**Optimized for predictable formats and JSON generation**

# ## Configuration for Structured Cases

``` bash:configuration
# Configure SGLang focus
cat >> .env.local << 'EOF'
ENABLE_BACKEND_SELECTOR=1
BACKEND_SELECTION_MODE=auto
SGLANG_MODEL=meta-llama/Llama-3.1-8B-Instruct
SGLANG_PORT=30000
WORKER_BIG_BACKEND=sglang
EOF

# Environment variable for SGLang inference
echo "SGLANG_ENDPOINT=http://localhost:30000" >> .env.local
```

# ## Service Initialization

``` bash:startup
# Launch SGLang with structured output optimization
docker compose --profile backends up -d sglang_server

# Monitor model preparation
docker logs -f sglang_server

# Validate service readiness
curl -s http://localhost:30000/health

# Start Fluxibri with auto-selection
./fluxibri up --non-interactive
```

# ## Functionality Validation

``` bash:testing
# Test structured JSON generation
./fluxibri ask "Generate JSON: {\"name\": \"AI Assistant\", \"version\": \"2.0\", \"features\": [\"NLP\", \"ML\"]}"

# Verify schema compliance
./fluxibri ask "Format as valid JSON: Create a product catalog entry"

# Check backend routing decisions
docker logs orchestrator 2>&1 | grep -A1 -B1 "sglang\|structured" | tail -5
```

# # Option 4: Programmatic Backend Selection

**Direct API testing without TUI**

# ## Backend Selection Testing

``` go:backend-test
package main

import (
    "context"
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/backends"
)

func main() {
    // Initialize selector with available backends
    selector := backends.NewBackendSelector(
        backends.DefaultProfiles(),
        backends.BackendLlamaCpp, // Fallback
    )

    // Test voice mode (requires low-latency backend)
    voiceCriteria := backends.SelectionCriteria{
        QueryComplexity: 0.3,
        AvailableDevices: []string{"cuda"},
        MaxLatencyMS: 50,
        VoiceMode: true,
    }

    backend, err := selector.SelectBackend(context.Background(), voiceCriteria)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Voice mode selected: %s\n", backend)

    // Test structured output requirements
    structuredCriteria := backends.SelectionCriteria{
        QueryComplexity: 0.6,
        AvailableDevices: []string{"cuda"},
        RequiredFeatures: []string{"structured_output"},
    }

    backend, err = selector.SelectBackend(context.Background(), structuredCriteria)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Structured output selected: %s\n", backend)
}
```

# ## Execution and Verification

``` bash:execution
# Save as backend_test.go
cat > backend_test.go << 'EOF'
package main

import (
    "context"
    "fmt"
    "github.com/mfahsold/fluxibri_core/pkg/backends"
)

func main() {
    selector := backends.NewBackendSelector(
        backends.DefaultProfiles(),
        backends.BackendLlamaCpp,
    )

    voiceCriteria := backends.SelectionCriteria{
        QueryComplexity: 0.3,
        AvailableDevices: []string{"cuda"},
        MaxLatencyMS: 50,
        VoiceMode: true,
    }

    backend, err := selector.SelectBackend(context.Background(), voiceCriteria)
    if err != nil {
        panic(err)
    }
    fmt.Printf("Voice mode: %s\n", backend)
}
EOF

# Run backend selection test
go run backend_test.go
# Expected output varies based on hardware:
# Voice mode: vllm (if GPU available)
# Voice mode: llama.cpp (CPU fallback)
```

# # Backend Utilization Verification

# ## Real-Time Monitoring

``` bash:monitoring
# Check which backend is actively serving requests
docker logs worker_big 2>&1 | grep -i "backend" | tail -5

# Monitor orchestrator routing decisions
docker logs orchestrator 2>&1 | grep -i "selected.*backend" | tail -3

# Query backend metrics via Prometheus
curl -s http://localhost:9090/api/v1/query?query=backend_requests_total | jq .
```

# ## Performance Analysis

``` bash:analysis
# Benchmark different backends
echo "=== llama.cpp Baseline ==="
time ./fluxibri ask "Summarize the history of AI"

echo "=== vLLM High Performance ==="
ENABLE_BACKEND_SELECTOR=1 BACKEND_SELECTION_MODE=performance \
  time ./fluxibri ask "Summarize the history of AI"

echo "=== SGLang Structured Output ==="
ENABLE_BACKEND_SELECTOR=1 \\
  time ./fluxibri ask '{"instruction": "Format as JSON", "data": "Company: OpenAI, Founded: 2015, HQ: San Francisco"}'
```

# # Troubleshooting Backend Selection

# ## Common Operational Issues

**vLLM Service Failures:**

``` bash:diagnostic
# Check GPU resource availability
nvidia-smi

# Review container logs for specific errors
docker logs vllm_server

# Common resolution patterns:
# - VRAM exhaustion: VLLM_GPU_MEMORY=0.7
# - CUDA compatibility: Update NVIDIA drivers
# - Model access: Verify HF_TOKEN validity
```

**SGLang Connectivity Problems:**

``` bash:diagnostic
# Inspect SGLang service status
docker logs sglang_server

# Test direct SGLang API connectivity
curl -X POST http://localhost:30000/generate \
  -H "Content-Type: application/json" \
  -d '{"text": "Hello", "sampling_params": {"max_new_tokens": 10}}'

# Verify model readiness
ls -la ~/fluxibri-models/meta-llama-3.1-8b-instruct/
```

**Backend Selector Ineffective:**

``` bash:diagnostic
# Confirm selector activation
grep ENABLE_BACKEND_SELECTOR .env.local

# Validate backend profile configuration
cat deploy/config/backends.yaml

# Test selector logic with known inputs
go run backend_test.go  # See Option 4
```

# # Configuration Optimization

# ## Performance Tuning Templates

**High-Throughput Configuration:**

``` bash:config
# For maximum parallel processing
VLLM_MAX_NUM_SEQS=64
VLLM_MAX_SEQ_LEN_TO_CAPTURE=8192
WORKER_THREADS=8
```

**Resource-Constrained Environment:**

``` bash:config
# Raspberry Pi or low-memory systems
WORKER_THREADS=2
WORKER_MEMORY_GB=2
VLLM_GPU_MEMORY=0.5
SGLANG_MAX_BATCH_SIZE=2
```

# ## Multi-Environment Profiles

**Development Environment:**

``` bash:profiles
# Enable verbose logging for debugging
FLUXIBRI_LOG_LEVEL=debug
ENABLE_FLIGHT_RECORDER=1
BACKEND_SELECTION_MODE=auto
```

**Production Environment:**

``` bash:profiles
# Optimizations for stability
LOG_LEVEL=warn
ENERGY_MODE=efficient
MAX_MEMORY_GB=16
BACKEND_SELECTION_MODE=performance
```

# # Scaling and Production Deployment

# ## Load Balancing Setup

``` bash:production
# Multi-worker load distribution
WORKER_REPLICAS=3
BACKEND_SELECTION_MODE=auto
ENABLE_LOAD_BALANCING=1
```

# ## Monitoring Integration

``` bash:monitoring
# Backend selection metrics
curl -s http://localhost:9090/api/v1/query?query=sum\(backend_requests_total\)by\(backend\)

# Performance tracking
curl -s http://localhost:9090/api/v1/query?query=backend_latency_seconds{quantile=\"0.95\"}
```

# ## Backup and Failover

``` bash:resilience
# Automatic fallback configuration
BACKEND_FALLBACK_ORDER=vllm,sglang,llama.cpp
ENABLE_BACKEND_HEALTH_CHECKS=1
BACKEND_HEALTH_CHECK_INTERVAL=30s
```

------------------------------------------------------------------------

*This setup workflow ensures optimal backend selection based on your
hardware capabilities and workload requirements. Start with Option 1
(llama.cpp) for immediate functionality, then upgrade to
high-performance backends as needed.*

# # Related Operational Tasks

-   **[System Scaling](../../scale/performance-tuning.md)** - Optimize
    resource allocation
-   **[Monitoring Setup](../../../docs/2_how-to/monitor/health-dashboard.md)** - Track
    backend performance
-   **[Configuration Management](../../configure/)** - Advanced
    parameter tuning`</content>`{=html}
