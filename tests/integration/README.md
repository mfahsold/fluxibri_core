---
title: "Multi-Backend Integration Testing Guide"
summary: Automated testing for multi-backend orchestration with detailed logging and validation
updated: 2025-12-19
---

# Multi-Backend Integration Testing

This directory contains automated integration tests for the multi-backend inference system, validating intelligent routing between llama.cpp, vLLM, and future backends (SGLang, PowerInfer, etc.).

## Overview

The test suite validates:

1. **Backend Selection Logic** - Complexity-based routing (simple → CPU, complex → GPU)
2. **Adapter Integration** - HTTP/gRPC communication with backend services
3. **Streaming Generation** - SSE streaming across different backends
4. **Output Quality** - Prompt-specific validation of generated text
5. **Performance Metrics** - Latency, throughput, and resource utilization

## Quick Start

```bash
# Ensure stack is running
./fluxibri up --quick

# Run integration tests (auto-detects available backends)
./scripts/tests/run_multibackend_integration.sh

# Run with vLLM backend (requires GPU)
docker compose --profile vllm up -d vllm_server
./scripts/tests/run_multibackend_integration.sh

# Full benchmark suite (10min+)
RUN_FULL=1 ./scripts/tests/run_multibackend_integration.sh
```

## Test Scenarios

### 1. Backend Selection Heuristics (`TestBackendSelectionHeuristics`)

Validates the complexity estimation logic:

- **Short queries** (e.g., "Hi") → CPU backend
- **Factual queries** (e.g., "What is 2+2?") → CPU backend
- **Long queries** (>500 chars) → GPU backend
- **Complex keywords** ("explain", "analyze", "code") → GPU backend

**Expected Output:**
```
Query: Explain how quantum computing works
Logic: Contains 'explain' keyword → GPU
Selected: vllm_gpu (CUDA)
Expected GPU: true, Got GPU: true
```

### 2. Streaming Generation (`TestMultiBackendStreaming`)

Tests SSE streaming with real backends:

- **llama.cpp**: Baseline CPU streaming
- **vLLM**: GPU-accelerated streaming with FlashInfer

**Expected Output:**
```
🌊 Testing streaming with backend: vllm_gpu
📋 Query: Count from 1 to 10.
📡 Streaming chunks:
   Chunk 1: "1" (done=false)
   Chunk 2: ", 2" (done=false)
   Chunk 3: ", 3" (done=false)
   ...
   Chunk 10: "10." (done=true)
✅ Streaming completed:
   Duration: 1.2s
   Chunks received: 10
   Total text length: 45 chars
```

### 3. Full Multi-Backend Integration (`TestMultiBackendIntegration`)

End-to-end validation with 4 test queries:

1. **Simple factual** → CPU backend, validates numeric answer
2. **Medium enumeration** → CPU backend, validates list structure
3. **Complex reasoning** → GPU backend, validates architectural discussion
4. **Code generation** → GPU backend, validates function definition

**Expected Output:**
```
================================================================================
🧪 Test: Complex reasoning query → GPU backend
📋 Query: Explain the architectural differences between monolithic and microservices...
================================================================================

🔀 Step 1: Backend Selection
✅ Selected backend: vllm_gpu
   Type: vllm
   Hardware: CUDA
   Energy Profile: medium
   Endpoint: http://localhost:8000
   Job Queue: jobs.vllm_gpu

🏭 Step 2: Adapter Creation
✅ Created vllm adapter for endpoint http://localhost:8000

🔌 Step 3: Adapter Initialization
✅ Adapter initialized successfully

🏥 Step 4: Health Check
✅ Health check passed: healthy

⚡ Step 5: Synchronous Generation
✅ Generation completed in 4.2s
   Tokens: 127
   Throughput: 30.24 tokens/sec

✅ Step 6: Output Validation
📝 Complex query output: Monolithic systems integrate all components into...
   ✓ Contains architectural patterns
   ✓ Discusses trade-offs
   ✓ Response length > 200 chars

📊 Step 7: Metrics Collection
✅ Metrics collected:
   Throughput: 30.24 tokens/sec
   Latency P50: 140ms
   Latency P95: 280ms
   Queue Depth: 0

================================================================================
✅ Test PASSED: Complex reasoning query → GPU backend
================================================================================
```

## Test Configuration

### Environment Variables

```bash
# Backend registry path
BACKEND_CONFIG_PATH=deploy/config/backends.yaml

# Test execution
RUN_FULL=1          # Run full benchmark suite (default: 0)
VERBOSE=1           # Verbose test output (default: 1)

# Backend endpoints (from .env)
LLAMA_SERVER_ENDPOINT=http://localhost:8081
VLLM_ENDPOINT=http://localhost:8000
```

### Backend Registry (`backends.yaml`)

```yaml
backends:
  - name: llama_cpp_local
    type: llama.cpp
    endpoint: http://localhost:8081
    hardware: CPU
    energy_profile: low
    
  - name: vllm_gpu
    type: vllm
    endpoint: http://localhost:8000
    hardware: CUDA
    energy_profile: medium
```

