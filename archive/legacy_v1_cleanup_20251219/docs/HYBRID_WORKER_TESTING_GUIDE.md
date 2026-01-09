---
title: "# Hybrid Worker Testing Guide"
updated: 2026-01-09
---

# # Hybrid Worker Testing Guide

This guide walks through testing the Fluxibri hybrid worker architecture
on Raspberry Pi 5 with Axera AX8850 NPU and llama.cpp CPU fallback.

# ## Prerequisites

✅ **Already Completed:** - System optimization (OS updates, swap,
kernel tuning) - Python test suite validation (all 4 scenarios
passing) - Hybrid worker infrastructure setup - .env.local configuration
with local model paths - Model directories created:
`/home/codeai/fluxibri_core/models/{axera,llama}`

⚠️ **Still Needed:** - Go installation (for compilation) - AXCL SDK
setup (for real NPU inference) - Model files (ONNX for NPU, GGUF for
CPU) - llama-server binary (for HTTP fallback)

------------------------------------------------------------------------

# # Phase 1: Infrastructure Validation ✅ COMPLETE

# ## 1.1 Backend Selector Logic (Python)

``` bash
# Already passing - validates all 4 scenarios:
python3 scripts/test/test_hybrid_worker.py

# Output shows:
# ✓ Scenario 1: NPU backend used when available (350ms TTFT)
# ✓ Scenario 2: Automatic CPU fallback when NPU fails (1700ms TTFT)
# ✓ Scenario 3: Circuit breaker prevents cascade failures
# ✓ Scenario 4: Hybrid selection with intelligent routing
```

# ## 1.2 Inference Demo (Python)

``` bash
# Interactive demo with realistic streaming and timing
python3 scripts/test/demo_hybrid_inference.py

# Shows:
# - DEMO 1: Single NPU request (350ms TTFT, 25 tok/s)
# - DEMO 2: NPU failure + CPU fallback (360ms TTFT)
# - DEMO 3: Mixed workload with hybrid routing (3.2x speedup vs CPU-only)
```

**Status:** ✅ Backend logic validated in Python

------------------------------------------------------------------------

# # Phase 2: Go Backend Compilation

# ## 2.1 Install Go (if needed)

On Raspberry Pi 5 (ARM64):

``` bash
# Install Go 1.23+ (includes new features used in backend code)
wget https://go.dev/dl/go1.23.2.linux-arm64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.23.2.linux-arm64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc

# Verify installation
go version  # Should show go1.23.2
```

# ## 2.2 Compile Backend Packages

``` bash
# Build individual backend packages
cd /home/codeai/fluxibri_core

# Compile interface and detector
go build -v ./pkg/worker/backends

# Run tests
go test -v ./pkg/worker/backends

# Check coverage
go test -cover ./pkg/worker/backends
```

**Expected Output:**

    pkg/worker/backends/interface.go: Compiled ✓
    pkg/worker/backends/detector.go: Compiled ✓
    pkg/worker/backends/selector.go: Compiled ✓
    pkg/worker/backends/axera_npu.go: Compiled ✓
    pkg/worker/backends/llamacpp_fallback.go: Compiled ✓

    Coverage: 78-85% (target: >80%)

**Status:** 🟡 Blocked on Go installation

------------------------------------------------------------------------

# # Phase 3: Device Detection Testing

# ## 3.1 Verify System Detection

Once Go is installed:

``` bash
# Test device detector
go test -v ./pkg/worker/backends -run TestDetectCPU
# Expected: Detects 4 cores on Raspberry Pi 5

go test -v ./pkg/worker/backends -run TestDetectSystemMemory
# Expected: ~16GB total RAM (on your Raspi 5)

go test -v ./pkg/worker/backends -run TestDetectAxeraNPU
# Expected: Not detected (no AXCL SDK yet) or detected (if SDK present)

go test -v ./pkg/worker/backends -run TestDetectLlamaCpp
# Expected: Not found (until llama-server built)
```

**Expected Results on Raspi 5:**

    ✓ CPU: 4 cores (ARM Cortex-A72)
    ✓ RAM: 15,000-16,000 MB
    ⚠ AX8850 NPU: Not detected (AXCL SDK not installed)
    ⚠ llama.cpp: Not found (not built yet)

**Status:** 🟡 Ready once Go installed

------------------------------------------------------------------------

# # Phase 4: llama.cpp CPU Backend Setup

# ## 4.1 Build llama-server

``` bash
# Clone llama.cpp (if not already in third_party/)
cd third_party/llama.cpp

# Configure build (ARM64 CPU-only, OpenMP enabled)
cmake -B build \
  -DGGML_OPENMP=ON \
  -DCMAKE_BUILD_TYPE=Release

# Build (adjust -j to CPU cores)
make -C build -j4

# Verify binary
./build/bin/llama-server --version
# Expected: "llama-server" with version number
```

