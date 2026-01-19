---
title: "LLM Inference Stack Guide"
summary: "Complete guide for llama.cpp distributed inference - production deployment"
updated: 2026-01-19
---

# LLM Inference Stack Guide

**Status: PRODUCTION** - llama.cpp distributed inference with 7/8 worker nodes operational.

---

## Quick Start

```bash
# Deploy LLM stack
make deploy-llama-box

# Check status
kubectl get pods -n llama-box-system -o wide

# Test inference
curl -X POST http://192.168.1.16:50051/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

---

## Architecture

```
+------------------------------------------------------------------+
|                        llama-box-system                           |
+------------------------------------------------------------------+
|                                                                   |
|  +------------------------+      +----------------------------+   |
|  |  llama-box-server      |      |  llama-box-worker          |   |
|  |  (Deployment)          |      |  (DaemonSet)               |   |
+------------------------------------------------------------------+
|  | - API Endpoint (8080)  |      | - HTTP Server (50051)      |   |
|  | - Model Management     |      | - Model Loading (HF)       |   |
|  | - Request Routing      |      | - GPU/CPU Inference        |   |
|  | - OpenAI-compatible API|      | - ROCm/CUDA/CPU Support    |   |
|  +------------------------+      +----------------------------+   |
|           |                               ^                       |
|           v                               |                       |
|    +-------------+              +---------+---------+---------+   |
|    |  Ingress    |              | AMD64   | ARM64   | Jetson  |   |
|    | (Traefik)   |              | (CPU)   | (CPU)   | (CUDA)  |   |
|    +-------------+              +---------+---------+---------+   |
|                                                                   |
+------------------------------------------------------------------+
```

### Components

| Component | Type | Image | Port |
|-----------|------|-------|------|
| llama-box-server | Deployment | llama-cpp:latest | 8080 |
| llama-box-worker | DaemonSet | llama-cpp:latest | 50051 |

### Worker Nodes

| Node | Architecture | Speed | Status |
|------|--------------|-------|--------|
| codeai-fluxibriserver | AMD64 | ~108 tok/s | Running |
| codeai-worker-amd64 | AMD64 | ~108 tok/s | Running |
| codeai-esprimo-q958 | AMD64 | ~100 tok/s | Running |
| codeai | AMD64 | ~100 tok/s | Running |
| codeaijetson-desktop | ARM64 | ~37 tok/s | Running |
| raspillm8850 | ARM64 | ~30 tok/s | Running |

---

## API Usage

### REST API (curl)

```bash
# Health check
curl http://<worker-ip>:50051/health

# List models
curl http://<worker-ip>:50051/v1/models

# Chat completion
curl -X POST http://<worker-ip>:50051/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [{"role": "user", "content": "Hello!"}],
    "max_tokens": 100
  }'

# Streaming
curl -X POST http://<worker-ip>:50051/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [{"role": "user", "content": "Tell me a story"}],
    "stream": true
  }'
```

### Python SDK

```python
from openai import OpenAI

# Connect to any worker node
client = OpenAI(
    base_url="http://192.168.1.16:50051/v1",
    api_key="not-needed"
)

# Chat completion
response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Hello!"}],
    max_tokens=100
)
print(response.choices[0].message.content)

# Streaming
stream = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Tell me a story"}],
    stream=True
)
for chunk in stream:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
```

### Worker IPs

| Node | IP | Port |
|------|-----|------|
| codeai-fluxibriserver | 192.168.1.16 | 50051 |
| codeai-worker-amd64 | 192.168.1.37 | 50051 |
| codeaijetson-desktop | 192.168.1.15 | 50051 |
| raspillm8850 | 192.168.1.12 | 50051 |
| codeai | 192.168.1.240 | 50051 |
| codeai-esprimo-q958 | 192.168.1.157 | 50051 |

---

## Deployment

### Deploy Stack

```bash
# Deploy with make
make deploy-llama-box

# Or with kubectl
kubectl apply -k deploy/k3s/llama-box/

# Check status
kubectl get pods -n llama-box-system -o wide
```

### Configuration Files

| File | Purpose |
|------|---------|
| `namespace.yaml` | Namespace definition |
| `server.yaml` | API server deployment |
| `worker.yaml` | Worker DaemonSet |
| `services.yaml` | Service definitions |
| `ingress.yaml` | External access |
| `kustomization.yaml` | Kustomize config |

### Patches (Optional)

| Patch | Purpose |
|-------|---------|
| `patches/amd-rocm-worker.yaml` | AMD GPU optimization |
| `patches/nvidia-jetson-worker.yaml` | Jetson CUDA |
| `patches/common-tolerations.yaml` | Node tolerations |

---

## Building Images

### Multi-Arch Build

```bash
cd images/llama-cpp

# Build CPU image (amd64 + arm64)
./build.sh cpu

# Build AMD ROCm (amd64 only)
./build.sh rocm

# Build NVIDIA Jetson (arm64 only)
./build.sh cuda-jetson

# Build all
./build.sh all
```

### Registry

- **Address:** `10.43.173.243:5000`
- **Images:**
  - `llama-cpp:latest` - Multi-arch CPU
  - `llama-cpp:rocm` - AMD ROCm
  - `llama-cpp:cuda-jetson` - NVIDIA Jetson

---

## Troubleshooting

### Worker not starting

```bash
kubectl get pods -n llama-box-system -o wide
kubectl describe pod -n llama-box-system <pod-name>
kubectl logs -n llama-box-system <pod-name>
```

### Model download issues

```bash
# Check CURL support
kubectl exec -n llama-box-system <pod> -- /app/llama-server --help | grep -i curl

# Check HuggingFace access
kubectl exec -n llama-box-system <pod> -- curl -I https://huggingface.co
```

### API not responding

```bash
# Port-forward for testing
kubectl port-forward -n llama-box-system svc/llama-box-api 8080:8080

# Test locally
curl http://localhost:8080/health
```

---

## Known Issues

### Qualcomm Snapdragon X Elite

**Problem:** Assertion error during GGUF model loading
```
/build/llama.cpp/ggml/src/gguf.cpp:132: GGML_ASSERT(!key.empty()) failed
```

**Status:** Investigating upstream fix. The Snapdragon X Elite uses custom Qualcomm Oryon CPU cores that may trigger edge cases.

### Offline Nodes

**pi-worker-1:** Hardware issue (not llama.cpp related)

---

## Resources

- [Migration Documentation](../../deploy/k3s/llama-box/MIGRATION.md)
- [Cluster State](../../deploy/k3s/CLUSTER_STATE.md)
- [Build Infrastructure](../../images/llama-cpp/README.md)
- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Docs](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)

---

*Last updated: 2026-01-19*
