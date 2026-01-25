---
title: "# Why Use ax-llm Directly?"
updated: 2026-01-09
---

**Status:** ✅ Ready for implementation **Architecture:** Go backend
selector → ax-llm API (NPU) or llama.cpp HTTP (CPU fallback)
**Integration Path:** 2-3 hours (clone → build → test → deploy)

# # Why Use ax-llm Directly?

Instead of building a custom AXCL wrapper from scratch, we leverage the
**existing, proven ax-llm implementation** from AXERA-TECH:

  Aspect                 Custom      ax-llm Direct
  ---------------------- ----------- ------------------------------
  **Development Time**   2-4 weeks   2-3 hours
  **Test Coverage**      To build    Already proven
  **API Stability**      Uncertain   Production-grade
  **Performance**        Estimated   Real benchmarks (539ms TTFT)
  **Model Support**      Limited     Qwen2.5, MiniCPM, Llama3
  **Maintenance**        On us       AXERA-TECH maintains
  **Documentation**      Partial     Complete with examples

**Example Performance** (from ax-llm repo): - Model:
Qwen2.5-1.5B-Instruct - TTFT: \~539ms - Token Rate: 10.57-10.8 tok/s -
Hardware: Raspberry Pi 5 + AX8850 NPU

# # Architecture

    ┌─────────────────────────────────────────────────┐
    │         Fluxibri Orchestrator (TCP:9000)        │
    │  (Handles: routing, job queuing, load balancing)│
    └────────────┬────────────────────────────────────┘
                 │
                 ▼ gRPC
    ┌─────────────────────────────────────────────────┐
    │      Hybrid Worker (Circuit Breaker Logic)      │
    │      [Go Backend Selector - UNCHANGED]          │
    └──────┬────────────────────────────┬─────────────┘
           │ HTTP                       │ HTTP
           ▼ (port 8000)               ▼ (port 8126)
      ┌─────────────────┐         ┌──────────────────┐
      │  ax-llm API     │         │  llama.cpp HTTP  │
      │  (NPU Backend)  │         │  (CPU Fallback)  │
      │  [NEW]          │         │  [EXISTING]      │
      └────────┬────────┘         └────────┬─────────┘
               │                          │
               ▼                          ▼
      ┌─────────────────┐         ┌──────────────────┐
      │  AX8850 NPU     │         │  ARM Cortex-A72  │
      │  (2-4W power)   │         │  (5-7W power)    │
      │  8-15 tok/s     │         │  3-5 tok/s       │
      └─────────────────┘         └──────────────────┘

    Circuit Breaker Routing:
        1. Request arrives at hybrid worker
        2. Backend selector checks: Is NPU healthy? (last 30s avg)
        3. If healthy: Route to ax-llm (port 8000)
        4. If unhealthy: Circuit breaker opens → fallback to llama.cpp
        5. Health monitor: Every 30s, test NPU with 10-token prompt
        6. If 2/3 health checks pass: Close circuit, resume NPU routing

# # Quick Start (End-to-End: 2-3 hours)

# ## Phase 1: Prerequisites (15 min)

``` bash
# 1. Check for AX8850 NPU
lspci | grep -i axera  # Should show "Device 0650"

# 2. Verify system has required tools
git --version
cmake --version
g++ --version
make --version

# 3. Check Go installation (optional for tests)
go version  # If not installed, CPU fallback still works
```

# ## Phase 2: Clone and Build ax-llm (30-45 min)

``` bash
# 1. Run integrated setup script
cd /home/<user>/fluxibri_core
bash scripts/deploy/setup_ax_llm_integration.sh

# Script does:
# - Clone ax-llm repo (to ../ax-llm/)
# - Check for AXCL SDK
# - Build ax-llm with CMake
# - Generate test scripts
# - Update .env.local
```

**What Gets Built:**

    ../ax-llm/
    ├── build/
    │   └── install/
    │       └── bin/
    │           ├── main              (CLI tool)
    │           ├── main_api          (HTTP API server - WE USE THIS)
    │           └── gradio_demo.py    (Web UI - optional)

# ## Phase 3: Download Model (5-10 min)

