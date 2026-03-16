# Migration from EXO to llama.cpp (llama-box)

## Summary

This document describes the strategic migration of the Fluxibri project from **EXO** (exolabs/exo) to **llama.cpp** for distributed LLM inference. The migration was completed in January 2026.

**Current Status: PRODUCTION** - Single-node and RPC distributed modes stable with tiered service architecture.

> Runtime policy update (2026-03-16): llama.cpp remains the active baseline runtime for eco/perf and heavy fallback. For Cognee `cognify` tool-calling workloads, a dedicated SGLang migration track is in progress due to structured tool-call schema incompatibility observed on llama.cpp for this workload class. See `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md` for the canonical decision and rollout plan.

**Model Fleet Architecture**:

| Service/Model | Tier | Mode | Notes |
| ------------- | ---- | ---- | ----- |
| **`litellm`** | **Unified Proxy** | Router | **Entry point for all apps (Port 4000)** |
| `fluxibri-big` | Distributed | RPC | Qwen 2.5 32B (High Reasoning) |
| `fluxibri-model` | Default | RPC | Standard Routing (backward compat) |
| `fluxibri-small` | Performance | Single-Node | 2B-VL Vision Model (GPU) |
| `fluxibri-micro` | Eco | Single-Node | 0.5B energiesparendes Modell (CPU) |

**Legacy Support**: `llama-box-api` (Service) remains as a default pointer to the Distributed tier for backward compatibility.

**Unified API Entry Point**:
The cluster now uses **LiteLLM** (Port 4000) as the primary entry point. It simplifies model selection and provides a unified endpoint for all clients (Open WebUI, n8n, etc.).

**API Endpoints**:

- **LiteLLM (Recommended)**: `http://litellm.llama-box-system.svc.cluster.local:4000/v1`
- Internal (ClusterIP): Service DNS per tier
- External via Ingress or NodePort

## Performance Tuning

For detailed configuration of the inference tiers (including the optimum settings for the Distributed 32B tier found in February 2026), please refer to the **[LLM Performance Tuning Guide](../../docs/3_reference/LLM_Performance_Tuning.md)**.

---

## 1. Why the Migration Was Necessary

### 1.1 EXO v0.3.0: MLX-Only Restriction

**Critical Discovery:** EXO v0.3.0 is exclusively focused on **MLX** (Apple Metal) and only supports **Apple Silicon** hardware.

| EXO Version | Backend | Hardware Support |
| ----------- | ------- | ---------------- |
| < v0.3.0 | tinygrad | AMD, NVIDIA, CPU (theoretical) |
| **v0.3.0+** | **MLX-only** | **Apple Silicon only (M1/M2/M3)** |

The original goal of the Fluxibri project was **tinygrad-based distributed inference** across heterogeneous hardware. With the switch to MLX-only, EXO is **no longer usable** for our use case.

### 1.2 Fluxibri Cluster Hardware

Our cluster consists of heterogeneous hardware that does **not** include Apple Silicon:

| Node | Architecture | GPU/Accelerator | Status |
| ---- | ------------ | --------------- | ------ |
| gpu-worker-amd | x86_64 | AMD RX 7900 XTX (ROCm) | Running |
| worker-amd64 | x86_64 | CPU-only | Running |
| cpu-worker | x86_64 | CPU-only | Running |
| cpu-worker-1 | x86_64 | CPU-only | Running |
| jetson-worker | ARM64 | NVIDIA Jetson Orin | Running |
| control-plane | ARM64 | Raspberry Pi 5 (CPU) | Running |
| pi-worker-1 | ARM64 | Raspberry Pi 5 (CPU) | NotReady (offline) |
| laptop-worker | ARM64 | Snapdragon X Elite | ~45 tok/s (Fixed) |

**Conclusion:** 0 of 8 nodes are MLX-compatible. EXO is unusable for our cluster.

---

## 2. Architecture

The llama-box system supports two operational modes:

### 2.1 Single-Node Mode (Stable - Recommended for Production)

Each worker runs an independent llama-server instance with the full model loaded.

```text
+------------------------------------------------------------------+
|                        llama-box-system                           |
+------------------------------------------------------------------+
|                                                                   |
|  +----------------------------+     +--------------------------+  |
|  |  llama-box-worker          |     |  NodePort Service        |  |
|  |  (DaemonSet)               |     |  (<node-port> -> 8080)   |  |
|  +----------------------------+     +--------------------------+  |
|  | - HTTP Server (8080)       |              |                    |
|  | - Full Model Loaded        |              v                    |
|  | - GPU/CPU Inference        |     +-----------------------+     |
|  | - ROCm/CUDA/CPU Support    |     | External Access       |     |
|  +----------------------------+     | <node-ip>:<node-port> |     |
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

```text
+------------------------------------------------------------------+
|                        llama-box-system (RPC)                     |
+------------------------------------------------------------------+
|                                                                   |
|  +----------------------------+     +--------------------------+  |
|  |  RPC Coordinator           |     |  NodePort Service        |  |
|  |  (Deployment)              |     |  (<node-port> -> 8080)   |  |
|  +----------------------------+     +--------------------------+  |
|  | - API Endpoint (8080)      |              |                    |
|  | - Model Layer Distribution |              v                    |
|  | - OpenAI-compatible API    |     +-----------------------+     |
|  | - Connects to RPC Workers  |     | External Access       |     |
|  +----------------------------+     | <node-ip>:<node-port> |     |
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