## Interpreting Results

### Success Criteria

✅ **Backend Selection**: Complexity heuristics correctly route queries
✅ **Adapter Health**: All adapters initialize and pass health checks
✅ **Generation Quality**: Output contains expected content/structure
✅ **Streaming**: SSE chunks received without errors
✅ **Performance**: Throughput within expected range (llama.cpp: 2-5 t/s, vLLM: 20-40 t/s)

### Common Issues

#### 1. "No backend services available"

**Cause**: Stack not running or services unhealthy

**Fix**:
```bash
# Check service status
docker ps | grep -E "llama_server|vllm_server"

# Restart stack
./fluxibri up --quick

# For vLLM (requires GPU):
docker compose --profile vllm up -d vllm_server
```

#### 2. "Backend registry not loaded"

**Cause**: `BACKEND_CONFIG_PATH` not set or file missing

**Fix**:
```bash
# Verify backends.yaml exists
ls -la deploy/config/backends.yaml

# Set path in .env
echo "BACKEND_CONFIG_PATH=deploy/config/backends.yaml" >> .env
```

#### 3. "Health check failed"

**Cause**: Backend service not ready or endpoint incorrect

**Fix**:
```bash
# Test llama.cpp health
curl http://localhost:8081/health

# Test vLLM health
curl http://localhost:8000/health

# Check backend logs
docker logs llama_server
docker logs vllm_server
```

#### 4. "Stream chunk error"

**Cause**: SSE connection interrupted or backend timeout

**Fix**:
```bash
# Increase timeout in test
TEST_TIMEOUT=10m ./scripts/tests/run_multibackend_integration.sh

# Check backend load
docker stats llama_server vllm_server
```

## Test Logs

All test runs generate detailed logs in `logs/multibackend_integration_*.log`:

```bash
# View latest log
less logs/multibackend_integration_$(ls -t logs/multibackend_integration_*.log | head -1)

# Search for failures
grep -i "fail\|error" logs/multibackend_integration_*.log

# Extract performance metrics
grep "Throughput:" logs/multibackend_integration_*.log
```

## Performance Benchmarks

Expected throughput (from research):

| Backend | Hardware | Throughput | Latency P50 | Notes |
|---------|----------|------------|-------------|-------|
| llama.cpp | CPU (12 cores) | 2-5 t/s | 200-400ms | Baseline, no GPU |
| llama.cpp | Vulkan (Adreno) | 5-10 t/s | 100-200ms | ARM GPU acceleration |
| vLLM | CUDA (Nvidia) | 20-40 t/s | 80-150ms | FlashInfer attention |
| SGLang | CUDA (Nvidia) | 40-80 t/s | 50-100ms | RadixAttention (Phase 3) |

**Test Validation**: If measured throughput is <50% of expected, investigate:

1. GPU not detected (check `nvidia-smi` or `vulkaninfo`)
2. Model size exceeds GPU memory (reduce `VLLM_MAX_MODEL_LEN`)
3. High system load (check `htop`, `docker stats`)

## Extending Tests

### Add New Test Scenario

```go
// In tests/integration/multi_backend_test.go
{
    name:          "Your test name",
    query:         "Your prompt",
    expectBackend: "gpu", // or "cpu"
    expectGPU:     true,  // or false
    validateOutput: func(t *testing.T, output string) {
        assert.Contains(t, output, "expected keyword")
        assert.Greater(t, len(output), 100)
    },
}
```

### Add New Backend

```yaml
# In deploy/config/backends.yaml
- name: sglang_gpu
  type: sglang
  endpoint: http://localhost:30000
  hardware: CUDA
  energy_profile: high
```

```go
// In pkg/worker/backend_adapter/factory.go
case "sglang":
    return NewSGLangAdapter(endpoint), nil
```

## CI Integration

Add to `.github/workflows/ci.yml`:

```yaml
- name: Multi-Backend Integration Tests
  run: |
    ./fluxibri up --non-interactive --quick
    ./scripts/tests/run_multibackend_integration.sh
  env:
    BACKEND_CONFIG_PATH: deploy/config/backends.yaml
```

## References

- **Architecture**: `../../archive/docs/Multi_Backend_Strategy_2025-12-19.md`
- **Backend Adapter Interface**: `pkg/worker/backend_adapter/interface.go`
- **Backend Selector**: `pkg/backendselector/selector.go`
- **vLLM Documentation**: https://docs.vllm.ai/
- **Research Papers**: FlashInfer (arXiv:2407.xxxxx), vLLM (arXiv:2309.06180)

## Troubleshooting

For issues, check:

1. **Test logs**: `logs/multibackend_integration_*.log`
2. **Backend logs**: `docker logs llama_server vllm_server`
3. **Stack status**: `./fluxibri status`
4. **Backend health**: `curl http://localhost:8081/health && curl http://localhost:8000/health`

For questions or bug reports, see `CONTRIBUTING.md`.
