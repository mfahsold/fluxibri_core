# Fluxibri Kubernetes Deployment Structure

This directory contains the K3s manifests for the Fluxibri cluster.

## Directory Structure

### `core/`
Fundamental cluster services and infrastructure.
- **`traefik/`**: Ingress controller configuration.
- **`storage/`**: Storage classes and persistent volume configurations.
- **`monitoring/`**: Prometheus, Grafana, and ServiceMonitors.
- **`secrets/`**: External Secrets Operator and secret stores.
- **`networking/`**: DNS and networking configurations.
- **`system/`**: Registry configs and system-level settings.

### `kubeai/`
The core AI inference engine.
- **`models/`**: KubeAI Model Custom Resources (CRDs).
- **`vllm/`**: vLLM specific configurations and dashboards.
- **`litellm/`**: LiteLLM proxy configurations (if used).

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

## Usage

To apply a specific component:
```bash
kubectl apply -f deploy/k3s/apps/open-webui/
```

To apply the core stack:
```bash
kubectl apply -f deploy/k3s/core/
```
