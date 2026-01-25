# Fluxibri Developer Quickstart

Quick guide for new developers to get started with the Fluxibri stack.

## TL;DR - Deploy Any Service

```bash
# One command to build, push, and deploy any service
./scripts/deploy.sh <service> [variant]

# Examples:
./scripts/deploy.sh birefnet cpu      # Build + push BiRefNet CPU
./scripts/deploy.sh llama-cpp         # Build + push llama.cpp
./scripts/deploy.sh montage-ai        # Build + push + deploy Montage-AI

# Via Makefile:
make deploy SERVICE=birefnet VARIANT=cpu
```

The deploy script auto-detects the registry endpoint from your cluster.

---

## TL;DR - One-Command Dev Cluster

```bash
# Single-node inference (default)
make -C deploy/k3s dev

# RPC distributed inference
INFERENCE_MODE=rpc make -C deploy/k3s dev
```

## Prerequisites

### Required

| Tool | Min Version | Check |
| ---- | ----------- | ----- |
| Docker | 24.0+ | `docker --version` |
| Docker Buildx | 0.11+ | `docker buildx version` |
| curl | any | `curl --version` |

### Optional (for cluster deployment)

| Tool | Purpose | Check |
| ---- | ------- | ----- |
| kubectl | Kubernetes access | `kubectl version --client` |
| Cluster access | kubeconfig configured | `kubectl cluster-info` |

### Installation (if missing)

```bash
# Docker (Ubuntu/Debian)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
```

---

## Quickstart in 3 Steps

### 1. Clone repository and set up environment

```bash
git clone <repo-url> fluxibri_core
cd fluxibri_core

# Automatic build environment setup
make dev-setup
```

The `dev-setup` target:

- Checks Docker and buildx availability
- Creates a multi-arch builder (`insecure-multiarch`)
- Tests registry reachability
- Checks cluster connectivity

### 2. Verify environment

```bash
make dev-check
```

Expected output when correctly configured:

```text
Fluxibri Build Environment Check
---------------------------------
Docker:     OK (Docker version 27.x.x)
Buildx:     OK (v0.19.x)
Builder:    OK (insecure-multiarch: linux/amd64 linux/arm64)
Registry:   OK (<registry-host>:<registry-port>)
kubectl:    OK (context: default)

Ready for multi-arch builds!
```

### 3. Deploy a service

```bash
# Canonical way: unified deploy script
./scripts/deploy.sh birefnet cpu

# Or via Makefile
make deploy SERVICE=birefnet VARIANT=cpu
```

The deploy script:

- Auto-detects registry endpoint (NodePort)
- Creates buildx builder if needed
- Builds multi-arch images (or single-arch for ROCm)
- Pushes to cluster registry
- Applies k8s manifests (if present)

---

## Deploying Services (Canonical Method)

### The Unified Deploy Command

```bash
./scripts/deploy.sh <service> [variant] [options]
```

For the full developer checklist (what to implement/configure), see:

- [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)

| Option | Description |
| ------ | ----------- |
| `--build` | Build and push only (no k8s apply) |
| `--apply` | Deploy only (no build) |
| `--smoke` | Run smoke test after deploy |
| `--registry <endpoint>` | Override auto-detected registry |

### Examples

```bash
# Full deploy (build + push + apply k8s manifests)
./scripts/deploy.sh montage-ai

# Build only - useful for image services without k8s manifests
./scripts/deploy.sh birefnet cpu --build

# Deploy only - apply existing manifests without rebuilding
./scripts/deploy.sh llama-box --apply

# List available services
./scripts/deploy.sh --help
```

### Undeploying Services

To remove a service from the cluster and clean up its resources:

```bash
# via script
./scripts/undeploy.sh montage-ai

# via Makefile
make undeploy SERVICE=montage-ai
```

### Makefile Targets

```bash
make deploy SERVICE=<name> VARIANT=<variant>  # Full deploy
make deploy-build SERVICE=<name>              # Build only
make deploy-apply SERVICE=<name>              # Apply only
make deploy-list                              # List services
```

