---
title: "Developer Quickstart"
summary: "Quick guide for new developers to get started with the Fluxibri stack"
updated: 2026-03-13
---

# Fluxibri Developer Quickstart

> **The Red Thread:** This guide is the "Hands-on" counterpart to **[AGENTS.md](AGENTS.md)**. If you haven't read the architecture and philosophy in AGENTS.md, do that first. This guide focuses on execution (build, deploy, debug).

Quick guide for new developers to get started with the Fluxibri stack.

> **Canonical References:** For complete architecture details see [AGENTS.md](AGENTS.md). For model tier mappings see [CLAUDE.md](CLAUDE.md). This document focuses on the developer onboarding path.

## TL;DR - Local-first (wenn kein Cluster verfügbar)

```bash
cd deploy/compose

# Minimaler Core (empfohlen)
docker compose up -d litellm llama-box

# Optional UI
docker compose --profile ui up -d open-webui
```

## TL;DR - Deploy Any Service

```bash
# SOTA 2026: The unified way using the fluxibri CLI
fluxibri deployment deploy <service> [--variant <variant>]

# Examples:
fluxibri deployment deploy birefnet --variant cpu
fluxibri deployment deploy llama-cpp
fluxibri deployment deploy pxltshirt
```

The CLI auto-detects the registry endpoint from your cluster.

---

## TL;DR - Discovery & Status

```bash
# 🔍 Find where your services are running
fluxibri cluster services

# 🩺 Check cluster health
fluxibri cluster status

# 📊 Preventive health check (Quotas & OOM prevention)
fluxibri hardware quotas
```

---

## Resource Management (SOTA 2026)

Fluxibri uses an automated, energy-aware steering system. Manual start/stop is rarely needed.

* **Scale-to-Zero**: Most services (e.g., Montage-AI) scale to 0 replicas when idle. The first request triggers an automatic wakeup.
* **Adaptive Quotas**: Namespaces (like `montage-ai`) have resource quotas that change based on cluster energy levels (Solar/Battery).
* **Preemption**: If you start a high-priority CLI task, lower-priority batch jobs (like video rendering) are automatically "preempted" (stopped) by the cluster and resumed later.

---

## TL;DR - One-Command Dev Cluster

```bash
# Reconcile the cluster baseline first
make -C deploy/k3s reconcile-config

# Standard fleet (Eco + Performance + Distributed)
make -C deploy/k3s dev

# Specific tier only (for local testing)
make -C deploy/k3s deploy-llama-eco
```

`reconcile-config` is the canonical idempotent safety step before broader K3s operations. It checks baseline drift instead of assuming the cluster is still aligned.

## Terminal & Claude Harmonization (Cluster Nodes)

For consistent operator shells and Claude CLI behavior across all nodes, use the canonical harmonizer:

```bash
# Canonical rollout (recommended)
bash scripts/ops/harmonize-claude.sh

# Preview drift only (dry-run)
bash scripts/ops/harmonize-claude.sh --check
```

What gets standardized:

- `claude-local` alias pointing to LiteLLM (`ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000`)
- `~/.claude/settings.json` MCP configuration
- Managed shell profile at `~/.fluxibri-terminal.sh` with cluster-oriented defaults (`k` aliases, pager/history tuning)
- Cleanup of legacy `claude-cluster` artifacts

Post-run on active sessions:

```bash
source ~/.bashrc
claude-local --model eco
```

## Inference Model Fleet

The recommended way to access the model fleet is via the **LiteLLM Unified Proxy**. This proxy provides a single OpenAI-compatible entry point and manages routing between tiers.

| Tier | Model Name | Entry Point | Best For... |
| :--- | :--- | :--- | :--- |
| **Unified** | (All models) | `litellm:4000` | **Recommended for all apps** |
| **Eco** | `eco` | `litellm:4000` | Local Compose: balanced extraction/reasoning (3B); Cluster: simple extraction (0.5B) |
| **Performance** | `perf` | `litellm:4000` | Fast standard logic, vision-capable (2B-VL) |
| **Heavy** | `heavy` | `litellm:4000` | Sharded deep reasoning (32B) |

