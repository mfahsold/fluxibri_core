---
title: "Fluxibri K3s Cluster - Infrastructure as Code"
updated: 2026-03-12
---

# Fluxibri K3s Cluster - Infrastructure as Code

This directory contains the Infrastructure as Code (IaC) configuration for the Fluxibri K3s cluster.

## 📚 Documentation

- **[Canonical Deployment: Build & Release](../../docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md)** — **BUILD PIPELINE START HERE**
- **[CLUSTER_STATE.md](./CLUSTER_STATE.md)** - Current cluster state and configuration
- **[IAC_IMPROVEMENTS.md](./IAC_IMPROVEMENTS.md)** - IaC improvements and recommendations

## 🚀 Quick Start

```bash
# Show all available commands
make help

# Check cluster status
make status

# Bootstrap cluster (labels + GPU setup)
make bootstrap

# Reconcile the live cluster baseline idempotently
make reconcile-config

# Deploy everything
make deploy-all

# Validate manifests
make validate
```

## ♻️ Idempotent IaC (All Environments)

- **Single source of truth:** `deploy/k3s/config-global.yaml` (registry, nodes, tiers). Update once, referenced everywhere.
- **Kustomize-first:** Prefer `kubectl apply -k ...` for every component to keep applies idempotent on mixed arm64/amd64 nodes.
- **DRY MCP stack:** Use `deploy/k3s/core/mcp-servers/kustomization.yaml` (legacy MCP YAMLs are archived in `core/mcp-servers/archive/`).
- **Node labels:** `make labels` reads from `config-global.yaml` via `scripts/ops/apply_node_labels_from_config.sh` to stay hardware-agnostic.
- **Baseline reconcile:** `make reconcile-config` is the canonical idempotent path for label drift correction, KEDA baseline reconciliation, and workstation-placement checks.
- **Perf tier reliability:** the repo keeps `perf` warm by policy; if the live cluster still shows `0` replicas, re-apply `deploy/k3s/llama-box/` after reconcile because the old KEDA trigger metrics are currently absent.
- **Validate before apply:** `kubectl apply -k <path> --dry-run=client` + `make validate` to catch drift.
- **Archive instead of delete:** Move old manifests to `archive/` to avoid accidental apply while preserving history.

## Directory Structure

### `core/`
Fundamental cluster services and infrastructure.
- **`traefik/`**: Ingress controller configuration.
- **`storage/`**: Storage classes and persistent volume configurations.
- **`monitoring/`**: Prometheus, Grafana, and ServiceMonitors.
- **`secrets/`**: External Secrets Operator and secret stores.
- **`networking/`**: DNS and networking configurations.
- **`system/`**: Registry configs, GPU device plugins, node labels.

### `llama-box/`
The LLM inference stack (migrated from EXO to llama.cpp, January 2026).
- **`litellm.yaml`**: Unified LiteLLM Proxy (Port 4000) - **ENTRY POINT**
- **`server-eco.yaml`**: Eco Tier Deployment (0.5B CPU logic)
- **`server-performance.yaml`**: Performance Tier Deployment (2B-VL Vision)
- **`server-distributed.yaml`**: Distributed Tier Coordinator (32B High Reasoning)
- **`worker.yaml`**: llama.cpp Worker DaemonSet (RPC tensor workers)
- **`services.yaml`**: ClusterIP and NodePort services
- **`ingress.yaml`**: Traefik Ingress for external access
- **`patches/`**: Hardware-specific patches (AMD ROCm, Qualcom Adreno, tolerations)
- **`MIGRATION.md`**: Complete migration documentation

### `apps/`
User-facing applications and tools.
- **`open-webui/`**: The main chat interface.
- **`n8n/`**: Workflow automation engine.
- **`comfyui/`**: Image generation workflows.
- **`searxng/`**: Metasearch engine for web research.
- **`dashboard/`**: Homepage/Splash screen configuration.
- **`qdrant/`**: Vector database.
- **`portainer/`**: Container management UI.
- **`voice/`**: Voice interface services.

### `experimental/`
New or unstable features.
- **`depth-anything/`**: Depth estimation services (v2/v3).
- **`petals/`**: Distributed inference swarm (currently script-based).
- **`mcpo/`**: Model Context Protocol server.

### `_misc/`
Miscellaneous configurations, bases, and overlays that don't fit elsewhere.

### `_backups/`
Old manifest backups.

## 🎯 GPU Support

This cluster supports heterogeneous GPUs:
- **AMD RX 7900 XTX** on `gpu-worker-amd` (resource: `amd.com/gpu`)
- **NVIDIA Jetson** on `jetson-worker` (resource: `nvidia.com/gpu`)
- **Qualcomm Adreno** on `laptop-worker` (resource: `qualcomm.com/gpu`)

```bash
# Deploy GPU device plugins
make gpu-setup

# Check GPU status
make gpu-status

# Apply node labels
make labels
```

## Usage

### With Makefile (Recommended)

```bash
make deploy-core       # Deploy core infrastructure
make deploy-apps       # Deploy applications
make deploy-llama-box  # Deploy LLM Inference (llama.cpp)
make deploy-all        # Deploy everything
```

### Manual Deployment

```bash
# Apply a specific component
kubectl apply -f deploy/k3s/apps/open-webui/

# Apply the core stack
kubectl apply -f deploy/k3s/core/
```

## 🏥 Health & Monitoring

```bash
make health           # Run health checks
make status           # Show cluster status
```

**Common Endpoints:**

- **LiteLLM Unified API**: [http://litellm.fluxibri.lan](http://litellm.fluxibri.lan) (Port 4000)
- **Grafana**: [http://grafana.fluxibri.lan](http://grafana.fluxibri.lan)
- **Prometheus**: [http://prometheus.fluxibri.lan](http://prometheus.fluxibri.lan)
- **Open WebUI**: [http://openwebui.fluxibri.lan](http://openwebui.fluxibri.lan)

> **Open WebUI UX note:** the cluster deployment now includes a live status dock for ingest activity and connectivity checks via the shadow assets in `deploy/k3s/apps/open-webui/`.

See [CLUSTER_STATE.md](./CLUSTER_STATE.md) for more details.
