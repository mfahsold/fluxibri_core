---
title: "Open WebUI Deployment Guide"
summary: "Complete guide to deploying Open WebUI v0.8.10 with LiteLLM backend on K3s and Docker Compose"
updated: 2026-03-12
---

# Open WebUI Deployment Guide

This guide covers deploying **Open WebUI v0.8.10** as a production-ready chat interface for Fluxibri's distributed inference stack.

## Overview

Open WebUI replaces the CLI-based `fluxibri ask` command with a modern, multi-user web interface that supports:

- **Model Discovery**: Auto-discovers all available inference tiers (eco/perf/heavy)
- **Streaming Chat**: Real-time response streaming via OpenAI-compatible API
- **RAG Integration**: Retrieval-augmented generation with SearXNG web search
- **Persistent Storage**: SQLite (default) or PostgreSQL for conversation history
- **Model Switching**: Switch between inference tiers in conversation UI
- **Secure Auth**: Built-in user authentication

## Architecture

```
┌─────────────────────────────────────────────┐
│         Web Browser / Client                 │
└────────────────┬────────────────────────────┘
                 │ HTTPS
                 ▼
        ┌────────────────────┐
        │  Open WebUI        │
        │  (Svelte/FastAPI)  │
        │  v0.8.10           │
        └────────┬───────────┘
                 │ HTTP (internal)
                 ▼
     ┌───────────────────────────┐
     │  LiteLLM Router           │
     │  (OpenAI-compatible API)  │
     └─────────┬─────────────────┘
               │
      ┌────────┴────────┬────────────┐
      ▼                 ▼            ▼
  [Eco Tier]    [Perf Tier]   [Distributed Tier]
  0.5B CPU      2B VL GPU      32B RPC
```

## Kubernetes (K3s) Deployment

### Prerequisites

1. **K3s cluster running**: Verify with `kubectl cluster-info`
2. **LiteLLM deployed**: `kubectl get deployment -n llama-box-system litellm`
3. **Storage provisioner**: Local-path provisioner for PVCs (built-in with K3s)
4. **Ingress controller**: Traefik (built-in with K3s)

### Deploy to K3s

```bash
# Apply the complete Open WebUI stack
kubectl apply -k deploy/k3s/apps/open-webui/

# Verify deployment
kubectl get pods -l app=open-webui
kubectl get pvc open-webui-data
kubectl get ingress open-webui
```

### Verify Deployment

```bash
# Check pod status (should show 2 replicas)
kubectl get pods -l app=open-webui -w

# View logs
kubectl logs -f -l app=open-webui

# Test health endpoint
kubectl port-forward svc/open-webui 8080:8080
curl http://localhost:8080/health

# Test model discovery
curl http://localhost:8080/v1/models
```

### Access Open WebUI

| Method | URL | Notes |
|--------|-----|-------|
| **Ingress** | https://chat.fluxibri.lan | Requires DNS resolution |
| **Port-forward** | http://localhost:8080 | Temporary, for testing |
| **NodePort** | http://<node-ip>:30888 | For external access |

#### Troubleshooting Access

If `chat.fluxibri.lan` doesn't resolve:

```bash
# Option 1: Update /etc/hosts
echo "<CONTROL_PLANE_IP> chat.fluxibri.lan" | sudo tee -a /etc/hosts

# Option 2: Use port-forward
kubectl port-forward -n default svc/open-webui 3000:8080
# Then visit http://localhost:3000
```

## Docker Compose Deployment

### Prerequisites

1. **Docker & Docker Compose**: Installed and running
2. **LiteLLM service**: Running on port 4000
3. **Minimum resources**: 2 CPU, 4GB RAM available

### Deploy Locally

```bash
# From repository root
cd deploy/compose/
docker compose --profile ui up -d open-webui

# Or deploy full stack (includes LiteLLM)
docker compose up -d litellm llama-box  # Minimal local core

# Verify
docker compose ps open-webui
```

### Access Local Instance

```
http://localhost:3000
```

### View Logs

```bash
docker compose logs -f open-webui
docker compose logs -f litellm
```

### Persistence

Conversation data stored in Docker volume `open-webui-data`:

```bash
# Inspect volume
docker volume inspect open-webui-data

# Backup
docker run --rm -v open-webui-data:/data -v $(pwd):/backup \
  alpine tar czf /backup/open-webui-backup.tar.gz /data

# Restore
docker run --rm -v open-webui-data:/data -v $(pwd):/backup \
  alpine tar xzf /backup/open-webui-backup.tar.gz -C /
```

