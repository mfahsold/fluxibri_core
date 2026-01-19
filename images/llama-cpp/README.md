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
| `all` | amd64, arm64 | Everything |
| `dev` | local | Development build |

## Files

| File | Description |
|------|-------------|
| `Dockerfile` | CPU build (multi-arch) |
| `Dockerfile.rocm` | AMD ROCm build |
| `Dockerfile.cuda` | NVIDIA Jetson build |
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

---

*Last updated: 2026-01-19*
