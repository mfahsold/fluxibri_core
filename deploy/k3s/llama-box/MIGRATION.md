# Migration from EXO to llama.cpp (llama-box)

## Summary

This document describes the strategic migration of the Fluxibri project from **EXO** (exolabs/exo) to **llama.cpp** for distributed LLM inference. The migration was completed in January 2026.

**Current Status: PRODUCTION** - Single-node inference stable. RPC distributed mode experimental.

**Current Model**: Qwen 0.5B (`qwen2-0.5b-instruct-q4_k_m.gguf`)

**API Endpoints**:
- External (NodePort): `http://192.168.1.16:30080/v1`
- Internal (ClusterIP): `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080`

---

## 1. Why the Migration Was Necessary

### 1.1 EXO v0.3.0: MLX-Only Restriction

**Critical Discovery:** EXO v0.3.0 is exclusively focused on **MLX** (Apple Metal) and only supports **Apple Silicon** hardware.

| EXO Version | Backend | Hardware Support |
|-------------|---------|------------------|
| < v0.3.0 | tinygrad | AMD, NVIDIA, CPU (theoretical) |
| **v0.3.0+** | **MLX-only** | **Apple Silicon only (M1/M2/M3)** |

The original goal of the Fluxibri project was **tinygrad-based distributed inference** across heterogeneous hardware. With the switch to MLX-only, EXO is **no longer usable** for our use case.

### 1.2 Fluxibri Cluster Hardware

Our cluster consists of heterogeneous hardware that does **not** include Apple Silicon:

| Node | Architecture | GPU/Accelerator | Status |
|------|--------------|-----------------|--------|
| codeai-fluxibriserver | x86_64 | AMD RX 7900 XTX (ROCm) | Running |
| codeai-worker-amd64 | x86_64 | CPU-only | Running |
| codeai | x86_64 | CPU-only | Running |
| codeai-esprimo-q958 | x86_64 | CPU-only | Running |
| codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin | Running |
| raspillm8850 | ARM64 | Raspberry Pi 5 (CPU) | Running |
| pi-worker-1 | ARM64 | Raspberry Pi 5 (CPU) | NotReady (offline) |
| codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite | Known Issue |

**Conclusion:** 0 of 8 nodes are MLX-compatible. EXO is unusable for our cluster.

---

## 2. Architecture

The llama-box system supports two operational modes:

### 2.1 Single-Node Mode (Stable - Recommended for Production)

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

### 2.2 RPC Distributed Mode (Experimental)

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

### 2.3 Components

#### Single-Node Mode
| Component | Type | Image | Port |
|-----------|------|-------|------|
| llama-rpc-api | Service | - | 8080 (internal), 30080 (NodePort) |
| llama-box-worker | DaemonSet | llama-cpp:latest | 8080 |

#### RPC Distributed Mode
| Component | Type | Image | Port |
|-----------|------|-------|------|
| llama-rpc-api | Service | - | 8080 (internal), 30080 (NodePort) |
| llama-rpc-coordinator | Deployment | llama-cpp:rpc | 8080 |
| llama-rpc-worker | DaemonSet | llama-cpp:rpc | 50052 |

### 2.4 Switching Between Modes

**Deploy Single-Node Mode (Default)**:
```bash
kubectl apply -k deploy/k3s/llama-box/
```

**Deploy RPC Distributed Mode**:
```bash
kubectl apply -k deploy/k3s/llama-box/rpc/
```

**Switch from RPC to Single-Node**:
```bash
kubectl delete -k deploy/k3s/llama-box/rpc/
kubectl apply -k deploy/k3s/llama-box/
```

### 2.5 Custom Multi-Arch Images

We build custom llama.cpp images to fix upstream ARM64 issues:

```bash
# Build multi-arch images (AMD64 + ARM64)
cd images/llama-cpp
./build.sh cpu        # CPU build (amd64 + arm64)
./build.sh rocm       # AMD ROCm (amd64 only)
./build.sh cuda-jetson # NVIDIA Jetson (arm64 only)
```

**Image Features:**
- CURL enabled for HuggingFace model downloads
- Shared libraries included (libllama.so, libggml.so)
- Multi-arch manifest (amd64 + arm64)

---

## 3. Current Status (January 2026)

### 3.1 Working Nodes

| Node | Architecture | Inference Speed | Status |
|------|--------------|-----------------|--------|
| codeai-fluxibriserver | AMD64 | ~108 tok/s | Running |
| codeai-worker-amd64 | AMD64 | ~108 tok/s | Running |
| codeai-esprimo-q958 | AMD64 | ~100 tok/s | Running |
| codeai | AMD64 | ~100 tok/s | Running |
| codeaijetson-desktop | ARM64 | ~37 tok/s | Running |
| raspillm8850 | ARM64 | ~30 tok/s | Running |

### 3.2 Known Issues

#### RPC Distributed Mode - Network Failure Crashes

**Problem:** When an RPC worker becomes unreachable due to network issues, the coordinator crashes with `GGML_ASSERT` assertion failures instead of handling the error gracefully.

**Impact:** RPC distributed mode is experimental and not recommended for production.

**Status:** A patch is being developed to replace `GGML_ASSERT` crashes with graceful error handling that returns proper error codes when RPC workers become unreachable.

**Workaround:** Use single-node mode for production workloads until the patch is complete.

#### Qualcomm Snapdragon X Elite (ThinkPad T14s Gen 6)

**Problem:** Assertion error during model loading
```
/build/llama.cpp/ggml/src/gguf.cpp:132: GGML_ASSERT(!key.empty()) failed
```

