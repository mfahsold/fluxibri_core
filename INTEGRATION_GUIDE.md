---
title: "Real Inference Integration Guide"
summary: "Complete guide for connecting real Mistral-7B inference to Axera via HTTP streaming"
updated: 2025-10-28
---

# Real Inference Integration Guide

## Overview

This guide explains how to integrate real Mistral-7B inference into the Fluxibri test suite using HTTP-based streaming. The integration supports both mock (synthetic) and real (model-based) inference paths with automatic fallback.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│ Axera Test Suite (Go)                                       │
├─────────────────────────────────────────────────────────────┤
│  InferenceSession.ProcessBatch()                            │
│     ├─ Check: AXERA_INFERENCE_MODE environment variable     │
│     ├─ Path 1: REAL mode → RunInferenceHTTP (primary)       │
│     │           ├─ NewStreamingClient()                     │
│     │           ├─ Adaptive timeout (60s default)           │
│     │           ├─ Retry logic (3 attempts)                 │
│     │           └─ Error classification                     │
│     │                                                       │
│     └─ Path 2: MOCK mode → RunInference (fallback)          │
│               └─ Synthetic logits (ID=5 pattern)            │
├─────────────────────────────────────────────────────────────┤
│ HTTP Communication Layer                                     │
├─────────────────────────────────────────────────────────────┤
│  POST /api/infer                                            │
│  ├─ Request: {"tokens": [...], "seq_id": 0, ...}          │
│  └─ Response: {"logits": [...], "metadata": {...}}         │
├─────────────────────────────────────────────────────────────┤
│ Hybrid Server (Python)                                      │
├─────────────────────────────────────────────────────────────┤
│  cmd/axera_hybrid_server.py                                │
│  ├─ /health - Server health check                          │
│  ├─ /api/infer - RAW LOGITS endpoint (real inference)      │
│  ├─ /api/generate - Text generation                        │
│  └─ /api/chat - Chat interface                             │
├─────────────────────────────────────────────────────────────┤
│ Inference Backend                                           │
├─────────────────────────────────────────────────────────────┤
│  llama-cpp-python (CPU or GPU accelerated)                 │
│  └─ Mistral-7B-Q4_K_M.gguf model                          │
└─────────────────────────────────────────────────────────────┘
```

## Setup

### Prerequisites

1. **Go 1.23+** - For building and running tests
2. **Python 3.10+** - For the hybrid inference server
3. **llama-cpp-python** - For model loading and inference
4. **Mistral-7B Model** - 4.1GB GGUF file (Q4_K_M quantization)

### Installation

#### 1. Install llama-cpp-python

```bash
# CPU-only version (recommended for development)
pip install llama-cpp-python

# With GPU acceleration (optional - requires CUDA toolkit)
pip install llama-cpp-python[server]
```

#### 2. Download Mistral-7B Model

```bash
# Create models directory
mkdir -p ~/fluxibri_models

# Download from Hugging Face (requires ~4.1GB storage)
huggingface-cli download \
  TheBloke/Mistral-7B-Instruct-v0.1-GGUF \
  mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --local-dir ~/fluxibri_models
```

**Note**: If download fails with 401 Unauthorized:
```bash
huggingface-cli login
# Then paste your token and retry
```

#### 3. Build Axera Backend

```bash
cd /home/codeai/fluxibri_core

# Build (auto-detects CPU/GPU capability)
./scripts/quickstart.sh

# Or manual build with CGO flags
go build -v -o /tmp/axera_backend ./cmd/axera_backend
```

## Running Real Inference

### Option 1: Start Server + Run Tests (Recommended)

```bash
# Terminal 1: Start the hybrid server
cd /home/codeai/fluxibri_core
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --port 8000 \
  --threads 4

# Expected output:
# ✓ Model loaded successfully
# [INFO] Server listening on http://0.0.0.0:8000
```

### Option 2: Run Tests with Real Inference

In a **separate terminal**:

```bash
# Set inference mode and server URL
export AXERA_INFERENCE_MODE=REAL
export AXERA_SERVER_URL=http://127.0.0.1:8000