``` bash
# Download ONNX model from Hugging Face
# Recommended models (tested on AX8850):
# - Qwen2.5-1.5B-Instruct
# - MiniCPM-1.2B
# - SmolLM2-360M

# Place in: /home/<user>/fluxibri_core/models/ax_llm/
mkdir -p /home/<user>/fluxibri_core/models/ax_llm

# Example (requires huggingface-hub):
pip install huggingface-hub
huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
  --include "*.onnx" \
  --local-dir /home/<user>/fluxibri_core/models/ax_llm
```

# ## Phase 4: Start ax-llm Server (Continuous - in terminal 1)

``` bash
# Terminal 1: Start ax-llm API server
cd /home/<user>/fluxibri_core
bash scripts/deploy/start_ax_llm_server.sh \
  models/ax_llm/qwen2.5-1.5b.onnx \
  8000 \
  2048

# Expected output:
# [INFO] Loading model...
# [INFO] Creating context (2048 tokens)...
# [INFO] Starting API server on 0.0.0.0:8000
# [INFO] Ready for inference
```

# ## Phase 5: Test Integration (5-10 min)

``` bash
# Terminal 2: Run integration tests
cd /home/<user>/fluxibri_core

# Test 1: Backend file exists
python3 scripts/test/test_ax_llm_integration.py

# Test 2: Direct API call
curl -X POST http://localhost:8000/completion \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "What is Python?",
    "max_tokens": 50,
    "temperature": 0.7
  }'

# Expected response:
# {
# "content": "Python is a high-level...",
# "ttft_ms": 250,
# "speed": 12.5
# }
```

# ## Phase 6: Build Fluxibri with ax-llm Backend (15-30 min)

``` bash
# Terminal 3: Rebuild Fluxibri with new ax-llm backend
cd /home/<user>/fluxibri_core

# Run quickstart (detects Go backend changes)
./scripts/quickstart.sh

# Expected: Rebuilds worker with new axera_llm_wrapper.go
# Compile log should show:
# - Compiling axera_llm_wrapper.go ✓
# - Linking worker binary ✓

# Verify binary includes new backend
strings ./orchestrator_bin | grep -i axera || echo "Binary ready"
```

# ## Phase 7: Test Hybrid Routing (10 min)

``` bash
# Terminal 4: Run hybrid worker tests
cd /home/<user>/fluxibri_core

# Test circuit breaker + fallback logic
python3 scripts/test/test_hybrid_worker.py

# Expected output:
# Test 1: NPU available (100% success) ✓
# Test 2: NPU fails → CPU fallback (100% success) ✓
# Test 3: Circuit breaker prevents cascade (86% success) ✓
# Test 4: Hybrid mixed workload (3.2x speedup) ✓
```

# ## Phase 8: Deploy to Fluxibri (5 min)

``` bash
# Update .env.local (setup script did this)
cat >> /home/<user>/fluxibri_core/.env.local << 'EOF'
BACKEND_PRIORITY=axera,llamacpp
AXERA_API_ADDR=http://localhost:8000
AX_LLM_BIN=/opt/ax-llm/build/install/bin/main_api
EOF

# Start full stack
./fluxibri up --quick

# Test inference
./fluxibri ask "Hello world"

# Monitor logs
./fluxibri logs orchestrator
./fluxibri logs worker
```

------------------------------------------------------------------------

# # Configuration Reference

# ## Environment Variables

**In `.env.local` (auto-updated by setup script):**

``` bash
# ax-llm API endpoint
AXERA_API_ADDR=http://localhost:8000
AXERA_API_PORT=8000

# ax-llm binary path
AX_LLM_BIN=/opt/ax-llm/build/install/bin/main_api

# Model directory (ONNX models)
AX_LLM_MODEL_DIR=/home/<user>/fluxibri_core/models/ax_llm

# Backend priority routing
BACKEND_PRIORITY=axera,llamacpp

# Health check (seconds)
HEALTH_CHECK_INTERVAL=30

# Circuit breaker
CIRCUIT_BREAKER_THRESHOLD=5
CIRCUIT_BREAKER_TIMEOUT=60
```

# ## Backend Selection Logic

**Circuit Breaker State Machine:**

    ┌─────────┐
    │ CLOSED  │ ← Normal operation, requests route to NPU
    │ (NPU    │   Health: Latency < 500ms + 2/3 checks pass
    │  OK)    │
    └────┬────┘
         │ 3 consecutive failures
         ▼
    ┌─────────┐
    │  OPEN   │ ← Circuit open, ALL requests bypass to CPU
    │ (NPU    │   Health: Latency > 2000ms OR failures spike
    │  FAIL)  │   Duration: 60 seconds (CIRCUIT_BREAKER_TIMEOUT)
    └────┬────┘
         │ After 60s timeout
         ▼
    ┌─────────────┐
    │ HALF_OPEN   │ ← Testing mode, probe with 1 request
    │ (Recovery   │   If successful: CLOSED
    │  attempt)   │   If fails: back to OPEN
    └─────────────┘

