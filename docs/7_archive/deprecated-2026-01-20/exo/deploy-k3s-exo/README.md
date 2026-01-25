# Exo Distributed Inference Deployment

Deploy Exo as a DaemonSet for distributed P2P inference across heterogeneous cluster nodes.

## Quick Start

```bash
# From deploy/k3s directory
make deploy-exo

# Or directly with kustomize
kubectl apply -k exo/

# Run stability tests
../../scripts/ops/exo_stability_test.sh --quick
```

## For Developers: Using the LLM API

**Recommended Endpoint:** `http://<any-node>:30416/v1` (filtered API with 4 curated models)

### Available Models

| Model | Parameters | Use Case | Memory |
|-------|-----------|----------|--------|
| `llama-3.2-1b` | 1B | Quick tests, simple chat, low-latency | 4 GB |
| `llama-3.2-3b` | 3B | General chat, code explanation, summarization | 8 GB |
| `llava-1.5-7b-hf` | 7B | Image understanding, visual Q&A, OCR | 16 GB |
| `llama-3.1-8b` | 8B | Complex reasoning, code generation, research | 16 GB |

### Quick Examples

```bash
# List available models
curl -s http://localhost:30416/v1/models | jq '.data[].id'

# Simple chat (fastest)
curl -s http://localhost:30416/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-1b", "messages": [{"role": "user", "content": "Hello!"}], "max_tokens": 50}'

# General task
curl -s http://localhost:30416/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Explain Docker in 2 sentences"}]}'

# Complex reasoning
curl -s http://localhost:30416/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.1-8b", "messages": [{"role": "user", "content": "Write a Python function to check if a number is prime"}]}'
```

### Integration with OpenAI SDK

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:30416/v1",
    api_key="not-needed"  # EXO doesn't require API keys
)

response = client.chat.completions.create(
    model="llama-3.2-3b",
    messages=[{"role": "user", "content": "What is the capital of France?"}]
)
print(response.choices[0].message.content)
```

### Cluster-Internal Access

From other pods in the cluster:
```
http://exo-filtered.exo-system.svc.cluster.local:8080/v1
```

## Prerequisites

1. **EXO Docker Image** - Build and push to your registry:
   ```bash
   # From repository root
   make build-exo
   ```

2. **exo-system namespace** - Created automatically by kustomize

3. **Model Storage** - Each node needs `/var/lib/exo-models` directory:
   ```bash
   # On each node (or via DaemonSet init)
   sudo mkdir -p /var/lib/exo-models
   sudo chmod 777 /var/lib/exo-models
   ```

## Build Requirements

The Exo Docker image has specific build requirements:

| Requirement | Version | Reason |
|-------------|---------|--------|
| **Python** | 3.13+ | Exo pyproject.toml specifies `requires-python = ">=3.13"` |
| **Rust** | Nightly | `exo_pyo3_bindings` PyO3 extension compilation |
| **PyTorch** | CPU-only | Avoids 2GB CUDA libraries bloat |
| **Tinygrad** | 0.12.0+ | AMD RDNA3 native AM backend support |

### Root Causes Fixed (January 2026)

1. **Python 3.12 -> 3.13**: Exo's pyproject.toml now requires Python 3.13+. Solution: Use `python:3.13-slim` base image.

2. **AMD64 build timeout**: `transformers` and `accelerate` packages pull full PyTorch with CUDA (~2.5GB), causing export timeouts. Solution: Pre-install CPU-only PyTorch: `pip install torch --index-url https://download.pytorch.org/whl/cpu`

