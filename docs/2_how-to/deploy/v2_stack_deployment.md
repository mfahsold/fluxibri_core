---
title: "v2 Stack Deployment Guide"
summary: "Complete guide to deploying the Fluxibri v2 Elegant Stack (Exo, Kepler, Netbird, zrok)"
updated: 2025-12-19
---

# v2 Stack Deployment Guide

This guide covers the deployment of the **Fluxibri v2 Elegant Stack**, which replaces the legacy KubeAI/Ollama architecture with a more robust, distributed, and sovereign foundation.

## Architecture Overview

- **Inference**: **Exo** (Distributed Inference Engine) - Replaces KubeAI/Ollama.
- **Retrieval**: **LanceDB** (Embedded Vector Store) - Replaces Warp-Core.
- **Monitoring**: **Kepler** (eBPF Energy Monitoring) - Replaces Honey Badger.
- **Networking**: **Netbird** (Private Mesh) + **zrok** (Public Ingress) - Replaces Tailscale/Headscale.

## Prerequisites

1.  **K3s Cluster**: A running K3s cluster (Control plane + Workers).
2.  **Netbird**: Installed and connected on all nodes (see [Networking Setup](../../5_development/v2_networking_setup.md)).
3.  **kubectl**: Configured to access the cluster.

## Deployment Steps

We use a **Makefile** and **Kustomize** for a "dry" and declarative deployment process.

### 1. Deploy Core Infrastructure

This sets up the base networking, storage, and monitoring namespaces.

```bash
cd deploy/k3s
make deploy-core
```

### 2. Deploy Inference Stack (Exo)

Deploys the Exo distributed inference engine. This runs as a DaemonSet on compatible nodes.

```bash
make deploy-exo
```

*Note: Exo is configured to run on `amd64` nodes by default. Ensure your GPU nodes are labeled correctly.*

### 3. Deploy Energy Monitoring (Kepler)

Deploys Kepler for real-time energy consumption metrics via eBPF.

```bash
make deploy-kepler
```

### 4. Deploy Core Applications

Deploys user-facing applications like Open WebUI and n8n, pre-configured to use Exo.

```bash
make deploy-apps-core
```

### 5. Deploy Public Ingress (zrok)

Exposes selected services (like Open WebUI) to the public internet securely.

```bash
# Ensure you have updated the zrok-secret in deploy/k3s/zrok/zrok-share.yaml first!
make deploy-zrok
```

## Model Management

To preload the standard model set (Small, Medium, Big) into the Exo cache:

```bash
./scripts/ops/preload_models.sh
```

This triggers the download of:
- **Small**: Llama-3.2-1B
- **Medium**: Llama-3.1-8B
- **Big**: Llama-3.3-70B (Distributed)

## Expanding Compute (CGPU)

You can add ephemeral GPU resources (like Google Colab) to the cluster using the **CGPU Worker** notebook.

1.  Open `docs/1_tutorials/google_colab_worker.ipynb` in Google Colab.
2.  Enter your Netbird Setup Key.
3.  Run the notebook to join the Exo ring as a GPU worker.

## Verification

Check the status of the deployment:

```bash
# Check all pods
kubectl get pods -A

# Check Exo status
kubectl get pods -n kubeai-system -l app=exo

# Check Open WebUI
kubectl get pods -n kubeai-system -l app=open-webui
```

## Accessing Services

- **Open WebUI**: `https://openwebui.fluxibri.lan` (Internal) or via your zrok share URL.
- **n8n**: `https://n8n.fluxibri.lan` (Internal).
- **Grafana**: `https://grafana.fluxibri.lan` (Internal).

## Troubleshooting

- **Exo Pods Crashing**: Check logs (`kubectl logs -n kubeai-system -l app=exo`). Ensure nodes have AVX2 support if using CPU.
- **zrok CrashLoop**: Verify your `ZROK_ENABLE_TOKEN` in the secret.
- **Networking**: Ensure Netbird is up (`netbird status`) on all nodes.
