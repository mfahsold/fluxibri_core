# llama.cpp Multi-Arch Build Infrastructure

Build infrastructure for llama.cpp images supporting AMD64 and ARM64 architectures.

## Quick Start

```bash
# Build CPU image (amd64 + arm64)
./build.sh cpu

# Build all variants
./build.sh all
```

## Build Targets

| Target | Platforms | Description |
|--------|-----------|-------------|
| `cpu` | amd64, arm64 | CPU-only inference |
| `rocm` | amd64 | AMD GPU (ROCm/HIP) |
| `cuda-jetson` | arm64 | NVIDIA Jetson (CUDA) |
| `gpu` | amd64, arm64 | All GPU variants |
| `rpc` | amd64, arm64 | RPC-enabled (distributed inference) |
| `rpc-rocm` | amd64 | RPC + AMD GPU |
| `rpc-all` | amd64, arm64 | All RPC variants |
| `all` | amd64, arm64 | Everything (including RPC) |
| `dev` | local | Development build |
| `dev-rpc` | local | RPC development build |

## Files

| File | Description |
|------|-------------|
| `Dockerfile` | CPU build (multi-arch) |
| `Dockerfile.rocm` | AMD ROCm build |
| `Dockerfile.cuda` | NVIDIA Jetson build |
| `Dockerfile.rpc` | RPC-enabled CPU build (multi-arch) |
| `Dockerfile.rpc-rocm` | RPC + AMD ROCm build |
| `build.sh` | Build script |
| `build.hcl` | Buildx Bake config |
| `buildkitd.toml` | Insecure registry config |

## Build Architecture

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
              | Manifest      |
              +-------+-------+
                      |
              +-------v-------+
              | Registry      |
              | :5000         |
              +---------------+
```

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `REGISTRY` | `10.43.173.243:5000` | Container registry |
| `LLAMA_CPP_VERSION` | `b5223` | llama.cpp version tag |
| `ROCM_VERSION` | `6.0` | ROCm version |
| `CUDA_VERSION` | `12.2.0` | CUDA version for Jetson |

## Registry

- **ClusterIP:** `10.43.173.243:5000`
- **NodePort:** `<node-ip>:30500`
- **Protocol:** HTTP (insecure)

```bash
# List images
curl http://10.43.173.243:5000/v2/_catalog | jq

# Check tags
curl http://10.43.173.243:5000/v2/llama-cpp/tags/list | jq
```

## Buildx Setup

The build script automatically creates and configures the buildx builder:

```bash
# Builder is created automatically by build.sh
# Manual setup if needed:
docker buildx create --name fluxibri \
    --driver docker-container \
    --config buildkitd.toml \
    --platform linux/arm64 \
    --bootstrap

# Add remote AMD64 worker
DOCKER_CONTEXT=worker-amd64 docker buildx create \
    --name fluxibri \
    --append \
    --config buildkitd.toml \
    --platform linux/amd64
```

## Image Features

- **CURL enabled:** Direct model downloads from HuggingFace
- **Shared libraries:** libllama.so, libggml.so included
- **Multi-arch manifest:** Single tag works on both amd64 and arm64
- **Health check:** Built-in HTTP health endpoint
- **RPC support:** Distributed inference across multiple nodes (rpc/rpc-rocm tags)

## RPC Distributed Inference

The RPC-enabled images (`rpc`, `rpc-rocm`) support distributed inference by sharding model layers across multiple nodes.

### Architecture

```
                              +------------------+
                              |    Coordinator   |
                              |  llama-server    |
                              |  --rpc flag      |
                              +--------+---------+
                                       |
              +------------------------+------------------------+
              |                        |                        |
     +--------v--------+      +--------v--------+      +--------v--------+
     |  RPC Worker 1   |      |  RPC Worker 2   |      |  RPC Worker N   |
     | llama-rpc-server|      | llama-rpc-server|      | llama-rpc-server|
     |    :50052       |      |    :50052       |      |    :50052       |
     +--------+--------+      +--------+--------+      +--------+--------+
              |                        |                        |
         [GPU/CPU]                [GPU/CPU]                [GPU/CPU]
```

### Key Components

| Component | Binary | Port | Description |
|-----------|--------|------|-------------|
| Coordinator | `llama-server` | 8080 | API endpoint, distributes layers to workers |
| Worker | `llama-rpc-server` | 50052 | Exposes compute resources via RPC |

### CMake Build Flags

The RPC images are built with:

```cmake
-DGGML_RPC=ON          # Enable RPC backend
-DLLAMA_BUILD_SERVER=ON # Build llama-server
```

### Usage

**Worker node:**
```bash
/app/llama-rpc-server --host 0.0.0.0 --port 50052 -c
```

**Coordinator:**
```bash
/app/llama-server \
  --host 0.0.0.0 \
  --port 8080 \
  --rpc "10.0.0.1:50052,10.0.0.2:50052" \
  -ngl 99 \
  --model /models/model.gguf
```

### Benefits

- **Larger models:** Shard layers across nodes to fit models that exceed single-node memory
- **Faster inference:** Parallel layer computation across workers
- **Resource pooling:** Combine CPU/GPU resources from multiple nodes

### Security Warning

The RPC protocol is **NOT SECURE**. Never expose port 50052 outside the cluster.

## Usage in Kubernetes

```yaml
# worker.yaml
containers:
- name: llama-rpc
  image: 10.43.173.243:5000/llama-cpp:latest
  imagePullPolicy: Always
  args:
  - "--host"
  - "0.0.0.0"
  - "--port"
  - "50051"
  - "--hf-repo"
  - "Qwen/Qwen2.5-0.5B-Instruct-GGUF"
  - "--hf-file"
  - "qwen2.5-0.5b-instruct-q4_k_m.gguf"
```

## Troubleshooting

### Build fails with HTTPS error

The registry uses HTTP. Ensure buildkitd.toml is configured:

```toml
[registry."10.43.173.243:5000"]
  http = true
  insecure = true
```

### ARM64 build hangs

Check remote worker connectivity:

```bash
docker context ls
ssh codeai@192.168.1.37 docker version
```

### Image not found on nodes

Verify registry accessibility from K3s nodes:

```bash
curl http://10.43.173.243:5000/v2/llama-cpp/tags/list
```

## Kubernetes Deployment (RPC Mode)

For distributed inference in Kubernetes, use the kustomize overlay:

```bash
# Deploy RPC infrastructure
kubectl apply -k deploy/k3s/llama-box/rpc/

# Check worker status
kubectl -n llama-box-system get pods -l component=rpc-worker

# Check coordinator status
kubectl -n llama-box-system get pods -l component=rpc-coordinator
```

See `deploy/k3s/llama-box/RPC-TESTING.md` for detailed testing instructions.

---

*Last updated: 2026-01-19*
