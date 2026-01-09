---
title: "# Overview"
updated: 2026-01-09
---

# # Overview

This guide explains how to use the **ax-llm GitHub repository directly**
as the NPU backend for Fluxibri's hybrid worker, instead of building a
custom AXCL wrapper from scratch.

**Key Benefit:** Use proven, production-ready implementation → Saves 2-3
weeks of development.

# # Architecture

    Fluxibri Orchestrator
        ↓ (gRPC)
    Hybrid Worker (Go backend selector)
        ├─→ ax-llm API (port 8000) → AX8850 NPU (8-15 tok/s, 2-4W)
        └─→ llama.cpp HTTP (port 8126) → CPU fallback (3-5 tok/s, 5-7W)

The **Circuit Breaker** automatically routes requests: - NPU healthy →
send to ax-llm - NPU unhealthy → fallback to CPU - Periodic health
checks every 30 seconds

# # Quick Start (2-3 hours)

# ## 1. Run Setup Script

``` bash
cd /home/codeai/fluxibri_core
bash scripts/deploy/setup_ax_llm_integration.sh
```

This automated script: - Clones ax-llm repository - Detects AXCL SDK -
Builds ax-llm with CMake - Generates test scripts - Updates .env.local

# ## 2. Download ONNX Model

``` bash
# Create model directory
mkdir -p models/ax_llm

# Download Qwen2.5-1.5B or MiniCPM-1.2B
pip install huggingface-hub

huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
  --include "*.onnx" \
  --local-dir models/ax_llm
```

**Supported Models:** Qwen2.5, MiniCPM, SmolLM2, Llama3 (in ONNX format)

# ## 3. Start ax-llm Server

Terminal 1:

``` bash
bash scripts/deploy/start_ax_llm_server.sh \
  models/ax_llm/qwen2.5-1.5b.onnx \
  8000 \
  2048
```

Expected output:

    Starting ax-llm API server...
      Binary: /opt/ax-llm/build/install/bin/main_api
      Model: models/ax_llm/qwen2.5-1.5b.onnx
      Port: 8000
      Context: 2048
    [INFO] Loading model...
    [INFO] Starting API server on 0.0.0.0:8000
    [INFO] Ready for inference

# ## 4. Test Integration

Terminal 2:

``` bash
python3 scripts/test/test_ax_llm_integration.py
```

Expected results:

    ✓ Backend integration
    ✓ API health check
    ✓ Inference test
    Total: 3/3 tests passed

# ## 5. Build Fluxibri

Terminal 3:

``` bash
./scripts/quickstart.sh
```

Rebuilds worker with new `axera_llm_wrapper.go` backend.

# ## 6. Deploy

Terminal 4:

``` bash
./fluxibri up --quick
./fluxibri ask "What is Python?"
```

------------------------------------------------------------------------

# # Configuration

# ## Environment Variables

**Auto-configured in `.env.local`:**

``` bash
# ax-llm endpoint
AXERA_API_ADDR=http://localhost:8000
AXERA_API_PORT=8000

# Binary and models
AX_LLM_BIN=/opt/ax-llm/build/install/bin/main_api
AX_LLM_MODEL_DIR=/home/codeai/fluxibri_core/models/ax_llm

# Backend priority
BACKEND_PRIORITY=axera,llamacpp

# Health check
HEALTH_CHECK_INTERVAL=30

# Circuit breaker
CIRCUIT_BREAKER_THRESHOLD=5
CIRCUIT_BREAKER_TIMEOUT=60
```

# ## Backend Routing Logic

**Circuit Breaker States:**

1.  **CLOSED** (Normal)
    - All requests route to NPU
    - Health checks pass: Latency \< 500ms
    - 2/3 health checks passing
2.  **OPEN** (Failure)
    - All requests route to CPU fallback
    - Triggered by: 3 consecutive failures
    - Duration: 60 seconds (CIRCUIT_BREAKER_TIMEOUT)
3.  **HALF_OPEN** (Recovery)
    - After timeout, probe with 1 request
    - If successful → CLOSED
    - If fails → OPEN

------------------------------------------------------------------------

# # Performance

**Hardware:** Raspberry Pi 5 (8GB) + AX8850 NPU

**Model:** Qwen2.5-1.5B-Instruct

  Metric       ax-llm (NPU)    llama.cpp (CPU)
  ------------ --------------- -----------------
  TTFT         \~539ms         \~1200ms
  Token Rate   10.6 tok/s      4.2 tok/s
  Power        2-4W            5-7W
  Speedup      2.5-3x faster   baseline

------------------------------------------------------------------------

# # Troubleshooting

# ## "Cannot reach API at localhost:8000"

Check if server is running:

``` bash
ps aux | grep main_api
```

Start manually:

``` bash
/opt/ax-llm/build/install/bin/main_api \
  --model models/ax_llm/qwen2.5-1.5b.onnx \
  --port 8000
```

# ## "Model not found"

Create directory and download:

``` bash
mkdir -p models/ax_llm
huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
  --local-dir models/ax_llm
```

# ## "Circuit breaker opened, all requests failing"

Monitor health:

``` bash
curl -X POST http://localhost:8000/health \
  -H "Content-Type: application/json" \
  -d '{"prompt": "test", "max_tokens": 1}'
```

Check for model or memory issues in ax-llm server logs.

# ## "AX8850 NPU not detected"

``` bash
lspci | grep -i axera
```

Should show: `Device 0650: Axera Semiconductor Co., Ltd`

If not found, verify: 1. PCIe device connected 2. Kernel drivers loaded:
`lsmod | grep axera` 3. BIOS PCIe slot enabled

Fallback: Circuit breaker will route all requests to CPU (slower but
works).

------------------------------------------------------------------------

# # Files Created

**Go Backend:** - `pkg/worker/backends/axera_llm_wrapper.go` - Direct
ax-llm API wrapper

**Scripts:** - `scripts/deploy/setup_ax_llm_integration.sh` - Full
automation - `scripts/deploy/start_ax_llm_server.sh` - Start API server

**Tests:** - `scripts/test/test_ax_llm_integration.py` - Integration
tests

**Models:** - `models/ax_llm/` - ONNX model directory

**External:** - `../ax-llm/` - Cloned repository (git)

------------------------------------------------------------------------

# # Next Steps

1.  ✅ Run setup script
2.  ✅ Download model
3.  ✅ Start ax-llm server
4.  ✅ Test integration
5.  ✅ Build Fluxibri
6.  ✅ Deploy hybrid worker
7.  Monitor performance and adjust circuit breaker thresholds
8.  Test with different models (MiniCPM, SmolLM2)

------------------------------------------------------------------------

# # References

-   **ax-llm GitHub:** https://github.com/AXERA-TECH/ax-llm
-   **AXCL SDK:** https://www.axera.com/en/download
-   **Fluxibri Backend Interface:** `pkg/worker/backends/interface.go`
-   **Circuit Breaker Pattern:**
    https://en.wikipedia.org/wiki/Circuit_breaker_design_pattern