> **Live cluster note (2026-03-12):** `perf` currently needs a warm replica for reliable first-token latency. The old KEDA Prometheus queries target `fluxibri_orchestrator_active_requests` and `fluxibri_energy_profile_active`, but both metrics are absent in the live LiteLLM-first path.

**Persona quick guide:**
- **Beginner / Product User:** Use `eco` via LiteLLM (`litellm:4000`) and keep defaults.
- **Developer:** For local document ingestion quality, prefer local Compose with 3B eco backend.
- **Operator:** Cluster eco may stay on 0.5B for power efficiency; use perf/heavy for complex workloads.

**Authentication:** Use `Authorization: Bearer $LITELLM_API_KEY`. The key is set in your `.env.local` file or via `export LITELLM_API_KEY=<value>` (see [Configuration Management](docs/2_how-to/ops/Configuration_Management.md)).

For complete documentation, see [docs/2_how-to/dev/LLM_API_USAGE.md](docs/2_how-to/dev/LLM_API_USAGE.md).

## Eternal Memory (Agent Persistence via Cognee)

The cluster provides a persistent, graph-aware memory system:

- **Inference:** High-resource tiers (`perf`, `distributed`) can still incur 10-30s cold starts if the live cluster has drifted away from the warm `perf` policy.
- **Memory:** Cognee GraphRAG is active; visualizer at `cognee.fluxibri.lan`.

Cognee exposes its MCP API via the user proxy:
```bash
# Check Cognee proxy health
kubectl port-forward -n default svc/cognee-mcp-user-proxy 8010:8010
curl http://localhost:8010/health
```

### Knowledge Graph
Cognee GraphRAG exposes its MCP API via the user proxy:
```bash
# Check Cognee proxy health
kubectl port-forward -n default svc/cognee-mcp-user-proxy 8010:8010
curl http://localhost:8010/health
```

### Chat with AI (Open WebUI)

Fluxibri provides a modern web-based chat interface via **Open WebUI v0.8.10**:

```bash
# Kubernetes deployment (recommended)
# Access at: https://chat.fluxibri.lan (or http://localhost:8080 with port-forward)
kubectl port-forward -n default svc/open-webui 8080:8080
# Then visit http://localhost:8080

# Docker Compose local development
docker compose --profile ui up -d open-webui
# Visit http://localhost:3000
```

**Features:**
- **Model Selection**: Switch between eco/perf/heavy tiers mid-conversation
- **Persistent History**: All conversations stored locally
- **Streaming Responses**: Real-time token streaming
- **RAG/Web Search**: Retrieval-augmented generation with local SearXNG
- **Multi-User**: Team workspace with shared model access
- **Live Status Dock**: Global UX surface for model discovery, MCP tool reachability, ingest activity, and cold-start hints without patching chat internals

For detailed setup and troubleshooting, see [Open WebUI Deployment Guide](docs/2_how-to/deploy/Open_WebUI_Deployment.md).

### Semantic Search (For Agents)

Agents and CLI tools can search for context using vector embeddings via Eternal Memory:

```bash
# Used internally by agents for knowledge retrieval
# (No direct CLI command - agents use via MCP)
```

For more info, see [Eternal Memory Architecture](docs/4_explanation/architecture/ETERNAL_MEMORY.md).

### Document Ingestion Pipeline

Fluxibri utilizes a sophisticated ingestion chain (Docling + Cognee) with real-time feedback.

- **Developer Guide**: [DEVELOPER_INGESTION.md](docs/2_how-to/ingestion/DEVELOPER_INGESTION.md)
- **Monitoring**: Host port `8090` (Ingest Status API) or `fluxibri-ingest.py list`.
- **Customization**: K3s shadow assets live in `deploy/k3s/apps/open-webui/`; Compose shadow assets live in `deploy/compose/assets/ux/`.


## Prerequisites

### Required

| Tool | Min Version | Check |
| :--- | :--- | :--- |
| Docker | 24.0+ | `docker --version` |
| Docker Buildx | 0.11+ | `docker buildx version` |
| curl | any | `curl --version` |