**Cause:** Architecture-specific issue with Qualcomm Oryon CPU cores. The Snapdragon X Elite uses custom ARM cores that may trigger edge cases in llama.cpp GGUF parsing.

**Status:** Investigating upstream fix

#### Raspberry Pi (pi-worker-1)

**Status:** Node offline (hardware issue, not llama.cpp related)

---

## 4. API Usage

### 4.1 API Endpoints

| Access Type | URL | Use Case |
|-------------|-----|----------|
| NodePort (external) | `http://192.168.1.16:30080` | External clients, development |
| NodePort (alternative) | `http://192.168.1.37:30080` | Any cluster node works |
| ClusterIP (internal) | `http://llama-rpc-api.llama-box-system.svc.cluster.local:8080` | In-cluster pods |

### 4.2 REST API Examples

```bash
# Set endpoint
export LLM_API="http://192.168.1.16:30080"

# Health check
curl $LLM_API/health

# List models
curl $LLM_API/v1/models

# Chat completion
curl -X POST $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

### 4.3 Python SDK

```python
from openai import OpenAI

# Connect via NodePort
client = OpenAI(
    base_url="http://192.168.1.16:30080/v1",
    api_key="not-needed"
)

response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(response.choices[0].message.content)
```

---

## 5. Build Infrastructure

### 5.1 Multi-Arch Build Setup

The build system uses Docker Buildx with a remote AMD64 worker:

```
+-------------------+     +-------------------+
|  Local (ARM64)    |     | Remote (AMD64)    |
|  ThinkPad/Jetson  |     | codeai-worker     |
+-------------------+     +-------------------+
         |                         |
         +----+  Buildx Builder +--+
              |  "fluxibri"     |
              +-----------------+
                      |
              +-------v-------+
              | Multi-Arch    |
              | Image Push    |
              +-------+-------+
                      |
              +-------v-------+
              | Registry      |
              | 10.43.173.243 |
              +---------------+
```

### 5.2 Build Files

| File | Description |
|------|-------------|
| `images/llama-cpp/Dockerfile` | CPU build (amd64 + arm64) |
| `images/llama-cpp/Dockerfile.rocm` | AMD ROCm (amd64 only) |
| `images/llama-cpp/Dockerfile.cuda` | NVIDIA Jetson (arm64 only) |
| `images/llama-cpp/build.sh` | Build script with Buildx Bake |
| `images/llama-cpp/build.hcl` | Buildx Bake configuration |
| `images/llama-cpp/buildkitd.toml` | Insecure registry config |

### 5.3 Registry

- **Address:** `10.43.173.243:5000` (ClusterIP) or `<node-ip>:30500` (NodePort)
- **Protocol:** HTTP (insecure)
- **Images:**
  - `llama-cpp:latest` - Multi-arch CPU
  - `llama-cpp:rocm` - AMD ROCm
  - `llama-cpp:cuda-jetson` - NVIDIA Jetson

---

## 6. Deployment Files

| File | Description |
|------|-------------|
| `namespace.yaml` | Namespace `llama-box-system` |
| `server.yaml` | Server Deployment (API coordinator) |
| `worker.yaml` | Worker DaemonSet (inference nodes) |
| `services.yaml` | ClusterIP and NodePort services |
| `ingress.yaml` | Traefik Ingress for external access |
| `kustomization.yaml` | Kustomize configuration |
| `patches/amd-rocm-worker.yaml` | AMD ROCm GPU optimization |
| `patches/nvidia-jetson-worker.yaml` | NVIDIA Jetson CUDA |
| `patches/common-tolerations.yaml` | Common tolerations |

---

## 7. Feature Comparison: EXO vs llama.cpp

| Feature | EXO v0.3.0+ | llama.cpp |
|---------|-------------|-----------|
| AMD ROCm Support | No | Native HIP |
| NVIDIA CUDA | No | Native |
| ARM64 Support | No | Yes (custom build) |
| x86_64 CPU | No | AVX2/AVX-512 |
| Distributed Inference | P2P (unstable) | RPC/HTTP (stable) |
| Production Ready | No | Yes |
| OpenAI API | Yes | Yes |
| Model Downloads | Manual | HuggingFace direct |

---

## 8. Troubleshooting

### Worker not starting

```bash
# Check pod status
kubectl get pods -n llama-box-system -o wide

# Check logs
kubectl logs -n llama-box-system <pod-name>

# Check events
kubectl describe pod -n llama-box-system <pod-name>
```

### Model download failing

```bash
# Verify CURL is enabled in image
kubectl exec -n llama-box-system <pod-name> -- /app/llama-server --help | grep curl

# Check HuggingFace connectivity
kubectl exec -n llama-box-system <pod-name> -- curl -I https://huggingface.co
```

### Image pull errors

```bash
# Check registry is accessible
curl http://10.43.173.243:5000/v2/_catalog

# Check image exists
curl http://10.43.173.243:5000/v2/llama-cpp/tags/list
```

---

## 9. Quick Links

- [RPC Testing Guide](./RPC-TESTING.md) - Testing distributed inference with RPC
- [LLM Inference Stack Guide](../../docs/3_reference/LLM_Inference_Stack_Guide.md) - Full documentation
- [Build Infrastructure](../../images/llama-cpp/README.md) - Container image builds
- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Docs](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)

---

*Documentation created: 2026-01-19*
*Last updated: 2026-01-19*
*Status: Single-node inference stable. RPC distributed experimental.*
