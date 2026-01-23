# Fluxibri Developer Quickstart

Quick guide for new developers to get started with the Fluxibri stack.

## TL;DR - Deploy Any Service

```bash
# One command to build, push, and deploy any service
./scripts/deploy.sh <service> [variant]

# Examples:
./scripts/deploy.sh birefnet cpu      # Build + push BiRefNet CPU
./scripts/deploy.sh llama-cpp         # Build + push llama.cpp
./scripts/deploy.sh pxltshirt        # Build + push + deploy Example Application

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
|------|-------------|-------|
| Docker | 24.0+ | `docker --version` |
| Docker Buildx | 0.11+ | `docker buildx version` |
| curl | any | `curl --version` |

### Optional (for cluster deployment)

| Tool | Purpose | Check |
|------|---------|-------|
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

Preflight checks

- Run `make check-no-localhost-registries` to validate overlays changed in your branch do not reference `localhost:5000` outside the `dev` overlay. This same check runs in CI and will fail the PR if violated.
- Quick fix: to find offending files run `git grep -n "localhost:5000" $(git diff --name-only origin/main...HEAD)` and move any non‑dev usages into `deploy/k3s/overlays/dev` or replace them with `registry.registry.svc.cluster.local:5000`.

Example (port-forward fallback for local-only pushes):

```bash
# when NodePort is unreliable, push via port-forward
kubectl -n registry port-forward svc/registry 5000:5000 &
docker buildx build --push -t localhost:5000/myapp:dev .
```

Expected output when correctly configured:
```
Fluxibri Build Environment Check
---------------------------------
Docker:     OK (Docker version 27.x.x)
Buildx:     OK (v0.19.x)
Builder:    OK (insecure-multiarch: linux/amd64 linux/arm64)
Registry:   OK (registry.registry.svc.cluster.local:5000)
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

### Preview — canonical one-liner

# Why use it
- Enforces the DRY/registry policy and produces artifacts (timings, prober metrics, pod logs) suitable for PR review. The reusable GH workflow lets app teams call the exact same flow from their CI.

---

## Deploying Services (Canonical Method)

### The Unified Deploy Command

```bash
./scripts/deploy.sh <service> [variant] [options]
```

| Option | Description |
|--------|-------------|
| `--build` | Build and push only (no k8s apply) |
| `--apply` | Deploy only (no build) |
| `--smoke` | Run smoke test after deploy |
| `--registry <endpoint>` | Override auto-detected registry |

### Examples

```bash
# Full deploy (build + push + apply k8s manifests)
./scripts/deploy.sh pxltshirt

# Build only - useful for image services without k8s manifests
./scripts/deploy.sh birefnet cpu --build

# Deploy only - apply existing manifests without rebuilding
./scripts/deploy.sh llama-box --apply

# List available services
./scripts/deploy.sh --help
```

### Makefile Targets

```bash
make deploy SERVICE=<name> VARIANT=<variant>  # Full deploy
make deploy-build SERVICE=<name>              # Build only
make deploy-apply SERVICE=<name>              # Apply only
make deploy-list                              # List services
```

### Service Discovery

Services are auto-discovered from:
- `images/<service>/` - Container images
- `deploy/k3s/<service>/` - K8s deployments
- `deploy/k3s/apps/<service>/` - Applications

Each service can have:
- `Dockerfile` / `Dockerfile.<variant>` - Image definition
- `build.sh` - Custom build script (optional)
- `kustomization.yaml` - K8s deployment (optional)
- `smoke.sh` - Smoke test (optional)

---

## LLM Inference with llama.cpp

**Status: PRODUCTION** - 7/8 worker nodes operational (January 2026).

### Architecture

- **llama-box-worker** (DaemonSet) - Independent servers on each node
- Each worker runs llama-server with OpenAI-compatible API on port 50051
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