### Optional (for cluster deployment)

| Tool | Purpose | Check |
| :--- | :--- | :--- |
| kubectl | Kubernetes access | `kubectl version --client` |
| Cluster access | kubeconfig configured | `kubectl cluster-info` |
| jq | baseline/preflight checks | `jq --version` |

### Installation (if missing)

```bash
# Docker (Ubuntu/Debian)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
```

### Distributed Buildx (Cluster Build Pool)

For fast multi-arch builds, Fluxibri uses a **distributed Buildx builder** across the cluster.

**Requirements (per node):**

* Passwordless SSH from your workstation
* Docker daemon running (non-root user in `docker` group)

**Setup:**

```bash
# Auto-detect nodes from CLUSTER_STATE.md and attach Docker contexts
bash scripts/setup-distributed-buildkit.sh
```

This creates/refreshes the `fluxibri` builder and attaches all reachable nodes.
The build scripts automatically push to the NodePort registry using insecure HTTP when needed.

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
- Creates the canonical multi-arch builder (`fluxibri`)

### 1a. Fix Preflight Before Deploying

If `make -C deploy/k3s reconcile-config` or `deploy/k3s/pre-flight-check.sh` fails, do not continue with ad-hoc `kubectl apply`.

The most common current hard stop is unresolved placeholders in [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml), especially `<YOUR_DOMAIN>`. Those must be resolved first so the cluster remains reproducible.
- Configures remote nodes for native AMD64/ARM64 builds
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

```text
Fluxibri Build Environment Check
---------------------------------
Docker:     OK (Docker version 28.x.x)
Buildx:     OK (v0.14.x)
Builder:    OK (fluxibri: linux/amd64 linux/arm64)
Registry:   OK (<CONTROL_PLANE_IP>:30500)
kubectl:    OK (context: default)

Ready for multi-arch builds!
```

### 3. Deploy a service

```bash
# Canonical way: unified fluxibri CLI
fluxibri deployment deploy birefnet --variant cpu
```

The deployment flow:

- Auto-detects registry endpoint (NodePort)
- Creates buildx builder if needed
- Builds multi-arch images (or single-arch for ROCm)
- Pushes to cluster registry
- Applies k8s manifests (if present)

### Preview — canonical one-liner

- Enforces the DRY/registry policy and produces artifacts (timings, prober metrics, pod logs) suitable for review in local and cluster workflows.

---

## Deploying Services (Canonical Method)

### The Unified Deploy Command

```bash
fluxibri deployment deploy <service> [--variant <variant>] [options]
```

| Option | Description |
| :--- | :--- |
| `--build` | Build and push only (no k8s apply) |
| `--apply` | Deploy only (no build) |
| `--smoke` | Run smoke test after deploy |
| `--registry <endpoint>` | Override auto-detected registry |

### Examples

```bash
# Full deploy (build + push + apply k8s manifests)
fluxibri deployment deploy pxltshirt

# Build only - useful for image services without k8s manifests
fluxibri deployment deploy birefnet --variant cpu --build

# Deploy only - apply existing manifests without rebuilding
fluxibri deployment deploy llama-box --apply

# List available services
fluxibri deployment deploy --help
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

**Status: PRODUCTION** - 7 nodes operational (March 2026, `codeai` retired).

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

### Accessing Service UIs (Issue 3329)

To discover the external URL for any deployed service (e.g., Montage-AI, SearXNG):

```bash
# Discover canonical URL
./scripts/ops/get-service-url.sh <service-name> [namespace]

# Example
./scripts/ops/get-service-url.sh montage-ai-web montage-ai
```

### Model Selection (DRY)

For model selection and discovery patterns, see [LLM API Usage](docs/2_how-to/dev/LLM_API_USAGE.md#model-selection-dry).

### Test API

```bash
# 1. Discover the active model
export OPENAI_MODEL=$(curl -s http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1/models | jq -r '.data[0].id')