> **Note**: RPC distributed mode is now stable with patched images (`rpc-patched-v4`).
> The patches replace `GGML_ASSERT` crashes with graceful error handling and add
> cross-endpoint buffer validation for multi-worker setups. See stress test results below.

### 2.3 Components

#### Single-Node Mode

| Component | Type | Image | Port |
| --------- | ---- | ----- | ---- |
| llama-rpc-api | Service | - | 8080 (internal), NODE_PORT (NodePort) |
| llama-box-worker | DaemonSet | llama-cpp:latest | 8080 |

#### RPC Distributed Mode

| Component | Type | Image | Port |
| --------- | ---- | ----- | ---- |
| llama-rpc-api | Service | - | 8080 (internal), NODE_PORT (NodePort) |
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

**Preferred (Makefile)**:

```bash
make -C deploy/k3s deploy-llama-box-rpc
make -C deploy/k3s switch-llama-box-single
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
| ---- | ------------ | --------------- | ------ |
| gpu-worker-amd | AMD64 | ~108 tok/s | Running |
| worker-amd64 | AMD64 | ~108 tok/s | Running |
| cpu-worker-1 | AMD64 | ~100 tok/s | Running |
| cpu-worker | AMD64 | ~100 tok/s | Running |
| laptop-worker | ARM64 | ~45 tok/s (Fixed) | Running |
| jetson-worker | ARM64 | ~37 tok/s | Running |
| control-plane | ARM64 | ~30 tok/s | Running |

### 3.2 RPC Distributed Mode - Stress Test Results (January 2026)

The RPC distributed mode has been extensively stress tested with patched images:

**Test Configuration:**

- 8 RPC workers across heterogeneous cluster
- Model: TinyLlama 1.1B Q4_K_M (638 MB) - distributed across workers
- Context Size: 2048 tokens

**Results:**

| Test | Result | Details |
| ---- | ------ | ------- |
| Basic Inference | PASS | Single request, full response |
| Long Context (866 tokens input) | PASS | 16s response time |
| Extreme Context (742 words output) | PASS | 35s response time |
| 5 Concurrent Requests | 100% PASS | 40-65s each |
| 10 Concurrent Requests | 80% PASS | 2 timeouts at 180s |
| 50 Rapid Requests | 100% PASS | Full stability |

**Load Distribution:**

- Peak worker CPU: 60-80% (evenly distributed)
- Memory per worker: ~105-150 MiB stable
- No cross-endpoint buffer errors
- No null buffer errors
- No crashes during 40+ minute test run

**Patches Applied:**

1. `rpc-graceful-error-handling` - Replaces GGML_ASSERT with RPC_CHECK_* macros
2. `rpc-cross-endpoint-buffer-validation` - Validates buffer ownership during graph serialization

### 3.3 Known Issues

#### Raspberry Pi (pi-worker-1)

**Status:** Node offline (hardware issue, not llama.cpp related)

---

## 4. API Usage

### 4.1 API Endpoints

| Access Type | URL | Use Case |
| ----------- | --- | -------- |
| ClusterIP (internal) | Service DNS or dynamic discovery | In-cluster pods |
| NodePort (external) | `http://NODE_IP:NODE_PORT` | External clients (if enabled) |
| Ingress | `http://llama.<your-domain>` | Production access (if configured) |

### 4.2 REST API Examples

```bash
# Set endpoint (adjust for your cluster)
LLM_API_HOST=$(kubectl get svc -n llama-box-system llama-rpc-api -o jsonpath='{.spec.clusterIP}:{.spec.ports[0].port}')
export LLM_API="http://${LLM_API_HOST}"
# Or for external access:
# export LLM_API="http://NODE_IP:NODE_PORT"

# Health check
curl $LLM_API/health

# List models
curl $LLM_API/v1/models

# Chat completion
curl -X POST $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"<model-id>","messages":[{"role":"user","content":"Hello!"}]}'
```

### 4.3 Python SDK

```python
import os
from openai import OpenAI

# Connect to llama-box (adjust URL for your cluster)
# In-cluster: use service DNS
# External: use node IP or ingress
client = OpenAI(
  base_url=f"{os.environ['LLM_API']}/v1",
    api_key="not-needed"
)

response = client.chat.completions.create(
    model="<model-id>",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(response.choices[0].message.content)
```