# Run inference tests
cd /home/codeai/fluxibri_core
go test -v -run TestInference ./pkg/axera -timeout 5m

# Expected output:
# ✓ Real tokens (NOT ID=5)
# ✓ Performance: ~0.3-0.5 tok/sec
# ✓ All logits within expected range
```

### Option 3: Run Full Test Suite (Mock + Real)

```bash
# Run with automatic mode selection:
./scripts/test_axera_inference.sh

# Output shows:
# [MOCK] Test 1: Inference (Mock Mode) - PASS
# [REAL] Test 2: Inference (Real Mode) - PASS (if server available)
# [PERF] Mock: 1.90 tok/sec | Real: 0.35 tok/sec
```

## Environment Variables

### Inference Mode Selection

| Variable               | Value           | Behavior                                  |
| ---------------------- | --------------- | ----------------------------------------- |
| `AXERA_INFERENCE_MODE` | `MOCK`          | Always use synthetic logits               |
| `AXERA_INFERENCE_MODE` | `REAL`          | Real inference only (fail if unavailable) |
| `AXERA_INFERENCE_MODE` | `AUTO` or unset | Try real, fallback to mock (default)      |

### Server Configuration

| Variable                | Default                 | Purpose                                         |
| ----------------------- | ----------------------- | ----------------------------------------------- |
| `AXERA_SERVER_URL`      | `http://127.0.0.1:8000` | Hybrid server endpoint                          |
| `AXERA_REQUEST_TIMEOUT` | `60s`                   | HTTP request timeout (adaptive per token count) |
| `AXERA_MAX_RETRIES`     | `3`                     | Exponential backoff retry attempts              |

### Python Server Options

```bash
python3 cmd/axera_hybrid_server.py --help

Options:
  --model PATH          Path to GGUF model file (required)
  --port PORT          Server port (default: 8000)
  --threads NUM        CPU threads for inference (default: 4)
  --ctx-size NUM       Context window size (default: 2048)
  --host HOST          Bind address (default: 0.0.0.0)
  --gpu-layers NUM     GPU layers if available (default: 0 = CPU only)
```

## Response Formats

### /api/infer - RAW LOGITS Format

**Request:**
```json
{
  "tokens": [1, 2, 3],
  "seq_id": 0,
  "start_pos": 0,
  "vocab_size": 32000
}
```

**Response (Success):**
```json
{
  "logits": [-5.0, -4.8, ..., 2.5],  // 32000 logits (one per vocab token)
  "metadata": {
    "seq_id": 0,
    "start_pos": 0,
    "num_tokens": 3,
    "vocab_size": 32000,
    "timestamp": "2025-10-27T14:30:45.123Z"
  }
}
```

**Response (Error):**
```json
{
  "error": "Model not loaded",
  "logits": [],
  "metadata": {}
}
```

### /health - Server Status

**Request:** `GET /health`

**Response:**
```json
{
  "status": "healthy",
  "model_loaded": true,
  "model_type": "cpu_inference_bridge",
  "generations": 42,
  "tokens_generated": 2105,
  "timestamp": "2025-10-27T14:30:45.123Z"
}
```

## Error Handling

### Transient Errors (Retryable)

The client automatically retries with exponential backoff for:
- Connection timeouts
- HTTP 502, 503, 504 errors
- Server temporarily unavailable
- Network timeouts

**Backoff Strategy:**
```
Attempt 1: Immediate
Attempt 2: 100ms
Attempt 3: 200ms
Attempt 4+: 5s (capped)
```

### Fatal Errors (No Retry)

These errors fail immediately:
- HTTP 400 - Bad request (malformed input)
- HTTP 401 - Unauthorized
- HTTP 404 - Endpoint not found
- Invalid response format (non-JSON)
- Corrupted logits (NaN or Inf values)

### Fallback Strategy

In `AUTO` mode (default):
1. Try real inference via HTTP
2. If transient error: Retry up to 3 times
3. If fatal error OR retries exhausted: Log warning, use mock
4. In `REAL` mode: Fail immediately without fallback
5. In `MOCK` mode: Skip real inference entirely

## Performance Tuning

### Latency Optimization