# 2. Call the API (Distributed Tier - High Reasoning)
curl -X POST http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d "{\"model\":\"$OPENAI_MODEL\",\"messages\":[{\"role\":\"user\",\"content\":\"Hello!\"}]}"
```

### Worker Nodes

Check current worker status:

```bash
kubectl get pods -n llama-box-system -o wide
```

### Python Usage

```python
import os
import requests
from openai import OpenAI

# 1. Setup API endpoint
api_url = os.getenv("LLM_API_URL", "http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1")

# 2. Discover model (DRY)
try:
    models = requests.get(f"{api_url}/models").json()
    model_name = models["data"][0]["id"]
except Exception:
    model_name = "default" # Fallback if API not yet ready

client = OpenAI(base_url=api_url, api_key="not-needed")

response = client.chat.completions.create(
    model=model_name,
    messages=[{"role": "user", "content": "Hello!"}]
)

print(response.choices[0].message.content)
```

---

## Energy Management & Autonomous Steering (SOTA 2026)

Fluxibri uses **Kepler** power metrics and an autonomous **Energy Steering** controller to balance performance and sustainability.

### 🍃 Autonomous Mode (Default)

The `energy-scheduler` service automatically toggles the cluster between **Eco** and **Performance** modes based on live power telemetry.

- **Eco Mode**: Prioritizes low-power nodes (RPi, Esprimo) and throttles heavy reasoning tiers.
- **Performance Mode**: Activates high-power GPU nodes (Thinkpad, workers) for sub-second inference.

### 🕹️ Manual Control (Override)

You can manually override the autonomous steering using the Fluxibri CLI:

```bash
# Set cluster to Eco mode (Save power)
fluxibri energy set eco

# Set cluster to Performance mode (Maximum speed)
fluxibri energy set performance
```

### 📊 Monitoring Power

Check live energy metrics and steering status:

```bash
# View current energy state in the dashboard
fluxibri monitor

# Check energy scheduler logs
kubectl logs -f deployment/energy-scheduler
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
| :--- | :--- | :--- |
| `DEV_REGISTRY_ENDPOINT` | `<node-ip>:30500` | Registry NodePort address (use any cluster node IP) |
| `DEV_BUILDER` | `fluxibri` | Name of buildx builder |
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
docker buildx create --name fluxibri \
  --driver docker-container \
  --driver-opt network=host \
  --config buildkitd.concrete.toml \
  --use
docker buildx inspect fluxibri --bootstrap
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

```text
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

```text
ERROR: Multi-platform build is not supported
```

**Solution:**

Set up QEMU for cross-platform builds:

```bash
# Install QEMU binfmt handlers
docker run --privileged --rm tonistiigi/binfmt --install all

# Recreate builder with bootstrap
docker buildx rm fluxibri || true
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
   docker buildx rm fluxibri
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

```text
+------------------------------------------------------------------+
|  Developer Machine                                                |
|  +---------------+    +----------------------------------------+ |
|  | make dev-setup|--->| Docker Buildx (fluxibri)               | |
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

## Cluster Access (kubeconfig)

The cluster uses self-signed certificates. To avoid SSL issues on remote workstations, we skip TLS verification for the local context.

### Fetch kubeconfig

Resolve the control-plane host and SSH user from [deploy/k3s/config-global.yaml](deploy/k3s/config-global.yaml) and confirm the live mapping in [deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md).

```bash
# Example with the current live control plane
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Verify
kubectl get nodes
```

---

## Registry CA Trust

If your builds fail with "TLS handshake error" or "unsigned certificate", you may need to force the registry configuration:

```bash
# Canonical, node-aware registry propagation
bash scripts/ops/push-registry-config.sh
```

---

## Common Operations

### Namespace & Pod Management

| Command | Description |
| :--- | :--- |
| `kubectl get ns` | List all namespaces |
| `kubectl top pods -A --sort-by=memory \| head -20` | Top resource consumers |
| `kubectl get pods -A -o wide` | List pods across namespaces |
| `kubectl get pods -n <ns> -o wide` | List pods in a specific namespace |

### Debugging

| Command | Description |
| :--- | :--- |
| `kubectl logs -n <ns> -l app=<app> -f` | Stream logs for a deployment |
| `kubectl exec -n <ns> -it <pod> -- /bin/sh` | Open shell in a pod |
| `kubectl run -n <ns> netshoot --rm -it --image nicolaka/netshoot -- /bin/sh` | Launch debug pod |
| `kubectl port-forward -n <ns> svc/<svc> <l:r>` | Port-forward a service |

### Debugging Examples

```bash
# Stream pxltshirt logs
kubectl logs -n pxltshirt -l app=pxltshirt-web -f