3. **Missing Rust bindings**: Exo now requires compiled `exo_pyo3_bindings` module. Solution: Install Rust nightly and maturin, use `maturin build --release --out dist/` then `pip install dist/*.whl` (note: `maturin develop` requires a virtualenv which Docker doesn't have).

4. **Registry configuration drift**: Worker nodes had inconsistent registries.yaml (some using ClusterIP, some HTTPS). Solution: Deploy harmonized ClusterIP HTTP config to all workers.

5. **Containerd module invocation bug**: `python -m exo.main` exits immediately with code 0 in K8s containerd but works in Docker. Root cause: containerd doesn't properly pass CLI args with `-m` module invocation. Solution: Use wrapper script with explicit `sys.argv`:
   ```dockerfile
   CMD ["python3", "-u", "-c", "import sys; sys.path.insert(0, '/app/src'); from exo.main import main; sys.argv = ['exo.main', '--no-api', '-v']; main()"]
   ```

6. **PID 1 signal handling**: Python/Rust async processes don't handle PID 1 responsibilities (SIGTERM, SIGCHLD). Solution: Use `tini` as init process:
   ```dockerfile
   RUN apt-get install -y tini
   ENTRYPOINT ["/usr/bin/tini", "--"]
   ```

7. **Buildx cache issues**: ENTRYPOINT/CMD changes not picked up due to aggressive layer caching. Solution: Use `--no-cache` when modifying final Dockerfile layers, and **always verify pushed images**: `docker inspect <image> --format '{{json .Config.Entrypoint}} {{json .Config.Cmd}}'`

## Architecture

```
+-------------------------------------------------------------+
|                    Exo DaemonSet                             |
|  (runs on all nodes, P2P discovery via UDP port 5678)        |
+---------+-----------------+-----------------+----------------+
| Node 1  |  Node 2         |  Node 3         |  Node 4        |
| ARM64   |  x86-64 + AMD   |  Jetson Orin    |  x86 CPU-only  |
| CPU-only|  GPU (ROCm)     |  GPU (CUDA)     |  (fallback)    |
+---------+-----------------+-----------------+----------------+
                           |
                           v
                    exo-api Service
                   (ClusterIP:52415)
                           |
            +--------------+--------------+
            |                             |
            v                             v
     Ingress (Traefik)            NodePort Service
   https://exo.<domain>/v1        <any-node>:30415/v1
```

## Endpoints

### Filtered API (Recommended)

4 curated models only - use this for application integration:

| Type | URL |
|------|-----|
| NodePort | `http://<any-node-ip>:30416/v1` |
| Cluster DNS | `http://exo-filtered.exo-system.svc.cluster.local:8080/v1` |

### Raw EXO API (Debugging)

All 73+ models exposed - use only for debugging:

| Type | URL |
|------|-----|
| NodePort | `http://<any-node-ip>:30415/v1` |
| Cluster DNS | `http://exo-api.exo-system.svc.cluster.local:52415/v1` |
| Ingress | `https://exo.fluxibri.lan/v1` |

## Stability Features

- **Health Probes**: Startup, readiness, and liveness probes for automatic recovery
- **PodDisruptionBudget**: Ensures at least 1 pod remains available during updates
- **Generous Timeouts**: 5-minute startup allowance for model loading
- **Auto-restart**: Pods automatically restart on failure with exponential backoff

## Verify Deployment

```bash
# Quick stability check
./scripts/ops/exo_stability_test.sh --quick

# Full test suite including inference
./scripts/ops/exo_stability_test.sh --full

# Check pods manually
kubectl -n exo-system get pods -l app=exo -o wide

# Check logs
kubectl -n exo-system logs -l app=exo --tail=50

# Test API
kubectl -n exo-system run curl --rm -it --image=curlimages/curl -- \
  curl -s http://exo-api:52415/v1/models | jq
```

## Configuration

### Environment Variables

Set in `exo.yaml`:

| Variable | Default | Description |
|----------|---------|-------------|
| `EXO_HOME` | `/models/exo` | Exo cache directory |
| `HF_HOME` | `/models/huggingface` | Hugging Face cache |
| `TINYGRAD_DEBUG` | `0` | Debug output level |

### GPU Support Patches

Hardware-specific optimizations are applied via Kustomize patches:

| Patch | Backend | Env Variables |
|-------|---------|---------------|
| `amd-rocm-optimization.yaml` | AMD | `TINYGRAD_DEVICE=AMD`, `HSA_OVERRIDE_GFX_VERSION=11.0.0` |
| `nvidia-cuda-optimization.yaml` | NVIDIA | `TINYGRAD_DEVICE=CUDA`, `CUDA_VISIBLE_DEVICES=0` |
| `cpu-fallback.yaml` | CPU | `TINYGRAD_DEVICE=CLANG`, `OMP_NUM_THREADS=4` |

### Model Configuration

See `model-config.yaml` for complete model documentation.

**Curated Selection (available via filtered API):**

| Model | Size | Best For |
|-------|------|----------|
| `llama-3.2-1b` | 4 GB | Testing, prototyping, simple chat |
| `llama-3.2-3b` | 8 GB | General tasks, daily use (recommended) |
| `llava-1.5-7b-hf` | 16 GB | Image understanding, visual Q&A |
| `llama-3.1-8b` | 16 GB | Complex reasoning, code generation |

All models support sharding across multiple nodes for larger context or faster inference.

## Troubleshooting

### Pods not starting
```bash
kubectl -n exo-system describe pod -l app=exo
kubectl -n exo-system logs -l app=exo --previous
```

### Discovery issues
Exo uses UDP broadcast on port 5678. If nodes can't discover each other:
1. Check network policies allow UDP 5678
2. Verify `hostNetwork: true` in DaemonSet
3. Consider mesh VPN (Netbird) for cross-subnet discovery

### Model download stuck
```bash
# Check download progress
kubectl -n exo-system exec -it <pod> -- ls -la /models/exo/
```

### High error count in logs
```bash
# Check for errors
kubectl -n exo-system logs -l app=exo --tail=100 | grep -i error

# Run diagnostics
./scripts/ops/exo_stability_test.sh --full
```

### AMD RDNA 3 GPU Performance Issues

**Status**: ⚠️ **CRITICAL: USABLE BUT EXTREMELY SLOW**

**Symptoms**:
- GPU detected (`gfx1100`) correctly.
- Model loads successfully.
- JIT kernels compile (`jit execs 289 kernels` loop in logs).
- Inference is extremely slow (timeout/hang on simple queries).

**Root Cause Analysis**:
1. **OpenCL Backend (Default)**:
   - Functional but unoptimized for RDNA 3.
   - Tinygrad's OpenCL runtime struggles with RDNA 3 instruction scheduling, leading to massive latency.

2. **AMD Backend (Experimental `AMD=1`)**:
   - **Issue 1**: `TypeError` in `device_capabilities.py` (GPU name detection returns `None`).
   - **Issue 2**: After patching detection, fails with `ModuleNotFoundError: No module named 'tinygrad.runtime.autogen.am'`.
   - **Conclusion**: The bundled version of Tinygrad in the Exo image is missing the required RDNA 3 (`am` = AMD Matrix?) autogen headers/modules.

**Recommendations**:
- **Do not use Exo for production inference on RDNA 3 nodes yet.**
- Wait for a new Exo release that bundles a newer Tinygrad version with full RDNA 3 support.
- Alternatively, use **vLLM** (which fully supports ROCm/RDNA 3) for these nodes.

**Attempted Optimizations (Failed)**:
- `DEFAULT_FLOAT=FLOAT16` + `TC=1`: No improvement on OpenCL backend.
- `AMD=1`: Failed due to missing python modules.


### K3s Watch Connection Issues

**Symptoms**: DaemonSet shows CURRENT: 0, pods stuck in Pending, `crictl pods` shows no recent pods.

**Root Cause**: K3s API server watch connections become stale, especially after network disruptions.

**Solution**:
```bash
# On control plane node
sudo systemctl restart k3s
# Pods should start scheduling within 30 seconds
```

### ImagePullBackOff on Worker Nodes

**Symptoms**: Pods on worker nodes stuck in `ImagePullBackOff`, control plane pods work fine.

**Root Cause**: Worker nodes have inconsistent or stale `/etc/rancher/k3s/registries.yaml` configuration. Common issues:
- Using ClusterIP instead of NodePort (ClusterIP only works from within cluster network)
- Using HTTPS when registry is HTTP-only
- Missing `insecure_skip_verify` for self-signed registries

**Solution**:
```bash
# Deploy harmonized config to all workers (uses NodePort, HTTP-only)
WORKERS="<JETSON_IP> <NFS_SERVER_IP> <IP> <WORKER_AMD64_IP> <JETSON_IP>7 <WORKER_T14S_IP> <IP>"
for ip in $WORKERS; do
  scp /etc/rancher/k3s/registries.yaml <user>@$ip:/tmp/
  ssh <user>@$ip "sudo cp /tmp/registries.yaml /etc/rancher/k3s/ && sudo systemctl restart k3s-agent"
done
```

**Harmonized registries.yaml**:
```yaml
configs:
  "registry.registry.svc.cluster.local:5000":
    tls:
      insecure_skip_verify: true
  "<CONTROL_PLANE_IP>:30500":
    tls:
      insecure_skip_verify: true

mirrors:
  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "http://<CONTROL_PLANE_IP>:30500"
  "<CONTROL_PLANE_IP>:30500":
    endpoint:
      - "http://<CONTROL_PLANE_IP>:30500"
```

### Container Exits Immediately (Code 0, No Logs)

**Symptoms**: Pod shows `Completed` or `CrashLoopBackOff` with exit code 0, no logs visible.

**Root Cause**: Two issues combine:
1. **PID 1 handling**: Python/Rust async processes don't implement proper PID 1 signal handling
2. **Containerd module invocation**: `python -m module.name` doesn't properly pass CLI args in containerd

**Verification**: Test the image directly with Docker:
```bash
docker run --rm -it <image> python -m exo.main --no-api -v
# If this works but K8s doesn't, it's the containerd issue
```

**Solution**: The Dockerfile must use:
```dockerfile
# tini for PID 1 signal handling
RUN apt-get install -y tini
ENTRYPOINT ["/usr/bin/tini", "--"]

# Wrapper script instead of -m module invocation
CMD ["python3", "-u", "-c", "import sys; sys.path.insert(0, '/app/src'); from exo.main import main; sys.argv = ['exo.main', '--no-api', '-v']; main()"]
```

### Missing exo_pyo3_bindings Module

**Symptoms**: Pods crash with `ModuleNotFoundError: No module named 'exo_pyo3_bindings'`

**Root Cause**: Exo requires compiled Rust bindings. The Docker image must include:
1. Rust nightly toolchain
2. Maturin build tool
3. `maturin develop --release` run during build

**Solution**: Rebuild the Docker image with Rust support. See Build Requirements section above.

### ARM64 Build OOM During apt-get

**Symptoms**: Build fails with OOM killer terminating apt-get process. Example dmesg:
```
Out of memory: Killed process 706021 (apt-get) total-vm:26352128kB, anon-rss:22237792kB
```

**Root Cause**: LLVM/Clang packages on ARM64 are very large and expand 5-10x during decompression. When combined with:
1. K3s workloads (kubepods.slice reserves most system RAM)
2. systemd-oomd (aggressive userspace OOM killer)
3. BuildKit container running outside K3s memory accounting

The system runs out of memory during package installation.

**Solution**: The Dockerfile now splits apt-get into smaller batches:
```dockerfile
# Install build dependencies in batches to reduce peak memory usage
RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates curl build-essential pkg-config \
    && rm -rf /var/lib/apt/lists/*

# Install LLVM/Clang separately (large packages)
RUN apt-get update && apt-get install -y --no-install-recommends \
    clang llvm \
    && rm -rf /var/lib/apt/lists/*
```

**Alternative**: Build on a dedicated builder node that isn't running K3s workloads.

### DNS Timeout During Build

**Symptoms**: Build fails with DNS resolution timeout:
```
failed to fetch anonymous token: lookup auth.docker.io on 1.1.1.1:53: i/o timeout
```

**Root Cause**: BuildKit inherits host DNS configuration. During heavy builds:
1. Multiple parallel downloads create network congestion
2. UDP packets can be lost under high load
3. DNS servers (1.1.1.1, 8.8.8.8) may rate-limit requests

**Solution**: Usually transient - retry the build. For persistent issues:
1. Use a local DNS cache (e.g., dnsmasq)
2. Configure BuildKit with explicit DNS servers
3. Increase network buffer sizes

## Files

| File | Description |
|------|-------------|
| `exo.yaml` | DaemonSet, Services, PodDisruptionBudget |
| `model-filter-proxy.yaml` | OpenResty proxy for filtered API (4 models) |
| `model-config.yaml` | Curated models documentation and API endpoints |
| `ingress-exo.yaml` | Traefik Ingress + Middleware + NodePort |
| `exo-noshard.yaml` | Single-node deployment (non-shardable models) |
| `kustomization.yaml` | Kustomize configuration |
| `patches/*.yaml` | Hardware-specific GPU optimizations |