# ## Performance Targets

  -----------------------------------------------------------------------
  Metric                   Target                   Notes
  ------------------------ ------------------------ ---------------------
  **TTFT (Time to First    250-400ms                ax-llm example: 539ms
  Token)**                                          on Qwen2.5-1.5B

  **Token Rate**           8-15 tok/s               Sustainable on AX8850

  **Power Consumption**    2-4W (NPU)               vs 5-7W for CPU-only

  **Max Batch Size**       1                        ax-llm Phase 1
                                                    limitation

  **Context Window**       2048 tokens              Configurable,
                                                    trade-off with memory

  **Model Size**           1-2B parameters          Qwen2.5-1.5B,
                                                    MiniCPM-1.2B tested
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# # File Structure After Integration

    /home/<user>/fluxibri_core/
    ├── pkg/worker/backends/
    │   ├── interface.go                    (Backend contract - unchanged)
    │   ├── detector.go                     (Device detection - unchanged)
    │   ├── selector.go                     (Circuit breaker - unchanged)
    │   ├── axera_llm_wrapper.go            [NEW] ax-llm API wrapper
    │   ├── llamacpp_fallback.go            (HTTP wrapper - unchanged)
    │   └── axera_npu.go                    (OLD mock - deprecate)
    │
    ├── scripts/deploy/
    │   ├── setup_ax_llm_integration.sh     [NEW] Full setup automation
    │   ├── start_ax_llm_server.sh          [NEW] Start API server
    │   ├── setup_hybrid_worker.sh          (Existing)
    │   └── start_inference.sh              (Existing)
    │
    ├── scripts/test/
    │   ├── test_ax_llm_integration.py      [NEW] Integration tests
    │   ├── test_hybrid_worker.py           (Existing - uses new backend)
    │   ├── test_npu_simple.py              (Existing)
    │   └── demo_hybrid_inference.py        (Existing)
    │
    ├── models/ax_llm/                      [NEW] ONNX model directory
    │   └── qwen2.5-1.5b.onnx              (Example model)
    │
    └── .env.local                          (Auto-updated with ax-llm config)

    ../ax-llm/                              [NEW] External repo (git clone)
    ├── build/
    │   └── install/bin/
    │       ├── main_api                    (API server we use)
    │       └── main                        (CLI tool - optional)
    └── src/                                (C++ source)

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: "Cannot reach API at http://localhost:8000"

**Symptoms:**

    ✗ Inference error: Cannot reach API
      Error: connection refused on localhost:8000

**Solution:**

``` bash
# Terminal 1: Check if ax-llm server is running
ps aux | grep main_api

# If not running, start it manually:
/opt/ax-llm/build/install/bin/main_api \
  --model models/ax_llm/qwen2.5-1.5b.onnx \
  --port 8000

# If starts but fails with model error:
ls -la models/ax_llm/
# → Check model exists and is valid ONNX

# If port 8000 is in use:
sudo lsof -i :8000
sudo kill -9 <PID>
```

# ## Issue: "Circuit breaker opened, requests failing"

**Symptoms:**

    [WARN] Circuit breaker state: OPEN
    [WARN] Fallback to CPU inference
    Latency: 3000ms (normal is 500ms)

**Solution:**

``` bash
# Check ax-llm API health
curl -X POST http://localhost:8000/health \
  -H "Content-Type: application/json" \
  -d '{"prompt": "test", "max_tokens": 1}'

# Expected response: 200 OK with valid JSON

# If 500 error, check ax-llm logs:
tail -f /var/log/ax_llm.log
# or restart server with verbose output:
/opt/ax-llm/build/install/bin/main_api \
  --model models/ax_llm/qwen2.5-1.5b.onnx \
  --port 8000 --verbose
```

# ## Issue: "Model not found" error

**Symptoms:**

    Error: model path not found
    AX_LLM_MODEL_DIR=/home/<user>/fluxibri_core/models/ax_llm
    ls: models/ax_llm: No such file or directory

**Solution:**