# Open shell in a pod
kubectl exec -n pxltshirt -it <pod> -- /bin/sh

# Port-forward registry
kubectl port-forward -n registry svc/registry 5000:5000

# Launch debug pod
kubectl run -n default netshoot --rm -it --image nicolaka/netshoot -- /bin/sh
```

---

## Cluster Services (Access + Config)

Use Service DNS for in-cluster access. For external access, use port-forwarding or NodePort discovery.

| Service | Namespace | In-cluster access | Config source |
| :--- | :--- | :--- | :--- |
| **Open WebUI** | default | `http://open-webui.default.svc:8080` | `deploy/k3s/apps/open-webui/` |
| **OpenManus Agent** | default | Internal | `deploy/k3s/apps/openmanus/` |
| **Cognee MCP** | default | `http://cognee-mcp.default.svc:8000` | `deploy/k3s/core/cognee/` |
| **Cognee User Proxy** | default | `http://cognee-mcp-user-proxy.default.svc:8010` | `deploy/k3s/core/cognee/` |
| **Ingest Status API** | default | `http://ingest-status-api.default.svc:8090` | `deploy/k3s/core/cognee/` |
| **LiteLLM (unified)** | llama-box-system | `http://litellm.llama-box-system.svc:4000` | `deploy/k3s/llama-box/` |
| **LLM Eco** | llama-box-system | `http://llama-box-api-eco.llama-box-system.svc:8080` | `deploy/k3s/llama-box/` |
| **LLM Performance** | llama-box-system | `http://llama-box-api-performance.llama-box-system.svc:8080` | `deploy/k3s/llama-box/` |
| **LLM Distributed** | llama-box-system | `http://llama-box-api-distributed.llama-box-system.svc:8080` | `deploy/k3s/llama-box/` |
| **SearXNG** | search | `http://searxng.search.svc:8080` | `deploy/k3s/apps/search/` |
| **n8n** | llama-box-system | port-forward svc/n8n 5678:5678 | `deploy/k3s/apps/n8n/` |
| **Grafana** | monitoring | port-forward svc/monitoring-grafana 3000:80 | `deploy/k3s/monitoring/` |
| **MCP Router** | default | `http://mcp-router.default.svc:8200` | `deploy/k3s/core/mcp-servers/` |

---

## Additional Resources

- [Build and Distribution Architecture](docs/4_explanation/architecture/Build_And_Distribution_Architecture.md)
- [Cluster Power Cycle Runbook](docs/2_how-to/ops/Cluster_Power_Cycle_Runbook.md)
- [Tekton CI/CD](../deploy/ci/tekton/README.md)
- [LLM API Usage](2_how-to/dev/LLM_API_USAGE.md)

---

## Quick Reference

### Service Deployment (Canonical)

| Command | Description |
| :--- | :--- |
| `fluxibri deployment deploy <svc>` | Deploy any service (auto-detect registry) |
| `fluxibri deployment deploy <svc> --build` | Build and push only |
| `fluxibri deployment deploy <svc> --apply` | Apply k8s manifests only |
| `make deploy SERVICE=<svc>` | Makefile wrapper for deploy |
| `make deploy-list` | List available services |

### Environment Setup

| Command | Description |
| :--- | :--- |
| `make dev-setup` | Full environment setup |
| `make dev-check` | Check build environment status |
| `make dev-registry-check` | Diagnose registry connectivity |
| `make dev-builder-check` | Show buildx builder details |

### Legacy Build Commands

| Command | Description |
| :--- | :--- |
| `make build-mcp-all` | Build all MCP servers |
| `make build-mcp-filesystem` | Build single MCP server |
| `make mcp-smoke` | MCP smoke tests |
