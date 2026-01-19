# Migration from EXO to llama.cpp (llama-box)

## Summary

This document describes the strategic migration of the Fluxibri project from **EXO** (exolabs/exo) to **llama.cpp** for distributed LLM inference. The migration was completed in January 2026.

**Current Status: PRODUCTION** - 7 of 8 worker nodes operational with custom multi-arch images.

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

### 2.1 llama.cpp Server + Worker Architecture

The architecture uses llama.cpp with distributed inference via standalone servers:

```
+------------------------------------------------------------------+
|                        llama-box-system                           |
+------------------------------------------------------------------+
|                                                                   |
|  +------------------------+      +----------------------------+   |
|  |  llama-box-server      |      |  llama-box-worker          |   |
|  |  (Deployment)          |      |  (DaemonSet)               |   |
|  +------------------------+      +----------------------------+   |
|  | - API Endpoint (8080)  |      | - HTTP Server (50051)      |   |
|  | - Model Management     |      | - Model Loading            |   |
|  | - Request Routing      |      | - GPU/CPU Inference        |   |
|  | - OpenAI-compatible API|      | - ROCm/CUDA/CPU Support    |   |
|  +------------------------+      +----------------------------+   |
|           |                               ^                       |
|           v                               |                       |
|    +-------------+              +---------+---------+             |
|    |  Ingress    |              | Node 1  | Node 2  | ...         |
|    | (Traefik)   |              | (AMD64) | (ARM64) |             |
|    +-------------+              +---------+---------+             |
|                                                                   |
+------------------------------------------------------------------+
```

### 2.2 Components

#### Server (Deployment)
- **Replicas:** 1 (scalable)
- **Image:** `10.43.173.243:5000/llama-cpp:latest` (custom multi-arch)
- **Port:** 8080 (HTTP API)
- **Function:** Central coordinator, receives API requests

#### Worker (DaemonSet)
- **Replicas:** One per node
- **Image:** `10.43.173.243:5000/llama-cpp:latest` (multi-arch: amd64 + arm64)
- **Port:** 50051 (HTTP API)
- **Function:** Runs inference, downloads models from HuggingFace
- **Host Network:** Enabled for direct access

### 2.3 Custom Multi-Arch Images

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

### 4.1 Direct Worker Access

Each worker runs an independent llama-server with OpenAI-compatible API:

```bash
# Health check
curl http://<worker-ip>:50051/health

# List models
curl http://<worker-ip>:50051/v1/models

# Chat completion
curl -X POST http://<worker-ip>:50051/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

### 4.2 Python SDK

```python
from openai import OpenAI

# Connect to any worker
client = OpenAI(
    base_url="http://192.168.1.16:50051/v1",
    api_key="not-needed"
)

response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(response.choices[0].message.content)
```

### 4.3 Worker IPs

| Node | IP | Port |
|------|-----|------|
| codeai-fluxibriserver | 192.168.1.16 | 50051 |
| codeai-worker-amd64 | 192.168.1.37 | 50051 |
| codeaijetson-desktop | 192.168.1.15 | 50051 |
| raspillm8850 | 192.168.1.12 | 50051 |
| codeai | 192.168.1.240 | 50051 |
| codeai-esprimo-q958 | 192.168.1.157 | 50051 |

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

- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Docs](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)
- [Build Infrastructure](../../images/llama-cpp/README.md)
- [LLM Inference Stack Guide](../../docs/3_reference/LLM_Inference_Stack_Guide.md)

---

*Documentation created: 2026-01-19*
*Last updated: 2026-01-19*
*Status: Production (7/8 nodes)*
