---
title: "# Execution Plan: ax-llm Integration"
updated: 2026-01-09
---

# # Execution Plan: ax-llm Integration

# ## Overview

Integrate AXERA-TECH/ax-llm directly with Fluxibri hybrid worker to
enable real NPU inference on Raspberry Pi 5 with AX8850.

**Timeline:** 2-3 hours **Hardware:** Raspberry Pi 5 + AX8850 NPU
**Expected Performance:** 539ms TTFT, 10.6 tok/s

------------------------------------------------------------------------

# # Phase 1: Automated Setup (30 minutes)

# ## Step 1.1: Run Setup Script

    cd /home/codeai/fluxibri_core
    bash scripts/deploy/setup_ax_llm_integration.sh

**What it does:** - Clones ax-llm GitHub repo to ../ax-llm/ - Verifies
AXCL SDK (optional for ax-context branch) - Builds ax-llm with CMake -
Creates test and startup scripts - Updates .env.local with configuration

**Expected output:**

    === Setup Complete! ===
    ✓ ax-llm is ready for integration
    Next Steps: Download ONNX Model...

------------------------------------------------------------------------

# # Phase 2: Model Setup (10 minutes)

# ## Step 2.1: Create Model Directory

    mkdir -p models/ax_llm

# ## Step 2.2: Download ONNX Model

Option A: Using HuggingFace CLI

    pip install huggingface-hub
    huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
      --include "*.onnx" \
      --local-dir models/ax_llm

Option B: Supported Models

-   Qwen2.5-1.5B (recommended)
-   MiniCPM-1.2B
-   SmolLM2-360M
-   Llama3 (if available in ONNX)