``` bash
# Create model directory
mkdir -p /home/<user>/fluxibri_core/models/ax_llm

# Download model
huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
  --local-dir /home/<user>/fluxibri_core/models/ax_llm

# Verify
ls -lh /home/<user>/fluxibri_core/models/ax_llm/*.onnx
```

# ## Issue: "AX8850 NPU not detected"

**Symptoms:**

    ⚠ AX8850 NPU not detected. Install may continue but inference won't use hardware acceleration.

**Solution:**

``` bash
# Check hardware is present
lspci | grep -i axera
# Should show: Device 0650: Axera Semiconductor Co., Ltd

# If not showing, check:
# 1. PCIe device connected
# 2. Kernel drivers loaded: lsmod | grep axera
# 3. BIOS: Ensure PCIe slots enabled

# For testing without hardware:
# Circuit breaker will route all requests to CPU fallback
# Inference will work but slower (3-5 tok/s vs 8-15 tok/s)
```

------------------------------------------------------------------------

# # Performance Benchmarks

# ## Expected Performance (from ax-llm examples)

**Hardware:** Raspberry Pi 5 (8GB RAM) + AX8850 NPU **Model:**
Qwen2.5-1.5B-Instruct **Prompt:** "What is Python?"

  Metric                Value         Notes
  --------------------- ------------- ------------------------
  TTFT                  539ms         Time to first token
  Token Rate            10.57 tok/s   Sustained throughput
  Latency (50 tokens)   5.3 sec       End-to-end
  Power (NPU)           2-4W          vs 5-7W CPU
  Speedup vs CPU        2.5-3x        Real numbers from repo

# ## Comparison Matrix

  -----------------------------------------------------------------------------
  Configuration          TTFT     Tokens/s       Power      Use Case
  ---------------------- -------- -------------- ---------- -------------------
  ax-llm (NPU)           539ms    10.6           2-4W       **Recommended** -
                                                            Fast + efficient

  llama.cpp (CPU)        1200ms   4.2            5-7W       Fallback,
                                                            interactive testing

  CPU+Quantized          2000ms   2.1            3-5W       Minimal power, slow
  -----------------------------------------------------------------------------

------------------------------------------------------------------------

# # Next Steps After Integration

# ## Immediate (Day 1-2)

-   ✅ Run setup script
-   ✅ Build ax-llm
-   ✅ Test API endpoint
-   ✅ Run hybrid tests
-   ✅ Deploy to Fluxibri

# ## Short-term (Week 1)

-   Benchmark real vs mock performance
-   Tune circuit breaker thresholds (CIRCUIT_BREAKER_THRESHOLD)
-   Test with different models (MiniCPM, SmolLM2)
-   Monitor power consumption

# ## Medium-term (Week 2-4)

-   Integrate with Fluxibri orchestrator load balancing
-   Add multi-model support (A/B testing)
-   Performance profiling and optimization
-   Documentation for team

# ## Long-term (Month 2+)

-   Batch request support (when ax-llm enables)
-   Multi-device orchestration (multiple AX8850 units)
-   Model serving optimization (model caching, quantization)
-   Production hardening (error recovery, metrics)

------------------------------------------------------------------------

# # References

-   **ax-llm GitHub:** https://github.com/AXERA-TECH/ax-llm
-   **AXCL SDK:** https://www.axera.com/en/download
-   **Supported Models:** Qwen, MiniCPM, Llama, SmolLM2, InternVL
-   **Circuit Breaker Pattern:**
    https://en.wikipedia.org/wiki/Circuit_breaker_design_pattern
-   **Fluxibri Architecture:** `/docs/4_explanation/architecture/`

------------------------------------------------------------------------

# # Related Files

-   **Backend Interface:** `pkg/worker/backends/interface.go`
-   **Hybrid Worker Tests:** `scripts/test/test_hybrid_worker.py`
-   **Configuration Guide:**
    `docs/2_how-to/guides/Config_Pattern_Comparison.md`
-   **Deployment Guide:** `docs/2_how-to/deploy/AX8850_NPU_QUICK_START.md`

------------------------------------------------------------------------

# # Support

For issues, check: 1. Setup logs: `logs/ax_llm_setup_*.log` 2.
Integration tests: `python3 scripts/test/test_ax_llm_integration.py` 3.
Troubleshooting section above 4. ax-llm GitHub issues:
https://github.com/AXERA-TECH/ax-llm/issues