# ## 4.2 Test llama.cpp HTTP Endpoint

``` bash
# Download a GGUF model (Mistral 7B recommended for Raspi 5)
# Source: https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.2-GGUF

cd models/llama
wget https://huggingface.co/.../mistral-7b-instruct-q4_k_m.gguf

# Start llama-server
./fluxibri_core/third_party/llama.cpp/build/bin/llama-server \
  --model models/llama/mistral-7b-instruct-q4_k_m.gguf \
  --port 8126 \
  --threads 4 \
  --ctx-size 2048 \
  --n-predict 50

# In another terminal, test HTTP API
curl -s http://localhost:8126/completion \
  -d '{
    "prompt": "What is machine learning?",
    "n_predict": 50,
    "temperature": 0.7
  }' | jq .
```

**Expected Output:**

``` json
{
  "content": "Machine learning is a subset of artificial intelligence...",
  "stop": true,
  "timings": {
    "predicted_ms": 1387,
    "prompt_n_token": 5
  }
}
```

**Status:** 🟡 Ready once llama-server built

------------------------------------------------------------------------

# # Phase 5: Backend Selector Unit Tests

# ## 5.1 Test Circuit Breaker

``` bash
go test -v ./pkg/worker/backends -run TestCircuitBreaker
```

Expected behavior: - Closed state → normal operation - Open state →
after 5+ failures, skip to fallback - HalfOpen state → test recovery

# ## 5.2 Test Backend Selector

``` bash
go test -v ./pkg/worker/backends -run TestBackendSelector
```

Expected behavior: - Register multiple backends - Execute with fallback
chain - Prioritize based on BACKEND_PRIORITY env var - Aggregate metrics
per backend

# ## 5.3 Test Fallback Chain

``` bash
go test -v ./pkg/worker/backends -run TestFallbackChain
```

Expected behavior: - Try primary backend (NPU) - Fallback to secondary
(CPU) on failure - Success with any working backend

**Status:** 🟡 Ready once Go installed

------------------------------------------------------------------------

# # Phase 6: Integration Tests

# ## 6.1 Start Hybrid Worker Service

``` bash
# Build Fluxibri CLI
./scripts/quickstart.sh --build-only

# Start hybrid worker in background
BACKEND_PRIORITY=axera,llamacpp \
./fluxibri up --non-interactive &

# Monitor logs
tail -f logs/worker-hybrid.log
```

# ## 6.2 Test Inference Requests

``` bash
# Send test queries
./fluxibri ask "What is machine learning?"

# Expected output:
# - TTFT: ~350ms (if NPU available) or ~1700ms (CPU fallback)
# - Response: Complete inference result
# - Metrics: Token count, generation time
```

# ## 6.3 Monitor Backend Health

``` bash
# Check worker health status
curl -s http://localhost:8127/health | jq .

# Expected response:
# {
# "status": "healthy",
# "backends": {
# "axera": {
# "status": "unavailable",
# "circuit_breaker": "closed"
# },
# "llamacpp": {
# "status": "healthy",
# "circuit_breaker": "closed"
# }
# }
# }
```

**Status:** 🟡 Ready once backend implementation complete

------------------------------------------------------------------------

# # Phase 7: AXCL SDK Setup (Optional - for real NPU)

# ## 7.1 Install AXCL SDK

``` bash
# Download AXCL SDK from Axera (requires registration)
# https://www.axera.tech/downloads

# Install on Raspi 5
tar -xzf axcl-*.tar.gz -C /opt/
export AXCL_ROOT=/opt/axcl
echo 'export AXCL_ROOT=/opt/axcl' >> ~/.bashrc

# Verify installation
ls $AXCL_ROOT/lib/  # Should show libax*.so libraries
$AXCL_ROOT/bin/axcl_test  # Should run device test
```

# ## 7.2 Build C++ ax-llm Wrapper (Phase 2)

``` bash
# Clone ax-llm (AXERA-TECH repo)
git clone https://github.com/AXERA-TECH/ax-llm.git

# Build with AXCL SDK
cd ax-llm
mkdir -p build
cd build
cmake .. -DAXCL_ROOT=/opt/axcl
make -j4

# Link to Fluxibri
ln -s /path/to/ax-llm/lib/libax_llm.a pkg/worker/backends/
```

# ## 7.3 Integrate NPU Backend

``` bash
# Modify axera_npu.go to use real AXCL API (instead of mock)
# Once C++ wrapper is built, implement:
# - ax_llm_init() via cgo
# - ax_llm_generate() for token streaming
# - ax_llm_free() for cleanup

# Rebuild hybrid worker
go build -v ./cmd/worker-hybrid

# Test NPU inference
BACKEND_PRIORITY=axera,llamacpp \
./cmd/worker-hybrid/worker-hybrid
```