---

## 5. Build Infrastructure

### 5.1 Multi-Arch Build Setup

The build system uses Docker Buildx with a remote AMD64 worker:

```text
+-------------------+     +-------------------+
|  Local (ARM64)    |     | Remote (AMD64)    |
|  ThinkPad/Jetson  |     | worker-cpu     |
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
              | Registry (ClusterIP)               |
              | Service DNS or dynamic discovery   |
              +------------------------------------+
```

### 5.2 Build Files

| File | Description |
| ---- | ----------- |
| `images/llama-cpp/Dockerfile` | CPU build (amd64 + arm64) |
| `images/llama-cpp/Dockerfile.rocm` | AMD ROCm (amd64 only) |
| `images/llama-cpp/Dockerfile.cuda` | NVIDIA Jetson (arm64 only) |
| `images/llama-cpp/build.sh` | Build script with Buildx Bake |
| `images/llama-cpp/build.hcl` | Buildx Bake configuration |
| `images/llama-cpp/buildkitd.toml` | Insecure registry config |

### 5.3 Registry

Use the registry settings from [deploy/k3s/config-global.yaml](../config-global.yaml). For dynamic discovery:

```bash
# Internal (ClusterIP)
REGISTRY_HOST=$(kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}:{.spec.ports[0].port}')
echo "http://${REGISTRY_HOST}"

# External (NodePort)
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
REGISTRY_NODE_PORT=$(kubectl get svc -n registry registry -o jsonpath='{.spec.ports[0].nodePort}')
echo "http://${NODE_IP}:${REGISTRY_NODE_PORT}"
```

**Protocol:** HTTP (insecure, cluster-internal only)

**Images:**

- `llama-cpp:latest` - Multi-arch CPU
- `llama-cpp:rocm` - AMD ROCm
- `llama-cpp:cuda-jetson` - NVIDIA Jetson
- `llama-cpp:rpc-patched-v4` - RPC with graceful error handling patches

---

## 6. Deployment Files

| File | Description |
| ---- | ----------- |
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
| ------- | ---------- | --------- |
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
# Check registry is accessible (use ClusterIP or NodePort)
REGISTRY_HOST=$(kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}:{.spec.ports[0].port}')
kubectl run registry-test --rm -it --image=alpine -- \
  wget -qO- "http://${REGISTRY_HOST}/v2/_catalog"

# Or from outside cluster via NodePort
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
REGISTRY_NODE_PORT=$(kubectl get svc -n registry registry -o jsonpath='{.spec.ports[0].nodePort}')
curl "http://${NODE_IP}:${REGISTRY_NODE_PORT}/v2/_catalog"

# Check image exists
curl "http://${NODE_IP}:${REGISTRY_NODE_PORT}/v2/llama-cpp/tags/list"
```

---

## 9. Multimodal/Vision Model Support

llama.cpp supports vision-language models (VLMs) via the `--mmproj` flag. The patched images include `libmtmd.so` for multimodal support.

### Supported Models

| Model | Size | Description |
| ----- | ---- | ----------- |
| LLaVA-1.5-7B | ~4GB | Vision + LLM (requires mmproj) |
| [Vision Model] | ~1.5GB | Vision-language (native support) |
| SmolVLM | ~500MB | Lightweight vision model |

### Usage

```bash
# With separate mmproj file
/app/llama-server \
  -m /models/llava-v1.5-7b.gguf \
  --mmproj /models/llava-v1.5-7b-mmproj.gguf \
  --host 0.0.0.0 --port 8080

# With HuggingFace auto-download (if available)
/app/llama-server \
  -hfr "xtuner/llava-llama-3-8b-v1_1-gguf" \
  --host 0.0.0.0 --port 8080
```

### Vision API

Once loaded, use the `/v1/chat/completions` endpoint with image content:

```bash
curl $LLM_API/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llava",
    "messages": [{
      "role": "user",
      "content": [
        {"type": "text", "text": "What do you see in this image?"},
        {"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,..."}}
      ]
    }]
  }'
```

---

## 10. Quick Links

- [RPC Testing Guide](./RPC-TESTING.md) - Testing distributed inference with RPC
- [LLM Inference Stack Guide](../../docs/3_reference/LLM_Inference_Stack_Guide.md) - Full documentation
- [Build Infrastructure](../../images/llama-cpp/README.md) - Container image builds
- [llama.cpp GitHub](https://github.com/ggerganov/llama.cpp)
- [llama.cpp Server Docs](https://github.com/ggerganov/llama.cpp/tree/master/examples/server)

---

Documentation created: 2026-01-19.
Last updated: 2026-03-16.
Status: Single-node and RPC distributed modes stable with patched images; SGLang tool-calling migration in progress for cognify workloads.
