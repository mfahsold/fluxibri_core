---
title: "LLM Inference Stack Guide"
summary: "Complete guide for llama.cpp distributed inference - production deployment"
updated: 2026-01-19
---

# LLM Inference Stack Guide

**Status: PRODUCTION** - Single-node inference stable. RPC distributed mode experimental.

**Current Model**: Qwen 0.5B (`qwen2-0.5b-instruct-q4_k_m.gguf`)

---

## Quick Start

```bash
# Deploy LLM stack
make deploy-llama-box

# Check status
kubectl get pods -n llama-box-system -o wide

# Test inference (NodePort)
curl -X POST http://192.168.1.16:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'

# Or via internal service
curl -X POST http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

---

## Architecture

The llama-box system supports two modes of operation:

### Single-Node Mode (Stable - Recommended for Production)

Each worker runs an independent llama-server instance with the full model loaded.

```
+------------------------------------------------------------------+
|                        llama-box-system                           |
+------------------------------------------------------------------+
|                                                                   |
|  +----------------------------+     +--------------------------+  |
|  |  llama-box-worker          |     |  NodePort Service        |  |
|  |  (DaemonSet)               |     |  (30080 -> 8080)         |  |
|  +----------------------------+     +--------------------------+  |
|  | - HTTP Server (8080)       |              |                    |
|  | - Full Model Loaded        |              v                    |
|  | - GPU/CPU Inference        |     +-----------------------+     |
|  | - ROCm/CUDA/CPU Support    |     | External Access       |     |
|  +----------------------------+     | 192.168.1.16:30080    |     |
|           ^                         +-----------------------+     |
|           |                                                       |
|  +--------+--------+---------+                                    |
|  | AMD64  | ARM64  | Jetson  |                                    |
|  | (CPU)  | (CPU)  | (CUDA)  |                                    |
|  +--------+--------+---------+                                    |
+------------------------------------------------------------------+
```

### RPC Distributed Mode (Experimental)

RPC coordinator distributes model layers across multiple RPC workers for larger models.

```
+------------------------------------------------------------------+
|                        llama-box-system (RPC)                     |
+------------------------------------------------------------------+
|                                                                   |
|  +----------------------------+     +--------------------------+  |
|  |  RPC Coordinator           |     |  NodePort Service        |  |
|  |  (Deployment)              |     |  (30080 -> 8080)         |  |
|  +----------------------------+     +--------------------------+  |
|  | - API Endpoint (8080)      |              |                    |
|  | - Model Layer Distribution |              v                    |
|  | - OpenAI-compatible API    |     +-----------------------+     |
|  | - Connects to RPC Workers  |     | External Access       |     |
|  +----------------------------+     | 192.168.1.16:30080    |     |
|           |                         +-----------------------+     |
|           | RPC (port 50052)                                      |
|           v                                                       |
|  +----------------------------+                                   |
|  |  RPC Workers (DaemonSet)   |                                   |
|  +----------------------------+                                   |
|  | - RPC Server (50052)       |                                   |
|  | - Layer Computation        |                                   |
|  | - Memory Sharing           |                                   |
|  +----------------------------+                                   |
|           ^                                                       |
|  +--------+--------+---------+                                    |
|  | Worker1| Worker2| Worker3 |                                    |
|  | (AMD64)| (AMD64)| (ARM64) |                                    |
|  +--------+--------+---------+                                    |
+------------------------------------------------------------------+
```

> **Warning**: RPC distributed mode is experimental. A patch is in progress to replace
> `GGML_ASSERT` crashes with graceful error handling for network failures. Use single-node
> mode for production workloads.

### API Endpoints

| Endpoint | URL | Description |
|----------|-----|-------------|
| NodePort (external) | `http://192.168.1.16:30080/v1` | Access from any cluster node |
| ClusterIP (internal) | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080` | In-cluster access |

### Components

| Component | Type | Image | Port |
|-----------|------|-------|------|
| llama-rpc-api | Service | - | 8080 (internal), 30080 (NodePort) |
| llama-box-worker | DaemonSet | llama-cpp:latest | 8080 |
| llama-rpc-coordinator | Deployment | llama-cpp:rpc | 8080 (RPC mode) |
| llama-rpc-worker | DaemonSet | llama-cpp:rpc | 50052 (RPC mode) |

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
# Set endpoint (NodePort - accessible from outside cluster)
export LLM_API="http://192.168.1.16:30080"

# Health check
curl $LLM_API/health

# List models
curl $LLM_API/v1/models

# Chat completion
curl -X POST $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen",
    "messages": [{"role": "user", "content": "Hello!"}],
    "max_tokens": 100
  }'

# Streaming
curl -X POST $LLM_API/v1/chat/completions \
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

# Connect via NodePort (external access)
client = OpenAI(
    base_url="http://192.168.1.16:30080/v1",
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

### Access Points

| Access Type | URL | Use Case |
|-------------|-----|----------|
| NodePort (external) | `http://192.168.1.16:30080` | External clients, development |
| NodePort (alternative) | `http://192.168.1.37:30080` | Any cluster node works |
| ClusterIP (internal) | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080` | In-cluster pods |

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

## Switching Between Modes

### Single-Node Mode (Default)

```bash
# Deploy single-node workers
kubectl apply -k deploy/k3s/llama-box/

# Verify workers are running
kubectl get pods -n llama-box-system -l app=llama-box
```

### RPC Distributed Mode (Experimental)

```bash
# Deploy RPC stack (coordinator + workers)
kubectl apply -k deploy/k3s/llama-box/rpc/

# Verify RPC coordinator is running
kubectl get pods -n llama-box-system -l component=rpc-coordinator

# Verify RPC workers are running
kubectl get pods -n llama-box-system -l component=rpc-worker
```

To switch back to single-node mode:

```bash
# Remove RPC deployment
kubectl delete -k deploy/k3s/llama-box/rpc/

# Deploy single-node
kubectl apply -k deploy/k3s/llama-box/
```

---

## Known Issues

### RPC Distributed Mode - Network Failure Crashes

**Problem:** When an RPC worker becomes unreachable due to network issues, the coordinator crashes with `GGML_ASSERT` assertion failures instead of handling the error gracefully.

**Impact:** RPC distributed mode is experimental and not recommended for production.

**Status:** A patch is being developed to replace `GGML_ASSERT` crashes with graceful error handling that returns proper error codes when RPC workers become unreachable.

**Workaround:** Use single-node mode for production workloads until the patch is complete.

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
- [RPC Testing Guide](../../deploy/k3s/llama-box/RPC-TESTING.md)
- [Cluster State](../../deploy/k3s/CLUSTER_STATE.md)
- [Build Infrastructure](../../images/llama-cpp/README.md)
- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Docs](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)

---

*Last updated: 2026-01-19*