**Verify model exists:**

    ls -lh models/ax_llm/*.onnx

------------------------------------------------------------------------

# # Phase 3: Start Services (5 minutes)

# ## Step 3.1: Terminal 1 - Start ax-llm API Server

    bash scripts/deploy/start_ax_llm_server.sh \
      models/ax_llm/qwen2.5-1.5b.onnx 8000 2048

Wait for output:

    [INFO] Loading model...
    [INFO] Starting API server on 0.0.0.0:8000
    [INFO] Ready for inference

------------------------------------------------------------------------

# # Phase 4: Integration Testing (15 minutes)

# ## Step 4.1: Terminal 2 - Run Integration Tests

    python3 scripts/test/test_ax_llm_integration.py

**Expected results:**

    [TEST] Checking ax-llm API health...
      ✓ API health check passed

    [TEST] Running ax-llm inference test...
      ✓ Inference completed in 2.15s
        Content: Python is a high-level programming language...
        TTFT: 539ms
        Speed: 10.6 tok/s

    [TEST] Checking Go backend integration...
      ✓ Backend wrapper found: pkg/worker/backends/axera_llm_wrapper.go

    Test Summary
      [✓ PASS] Backend integration
      [✓ PASS] API health check
      [✓ PASS] Inference test

    Total: 3/3 tests passed
    ✓ All tests passed! ax-llm integration is ready.

# ## Step 4.2: Direct API Test (optional)

    curl -X POST http://localhost:8000/completion \
      -H "Content-Type: application/json" \
      -d '{"prompt": "What is Python?", "max_tokens": 50, "temperature": 0.7}'

**Expected response:**

``` json
{
  "content": "Python is a high-level, interpreted programming language known for its simplicity...",
  "ttft_ms": 539,
  "speed": 10.6
}
```

------------------------------------------------------------------------

# # Phase 5: Fluxibri Build (20 minutes)

# ## Step 5.1: Terminal 3 - Rebuild Fluxibri

    ./scripts/quickstart.sh

**What it does:** - Detects axera_llm_wrapper.go changes - Rebuilds Go
binaries with new backend - Runs quick smoke tests

**Verify backend compiled:**

    strings ./orchestrator_bin | grep -i "axera_llm" && echo "✓ Backend included"

------------------------------------------------------------------------

# # Phase 6: Deploy Hybrid Worker (10 minutes)

# ## Step 6.1: Terminal 4 - Start Fluxibri Stack

    ./fluxibri up --quick

# ## Step 6.2: Test Inference

    ./fluxibri ask "Hello world"

**Monitor logs:**

    ./fluxibri logs orchestrator
    ./fluxibri logs worker

------------------------------------------------------------------------

# # Configuration Reference

# ## Environment Variables (Auto-Set by Setup Script)

    AXERA_API_ADDR=http://localhost:8000
    AXERA_API_PORT=8000
    AX_LLM_BIN=/opt/ax-llm/build/install/bin/main_api
    AX_LLM_MODEL_DIR=models/ax_llm
    BACKEND_PRIORITY=axera,llamacpp
    HEALTH_CHECK_INTERVAL=30
    CIRCUIT_BREAKER_THRESHOLD=5
    CIRCUIT_BREAKER_TIMEOUT=60

# ## Backend Routing

**Route Selection (in order):**

1.  Check: Is NPU (axera) healthy?
2.  If YES → Send request to http://localhost:8000 (ax-llm)
3.  If NO → Send request to http://localhost:8126 (llama.cpp fallback)
4.  Record response time and success/failure
5.  Every 30s: Health check with small request

**Circuit Breaker States:**

-   CLOSED: Normal, NPU routing active
-   OPEN: 3 consecutive failures, CPU fallback active
-   HALF_OPEN: After 60s timeout, testing NPU recovery

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: API Not Reachable

    Error: Cannot reach API at http://localhost:8000

**Solution:**

    ps aux | grep main_api
# If not running, start manually:
    /opt/ax-llm/build/install/bin/main_api \
      --model models/ax_llm/qwen2.5-1.5b.onnx --port 8000

# ## Issue: Model Not Found

    Error: model path not found: models/ax_llm/qwen2.5-1.5b.onnx

**Solution:**

    mkdir -p models/ax_llm
    huggingface-cli download Qwen/Qwen2.5-1.5B-Instruct \
      --local-dir models/ax_llm
    ls models/ax_llm/*.onnx

# ## Issue: Circuit Breaker Always Open

    [WARN] Circuit breaker state: OPEN
    [WARN] Fallback to CPU inference

**Solution:** Check ax-llm server health

    curl -X POST http://localhost:8000/health \
      -H "Content-Type: application/json" \
      -d '{"prompt": "test", "max_tokens": 1}'

Should return 200 OK with valid JSON response.

# ## Issue: AX8850 NPU Not Detected

    ⚠ AX8850 NPU not detected

**Check hardware:**

    lspci | grep -i axera
# Should show: Device 0650: Axera Semiconductor Co., Ltd

If not found: Inference still works via CPU fallback (slower).

------------------------------------------------------------------------

# # Performance Expectations

  Component         TTFT     Token Rate   Power
  ----------------- -------- ------------ -------
  ax-llm (NPU)      539ms    10.6 tok/s   2-4W
  llama.cpp (CPU)   1200ms   4.2 tok/s    5-7W
  Speedup           2.2x     2.5x         1.7x

------------------------------------------------------------------------

# # Files Created

**Go Backend:** - `pkg/worker/backends/axera_llm_wrapper.go` (420 lines)

**Automation Scripts:** - `scripts/deploy/setup_ax_llm_integration.sh`
(350+ lines) - `scripts/deploy/start_ax_llm_server.sh` (40 lines)

**Testing:** - `scripts/test/test_ax_llm_integration.py` (120 lines)

**Documentation:** - This file (execution plan)

**External (Cloned):** - `../ax-llm/` (AXERA-TECH repository)

**Models:** - `models/ax_llm/` (ONNX models directory)

------------------------------------------------------------------------

# # Next Steps After Integration

1.  Benchmark real vs mock performance (compare with Phase 1 demo)
2.  Tune circuit breaker thresholds based on actual latency
3.  Test with different models (MiniCPM, SmolLM2)
4.  Monitor power consumption (verify 2-4W NPU vs 5-7W CPU)
5.  Integrate with Fluxibri orchestrator load balancing
6.  Production hardening (error recovery, metrics)

------------------------------------------------------------------------

# # References

-   ax-llm GitHub: https://github.com/AXERA-TECH/ax-llm
-   AXCL SDK: https://www.axera.com/en/download
-   Circuit Breaker Pattern:
    https://en.wikipedia.org/wiki/Circuit_breaker_design_pattern
-   Fluxibri Backend Interface: `pkg/worker/backends/interface.go`

------------------------------------------------------------------------

# # Success Criteria

✓ Setup script runs without errors ✓ ax-llm API responds on port 8000 ✓
Integration tests pass (3/3) ✓ Inference produces valid output ✓ Hybrid
worker builds successfully ✓ Fluxibri starts with hybrid backend ✓
Performance within expectations (TTFT \< 800ms)

------------------------------------------------------------------------

**Created:** 2025-10-27 **Status:** Ready for Implementation **Estimated
Duration:** 2-3 hours