## Configuration

### Environment Variables

**Kubernetes** (ConfigMap: `open-webui-config`):

```yaml
OPENAI_API_BASE_URL: http://litellm.llama-box-system.svc.cluster.local:4000/v1
OPENAI_API_KEY: sk-no-key-required
WEBUI_AUTH: "true"
ENABLE_RAG_WEB_SEARCH: "true"
RAG_WEB_SEARCH_ENGINE: searxng
```

**Docker Compose** (`.env`):

```bash
OPENAI_API_BASE_URL=http://litellm:4000/v1
WEBUI_AUTH=true
ENABLE_RAG_WEB_SEARCH=true
```

### Model Discovery

Open WebUI automatically discovers available models from LiteLLM:

```bash
# Models exposed by LiteLLM
curl http://litellm:4000/v1/models | jq .

# Expected response
{
  "object": "list",
  "data": [
    {"id": "eco", "object": "model", ...},
    {"id": "perf", "object": "model", ...},
    {"id": "heavy", "object": "model", ...}
  ]
}
```

Each model routes to the corresponding tier:
- **eco**: 0.5B local optimized (Qwen-0.5B)
- **perf**: 2B with vision (Qwen-2B-VL)
- **heavy**: 32B distributed reasoning (Qwen-32B)

> **Live cluster note (2026-03-12):** the `perf` tier currently depends on a warm replica policy for reliable first-token latency. The legacy KEDA Prometheus triggers still point at metrics that are absent in the LiteLLM-first path.

### Shadow UX Assets

Fluxibri uses update-safe static mounts for global UI elements:

- **K3s:** `deploy/k3s/apps/open-webui/open-webui-custom.js` and `open-webui-custom.css`
- **Compose:** `deploy/compose/assets/ux/open-webui-custom.js` and `open-webui-custom.css`

These assets are intentionally limited to global UI surfaces such as status cards, ingest feedback, and links. Chat-internal behavior should stay in native Open WebUI tools/functions.

### Persistent Storage

#### Kubernetes

- **Storage Class**: `local-path` (built-in)
- **Volume Size**: 10Gi
- **Mount Point**: `/app/backend/data`
- **Database**: SQLite (default)

Upgrade to PostgreSQL for production HA:

```yaml
# Add to deployment.env
DATABASE_URL: postgresql://user:pass@postgres:5432/openwebui
```

#### Docker Compose

- **Volume**: `open-webui-data` (Docker managed)
- **Database**: SQLite in volume
- **Backup**: Use `docker volume inspect` or tar-based backup

## Security Configuration

## Operational Notes

- **Read-only asset warnings:** startup log lines such as `Read-only file system: /app/backend/open_webui/static/loader.js` are expected when shadow assets are mounted over Open WebUI's static files.
- **Connectivity cue:** the built-in Fluxibri status dock surfaces model discovery, MCP tool reachability, and ingest activity directly in the UI, without modifying the inner chat DOM.

### Authentication

Open WebUI includes built-in authentication:

```bash
# Enable auth (default)
WEBUI_AUTH=true

# First user becomes admin (no registration needed)
# Visit /auth/signup on first access
```

**Kubernetes Secret** (optional hardened mode):

```bash
kubectl create secret generic open-webui-secret \
  --from-literal=secret-key=$(openssl rand -base64 32)

# Reference in deployment
env:
  - name: WEBUI_SECRET_KEY
    valueFrom:
      secretKeyRef:
        name: open-webui-secret
        key: secret-key
```

### Network Policy

**Kubernetes** (included):

```yaml
# Allow ingress from Traefik
# Allow egress to LiteLLM (port 4000)
# Allow DNS (port 53)
# Allow external HTTPS/HTTP
```

Verify with:

```bash
kubectl get networkpolicy open-webui-allow
```

### RBAC

**Kubernetes** (included):

```bash
# ServiceAccount created
kubectl get serviceaccount open-webui

# Role allows reading ConfigMaps
kubectl get role open-webui
```

## Monitoring & Troubleshooting

### Health Checks

```bash
# Kubernetes
kubectl exec <pod-name> -c open-webui -- curl http://localhost:8080/health

# Docker Compose
docker-compose exec open-webui curl http://localhost:8080/health

# Expected: 200 OK
```

### Resource Usage

```bash
# Kubernetes
kubectl top pod -l app=open-webui

# Docker Compose
docker stats open-webui
```

### Common Issues