### Service Discovery

Service discovery rules and required files are documented in the canonical guide:

- [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)

---

## LLM Inference with llama.cpp

**Status: PRODUCTION** - 7/8 worker nodes operational (January 2026).

### Architecture

- **llama-box-worker** (DaemonSet) - Independent servers on each node
- Each worker runs llama-server with an OpenAI-compatible API
- Models downloaded automatically from HuggingFace

### Deployment

```bash
# Deploy LLM stack
make deploy-llama-box

# Deploy RPC distributed stack (for sharded inference)
make deploy-llama-box-rpc

# Switch between modes
make switch-llama-box-rpc
make switch-llama-box-single

# Check status
kubectl get pods -n llama-box-system -o wide
```

### Test API

See the canonical LLM API usage guide for endpoints, CLI examples, and SDKs:

- [docs/2_how-to/dev/LLM_API_USAGE.md](docs/2_how-to/dev/LLM_API_USAGE.md)

### Worker Nodes

Check current worker status:

```bash
kubectl get pods -n llama-box-system -o wide
```

### Model Selection (DRY)

Model inventory is runtime state. Do **not** hardcode model names in docs or apps.
Query the API instead:

```bash
curl -s $LLM_API/v1/models | jq '.data[].id'
```

For RPC distributed inference, the active model is configured via the RPC overlay
ConfigMap (`MODEL_PATH` / `MODEL_MMPROJ`) in:

- `deploy/k3s/llama-box/rpc/kustomization.yaml`

### Python Usage

```python
import os
from openai import OpenAI
# Set LLM_API_URL before running (see LLM API Usage guide)
client = OpenAI(
   base_url=os.environ["LLM_API_URL"],
   api_key="not-needed"
)
response = client.chat.completions.create(
    model="qwen",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(response.choices[0].message.content)
```

### Build llama.cpp Images

```bash
cd images/llama-cpp
./build.sh cpu        # Multi-arch (amd64 + arm64)
./build.sh rocm       # AMD ROCm
./build.sh cuda-jetson # NVIDIA Jetson
```

See `deploy/k3s/llama-box/MIGRATION.md` for complete details.

---

## Build Configuration

### Environment Variables

These variables can be overridden:

| Variable | Default | Description |
| -------- | ------- | ----------- |
| `DEV_REGISTRY_ENDPOINT` | `<node-ip>:<node-port>` | Registry NodePort address (discover via `kubectl get svc -n registry registry -o jsonpath='{.spec.ports[0].nodePort}'`) |
| `DEV_BUILDER` | `insecure-multiarch` | Name of buildx builder |
| `MCP_REGISTRY` | `registry.registry.svc.cluster.local:5000` | Registry for MCP images |
| `MCP_NAMESPACE` | `fluxibri` | Image namespace in registry |
| `MCP_VERSION` | `latest` | Image tag |

### Example: Use different registry

```bash
# Local registry on different port
DEV_REGISTRY_ENDPOINT=localhost:5000 make dev-check

# Build with different tag
MCP_VERSION=v1.2.3 make build-mcp-all
```

---

## Common Issues and Solutions

### Issue: "Builder not found"

**Symptom:**

```text
Builder:    MISSING - run 'make dev-setup'
```

**Solution:**

```bash
# Recreate builder
make dev-setup

# Or manually:
docker buildx create --name insecure-multiarch \
  --driver docker-container \
  --driver-opt network=host \
  --config buildkitd.concrete.toml \
  --use
docker buildx inspect insecure-multiarch --bootstrap
```

---

### Issue: "Registry not reachable"

**Symptom:**

```text
Registry:   NOT REACHABLE
```

**Possible causes and solutions:**

1. **Cluster not started:**

   ```bash
   # Check K3s status
   sudo systemctl status k3s

   # Check registry pod
   kubectl get pods -n registry
   ```