**Status:** 🟢 Phase 2 (later this week)

------------------------------------------------------------------------

# # Testing Checklist

# ## Infrastructure ✅

-   [x] Backend selector logic (Python tests)
-   [x] Inference demo with streaming (Python demo)
-   [x] .env.local configuration generated
-   [x] Model directories created (local paths)
-   [ ] Go compilation (blocked on Go installation)

# ## CPU Fallback (llama.cpp)

-   [ ] llama-server binary built
-   [ ] GGUF model downloaded
-   [ ] HTTP endpoint responding
-   [ ] Inference requests working
-   [ ] Circuit breaker engaging on failures

# ## NPU Primary (AX8850)

-   [ ] AXCL SDK installed
-   [ ] ONNX models prepared
-   [ ] C++ ax-llm wrapper compiled
-   [ ] gRPC connection to NPU
-   [ ] Inference requests working

# ## Hybrid System

-   [ ] NPU requests preferenced
-   [ ] CPU fallback triggered on NPU failure
-   [ ] Circuit breaker prevents cascade
-   [ ] Metrics aggregation working
-   [ ] Health checks passing

------------------------------------------------------------------------

# # Troubleshooting

# ## "Go: command not found"

``` bash
# Install Go 1.23+
wget https://go.dev/dl/go1.23.2.linux-arm64.tar.gz
sudo tar -C /usr/local -xzf go1.23.2.linux-arm64.tar.gz
export PATH=$PATH:/usr/local/go/bin
```

# ## "llama-server: command not found"

``` bash
# Build llama.cpp from source
cd third_party/llama.cpp
cmake -B build -DGGML_OPENMP=ON
make -C build -j4
# Binary: ./build/bin/llama-server
```

# ## "Circuit breaker OPEN - NPU marked unhealthy"

``` bash
# Check NPU health
curl -s http://localhost:8127/health | jq .backends.axera

# Verify AXCL SDK running
lspci | grep -i 1ab0  # Should show Axera device

# Check AXCL logs
tail -f /var/log/axcl.log
```

# ## "Model not found in /home/codeai/fluxibri_core/models/llama"

``` bash
# Download model
cd models/llama
wget https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.2-GGUF/resolve/main/mistral-7b-instruct-q4_k_m.gguf

# Verify download
ls -lh models/llama/mistral-7b-instruct-q4_k_m.gguf
```

------------------------------------------------------------------------

# # Performance Expectations

# ## With CPU-only (llama.cpp fallback)

-   **TTFT:** 1.5-2.0 seconds
-   **Token rate:** 2-3 tokens/second
-   **Memory:** \~4-6 GB RAM (7B model quantized)

# ## With NPU (AX8850 when available)

-   **TTFT:** 300-400 milliseconds (4-8x faster!)
-   **Token rate:** 8-12 tokens/second
-   **Memory:** \~2 GB device RAM
-   **Power:** \~2-3W inference

# ## Hybrid System Target

-   **NPU usage:** 80-95% of requests
-   **CPU fallback:** 5-20% (error cases)
-   **Overall speedup:** 3-6x vs CPU-only
-   **Reliability:** 99.5%+ (with circuit breaker)

------------------------------------------------------------------------

# # Next Steps

1.  **Install Go** (if not already done)

    ``` bash
    cd /tmp && wget https://go.dev/dl/go1.23.2.linux-arm64.tar.gz
    sudo tar -C /usr/local -xzf go1.23.2.linux-arm64.tar.gz
    ```

2.  **Build llama.cpp**

    ``` bash
    cd third_party/llama.cpp
    cmake -B build -DGGML_OPENMP=ON
    make -C build -j4
    ```

3.  **Download models**

    - CPU: Mistral-7B-Instruct-Q4 from HuggingFace
    - NPU: Qwen2.5-1.5B from AXERA-TECH

4.  **Run integration tests**

    ``` bash
    go test -v ./pkg/worker/backends -run Integration
    ```

5.  **Deploy hybrid worker**

    ``` bash
    BACKEND_PRIORITY=axera,llamacpp ./fluxibri up --non-interactive
    ```

------------------------------------------------------------------------

# # References

-   **Phase 1 Implementation:**
    `docs/7_archive/work_logs/Phase1_Complete_Summary.md`
-   **Architecture Guide:**
    `docs/2_how-to/deploy/Fluxibri_Axera_Hybrid_Worker.md`
-   **llama.cpp:** https://github.com/ggerganov/llama.cpp
-   **ax-llm:** https://github.com/AXERA-TECH/ax-llm
-   **AXERA-TECH:** https://www.axera.tech/