**Reduce per-token latency:**
```bash
# Increase CPU threads (up to nproc)
python3 cmd/axera_hybrid_server.py --threads 8 --model ...

# Use fewer layers (if GPU available)
python3 cmd/axera_hybrid_server.py --gpu-layers 20 --model ...
```

**Reduce timeout (if reliable network):**
```bash
export AXERA_REQUEST_TIMEOUT=30s
```

### Throughput Optimization

**Batch multiple requests** (future enhancement):
- Currently processes tokens individually
- Future: Support batch inference for multiple sequences

**Use GPU acceleration** (if available):
```bash
# Check for CUDA
python3 -c "import torch; print(torch.cuda.is_available())"

# Enable GPU layers
python3 cmd/axera_hybrid_server.py --gpu-layers 40 --model ...
```

### Memory Usage

**Reduce context window** (if memory constrained):
```bash
python3 cmd/axera_hybrid_server.py --ctx-size 1024 --model ...
```

**Trade-offs:**
- Smaller context = faster inference + lower memory
- Larger context = longer sequences supported

## Monitoring

### Server Logs

```bash
# Watch server output for errors
tail -f logs/hybrid_server.log

# Look for warnings like:
# ⚠️ Real inference unavailable, falling back to mock: ...
```

### Test Logs

```bash
# View test execution details
cat logs/test_inference.log

# Timing information per test
grep "tok/sec\|latency\|Performance" logs/test_inference.log
```

### Debug Mode

```bash
# Enable debug logging (in Python server)
export LOG_LEVEL=DEBUG
python3 cmd/axera_hybrid_server.py --model ... 2>&1 | grep -i debug

# Enable verbose Go testing
go test -v -run TestInference ./pkg/axera -args -logtostderr -v 10
```

## Verification Checklist

After integration, verify:

- [ ] Server starts without errors
- [ ] Health check responds: `curl http://127.0.0.1:8000/health`
- [ ] Model loads (check file size and permissions)
- [ ] First inference completes (may be slow - model compilation)
- [ ] Tokens are NOT ID=5 (verify real inference working)
- [ ] Fallback works when server stopped
- [ ] Performance within expected range (0.3-0.5 tok/sec typical)
- [ ] Tests pass in both MOCK and REAL modes

## Troubleshooting

### Model fails to load

**Symptom:** `Model not loaded` error from server

**Solution:**
1. Verify file exists and is readable: `ls -lh ~/fluxibri_models/mistral*.gguf`
2. Check llama-cpp-python installed: `python3 -c "from llama_cpp import Llama; print('OK')"`
3. Try explicit path: `--model /home/codeai/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf`

### Connection refused

**Symptom:** `connection refused: http://127.0.0.1:8000`

**Solution:**
1. Check server is running: `ps aux | grep hybrid_server`
2. Verify port: `lsof -i :8000`
3. Try different port: `--port 8001` (then `export AXERA_SERVER_URL=http://127.0.0.1:8001`)

### Timeout errors

**Symptom:** `context deadline exceeded` or `i/o timeout`

**Solution:**
1. Increase timeout: `export AXERA_REQUEST_TIMEOUT=120s`
2. Reduce context size: `--ctx-size 1024`
3. Increase threads: `--threads 8`

### Tokens are ID=5

**Symptom:** All generated tokens have ID=5

**Solution:**
- This is **normal for MOCK mode** - indicates fallback is active
- To use real inference: Start server and set `export AXERA_INFERENCE_MODE=REAL`
- Check server logs: `curl http://127.0.0.1:8000/health`

## Next Steps

1. **Baseline Performance**: Run benchmarks to establish real vs mock performance
2. **Load Testing**: Test with multiple concurrent inference requests
3. **Production Deployment**: Setup systemd service or Docker container
4. **GPU Acceleration**: Evaluate CUDA/OpenCL backends for your hardware
5. **Model Updates**: Plan for upgrading to newer Mistral versions

## References

- [llama-cpp-python Docs](https://llama-cpp-python.readthedocs.io/)
- [Mistral Models](https://www.mistral.ai/)
- [GGUF Format](https://github.com/ggerganov/ggml/blob/master/docs/gguf.md)
- [Server-Sent Events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events)