2. **Firewall blocking NodePort:**

   ```bash
   # Allow the registry NodePort (discover dynamically)
   NODE_PORT=$(kubectl get svc -n registry registry -o jsonpath='{.spec.ports[0].nodePort}')
   sudo ufw allow ${NODE_PORT}/tcp
   ```

3. **Wrong IP address:**

   ```bash
   # Get current cluster IPs
   kubectl get nodes -o wide

   # Adjust registry endpoint
   DEV_REGISTRY_ENDPOINT=<NODE_IP>:<NODE_PORT> make dev-check
   ```

4. **Port forwarding as workaround:**

   ```bash
   # In separate terminal:
   kubectl port-forward -n registry svc/registry 5000:5000

   # Then test with localhost:
   DEV_REGISTRY_ENDPOINT=localhost:5000 make dev-check
   ```

---

### Issue: "Push fails (TLS/HTTP)"

**Symptom:**

```text
error pushing to registry: server gave HTTP response to HTTPS client
```

**Solution:**

This happens when you use `docker push` directly or don't have the `insecure-multiarch` builder correctly configured. Fluxibri's local registry uses HTTP on a NodePort, which `docker` expects to be HTTPS by default.

1. **Use the canonical flow:** Always use `./scripts/deploy.sh` or `make deploy`, which uses `buildx` with a custom configuration that explicitly marks the registry as HTTP.
2. **Configure the builder:** Ensure `buildkitd.concrete.toml` exists and contains correct IP entries for your cluster nodes.

```bash
# Check if config exists
ls buildkitd.concrete.toml

# If missing, create from template:
cp buildkitd.toml buildkitd.concrete.toml

# Ensure your builder uses this config
docker buildx create --name insecure-multiarch \
  --config buildkitd.concrete.toml \
  --driver docker-container \
  --driver-opt network=host \
  --use
```

**Never** configure your global Docker daemon as "insecure". Use the isolated `buildx` builder instead.

---

### Issue: "Platform not supported"

**Symptom:**

```text
ERROR: Multi-platform build is not supported
```

**Solution:**

Set up QEMU for cross-platform builds:

```bash
# Install QEMU binfmt handlers
docker run --privileged --rm tonistiigi/binfmt --install all

# Recreate builder with bootstrap
docker buildx rm insecure-multiarch || true
make dev-setup
```

---

### Issue: "Build hangs at registry push"

**Symptom:** Build stalls at "pushing layers"

**Solutions:**

1. **Increase network timeout:**

   ```bash
   # Add to buildkitd.concrete.toml (replace placeholders dynamically):
   [registry."<node-ip>:<node-port>"]
     http = true
     insecure = true
   ```

2. **Clear builder cache:**

   ```bash
   docker buildx prune -f
   ```

3. **Recreate builder:**

   ```bash
   docker buildx rm insecure-multiarch
   make dev-setup
   ```

---

## References

- [DX Quick Reference](docs/2_how-to/dev/DX_Quick_Reference.md)
- [Canonical Deployment](docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- [Build and Distribution Architecture](docs/4_explanation/architecture/Build_And_Distribution_Architecture.md)
- [Cluster Operations Runbook](docs/2_how-to/Cluster_Operations_Runbook.md)
- [Tekton CI/CD](deploy/ci/tekton/README.md)
- [LLM API Usage](docs/2_how-to/dev/LLM_API_USAGE.md)

---

## Benchmarking the Inference Fleet

Once you have deployed the tiered architecture (`make deploy-llama-box`), you can benchmark the different tiers (Eco, Performance, Distributed) using the internal test script:

```bash
# Start a temporary benchmark pod
kubectl run benchmark --image=python:3.10-slim --restart=Never -it --rm -- /bin/sh -c \
  "pip install requests && python3 -c 'import requests; print(requests.get(\"https://raw.githubusercontent.com/<user>/fluxibri_core/main/scripts/test/benchmark_fleet.py\").text)' > benchmark_fleet.py && python3 benchmark_fleet.py"
```

The script will report:

- **Time to First Token (TTFT)**
- **Tokens per Second (tok/s)**
- **Quality of output** for Easy, Medium, and Hard tasks.