```bash
# Via ClusterIP service (recommended)
curl -X POST http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'

# Or via NodePort (any cluster node - use kubectl get nodes -o wide for IPs)
curl -X POST http://<node-ip>:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

### Worker Nodes

Check current worker status:
```bash
kubectl get pods -n llama-box-system -o wide
```

### Python Usage

```python
import os
from openai import OpenAI
# Use ClusterIP DNS (in-cluster) or set LLM_API_URL env var
client = OpenAI(
    base_url=os.getenv("LLM_API_URL", "http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1"),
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
|----------|---------|-------------|
| `DEV_REGISTRY_ENDPOINT` | `<node-ip>:30500` | Registry NodePort address (use any cluster node IP) |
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
```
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
```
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
   # Allow port 30500
   sudo ufw allow 30500/tcp
   ```

3. **Wrong IP address:**
   ```bash
   # Get current cluster IPs
   kubectl get nodes -o wide

   # Adjust registry endpoint
   DEV_REGISTRY_ENDPOINT=<NEW_IP>:30500 make dev-check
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
```
error pushing to registry: server gave HTTP response to HTTPS client
```

**Solution:**

The `buildkitd.concrete.toml` must mark all registry endpoints as HTTP:

```bash
# Check if config exists
cat buildkitd.concrete.toml

# If missing, create from template:
cp buildkitd.toml buildkitd.concrete.toml
# Then add IPs from deploy/k3s/CLUSTER_STATE.md
```

---

### Issue: "Platform not supported"

**Symptom:**
```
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
   # Add to buildkitd.concrete.toml (replace <node-ip> with your cluster node):
   [registry."<node-ip>:30500"]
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

## Diagnostic Commands

```bash
# Quick status overview
make dev-check

# Detailed registry diagnostics
make dev-registry-check

# Show builder details
make dev-builder-check

# Full connectivity test
make dev-connectivity-test

# Cluster-wide health check
./scripts/ops/cluster-doctor.sh
```

---

## Architecture Overview

```
+------------------------------------------------------------------+
|  Developer Machine                                                |
|  +---------------+    +----------------------------------------+ |
|  | make dev-setup|--->| Docker Buildx (insecure-multiarch)     | |
|  +---------------+    |   - linux/amd64                        | |
|                       |   - linux/arm64                        | |
|                       +-------------------+--------------------+ |
+--------------------------------------|---------------------------+
                                       | Push via NodePort :30500
                                       v
+------------------------------------------------------------------+
|  K3s Cluster                                                      |
|  +------------------------------------------------------------+  |
|  | Registry (namespace: registry)                              |  |
|  |   ClusterIP: 10.43.x.x:5000                                |  |
|  |   NodePort:  <NODE_IP>:30500                               |  |
|  +------------------------------------------------------------+  |
|                              |                                    |
|                              v                                    |
|  +-------------+  +-------------+  +-------------+              |
|  | AMD64 Node  |  | ARM64 Node  |  | ARM64 Node  |              |
|  | (x86_64)    |  | (aarch64)   |  | (aarch64)   |              |
|  +-------------+  +-------------+  +-------------+              |
+------------------------------------------------------------------+
```

---

## Additional Resources

- [Build and Distribution Architecture](4_explanation/architecture/Build_And_Distribution_Architecture.md)
- [Cluster Operations Runbook](2_how-to/Cluster_Operations_Runbook.md)
- [Tekton CI/CD](../deploy/ci/tekton/README.md)
- [LLM API Usage](2_how-to/dev/LLM_API_USAGE.md)

---

## Quick Reference

### Service Deployment (Canonical)

| Command | Description |
|---------|-------------|
| `./scripts/deploy.sh <svc>` | Deploy any service (auto-detect registry) |
| `./scripts/deploy.sh <svc> --build` | Build and push only |
| `./scripts/deploy.sh <svc> --apply` | Apply k8s manifests only |
| `make deploy SERVICE=<svc>` | Makefile wrapper for deploy |
| `make deploy-list` | List available services |

### Environment Setup

| Command | Description |
|---------|-------------|
| `make dev-setup` | Full environment setup |
| `make dev-check` | Check build environment status |
| `make dev-registry-check` | Diagnose registry connectivity |
| `make dev-builder-check` | Show buildx builder details |

### Legacy Build Commands

| Command | Description |
|---------|-------------|
| `make build-mcp-all` | Build all MCP servers |
| `make build-mcp-filesystem` | Build single MCP server |
| `make mcp-smoke` | MCP smoke tests |