| Issue | Cause | Solution |
|-------|-------|----------|
| Pods stuck in ImagePullBackOff | Image pull failed | Check image registry: `docker pull ghcr.io/open-webui/open-webui:v0.8.8` |
| 502 Bad Gateway | LiteLLM unreachable | Verify LiteLLM health: `curl http://litellm:4000/health` |
| Models not appearing | Model discovery failed | Check LiteLLM `/v1/models` endpoint |
| No persistence | PVC bind failed | Check storage provisioner: `kubectl get storageclass` |
| Slow responses | Resource limits exceeded | Increase `resources.limits` in deployment |

## Scaling

### Kubernetes

```bash
# Scale replicas
kubectl scale deployment open-webui --replicas=3

# Auto-scaling (with KEDA)
kubectl apply -f deploy/k3s/apps/open-webui/patches/hpa.yaml
```

### Docker Compose

```bash
# Set replicas in docker-compose.override.yml
services:
  open-webui:
    deploy:
      replicas: 2
```

## Updates

### Kubernetes

```bash
# Update image version
kubectl set image deployment/open-webui \
  open-webui=ghcr.io/open-webui/open-webui:v0.9.0

# Verify rollout
kubectl rollout status deployment/open-webui
```

### Docker Compose

```bash
# Update image in docker-compose.yml
docker compose pull open-webui
docker compose --profile ui up -d open-webui
```

## Backup & Recovery

### Kubernetes

```bash
# Backup conversation database
kubectl exec <pod-name> -c open-webui -- \
  tar czf - /app/backend/data | gzip > backup.tar.gz

# Restore
kubectl cp backup.tar.gz <pod-name>:/tmp/
kubectl exec <pod-name> -c open-webui -- \
  tar xzf /tmp/backup.tar.gz -C /
```

### Docker Compose

```bash
# Backup volume
docker run --rm -v open-webui-data:/data \
  -v $(pwd):/backup alpine \
  tar czf /backup/openwebui-backup.tar.gz /data

# List backed up content
tar tzf openwebui-backup.tar.gz | head -20

# Restore (destroys current data)
docker volume rm open-webui-data
docker run --rm -v open-webui-data:/data \
  -v $(pwd):/backup alpine \
  tar xzf /backup/openwebui-backup.tar.gz -C /
```

## Migration from `fluxibri ask`

### Before (CLI-based)

```bash
fluxibri ask "What is the cluster status?"
```

### After (Web Interface)

1. **Access**: Navigate to https://chat.fluxibri.lan (or local http://localhost:3000)
2. **Select Model**: Choose from dropdown (eco/perf/heavy)
3. **Type Message**: Enter your question in the chat box
4. **Get Response**: Streaming responses with model selection per-message

### Benefits

| Feature | `fluxibri ask` | Open WebUI |
|---------|---|---|
| Multi-user access | ❌ | ✅ Yes |
| Conversation history | ❌ | ✅ Yes (persistent) |
| Model switching mid-conversation | ❌ | ✅ Yes |
| Web-based (no CLI required) | ❌ | ✅ Yes |
| RAG/web search | ❌ | ✅ Yes (with SearXNG) |
| Real-time streaming | ✅ | ✅ Yes |
| Shared workspace | ❌ | ✅ Yes (multi-user) |

## Advanced Configuration

### Custom Model Capabilities

Edit LiteLLM config to expose custom models:

```bash
kubectl edit configmap litellm-routes-config -n llama-box-system
```

Models appear in Open WebUI automatically after LiteLLM restart.

### RAG with Custom Documents

1. Upload documents via Open WebUI File Manager
2. Documents automatically indexed into vector DB
3. Enable web search for current web data
4. Query returns augmented responses with sources

### OAuth Integration (Optional)

For team deployments, configure OAuth:

```yaml
env:
  - name: OAUTH_PROVIDERS
    value: "google,github,keycloak"
  - name: ENABLE_OAUTH
    value: "true"
```

See [Open WebUI docs](https://docs.openwebui.com/) for provider-specific setup.

## References

- [Open WebUI GitHub](https://github.com/open-webui/open-webui)
- [Open WebUI Documentation](https://docs.openwebui.com/)
- [LiteLLM Model Router](https://docs.litellm.ai/)
- [Kubernetes Deployment Best Practices](https://kubernetes.io/docs/concepts/configuration/overview/)

## Support

For issues or questions:

1. Check [Open WebUI GitHub Issues](https://github.com/open-webui/open-webui/issues)
2. Review [LiteLLM documentation](https://docs.litellm.ai/)
3. Check cluster logs: `kubectl logs -l app=open-webui`
4. See [Troubleshooting](#troubleshooting) section above
