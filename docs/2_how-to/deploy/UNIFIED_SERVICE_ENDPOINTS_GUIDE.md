---
title: "Unified Service Endpoints Guide"
updated: 2026-01-09
---

# Unified Service Endpoints Guide

**Status**: ✅ Comprehensive endpoint consolidation for Open WebUI, n8n, ComfyUI, KubeAI
**Version**: 1.0 (2025-11-09)
**Audience**: DevOps engineers, platform integrators, operations teams

---

## 🎯 Executive Summary

This guide resolves all endpoint fragmentation across Fluxibri services. Each service has a **single canonical endpoint** depending on the deployment environment (Docker Compose vs K3s).

| Service | Docker Compose | K3s | Environment Variable |
|---------|---|---|---|
| **Open WebUI** | localhost:3000 | https://openwebui.fluxibri.lan | OPENAI_API_BASE_URL |
| **n8n Automation** | localhost:5678 | https://n8n.fluxibri.lan | N8N_URL |
| **ComfyUI** | localhost:8188 | https://comfyui.fluxibri.lan | COMFYUI_ENDPOINT |
| **KubeAI Gateway** | localhost:8080* | https://kubeai.fluxibri.lan | KUBEAI_ENDPOINT |
| **Prometheus** | localhost:9090 | https://prometheus.fluxibri.lan | PROMETHEUS_ENDPOINT |
| **Grafana** | localhost:3000 | https://grafana.fluxibri.lan | GRAFANA_ENDPOINT |

*Docker Compose: API Server at port 8100 for direct Fluxibri API access

---

## 🏗️ Architecture: Two Deployment Patterns

### Pattern 1: Docker Compose (Local Development)

```
┌─────────────────────────────────────────────────┐
│         Developer Machine / Laptop              │
│                                                 │
│  ┌─────────────────────────────────────────┐   │
│  │     Docker Network: fluxibri_net        │   │
│  │                                         │   │
│  ├─ orchestrator:9000 ◄─► API @ 8100      │   │
│  ├─ retriever:9001 ◄─► Models            │   │
│  ├─ open-webui:8080 ◄─► localhost:3000   │   │
│  ├─ n8n:5678 (NO n8n in docker-compose)   │   │
│  ├─ searxng:8080 ◄─► localhost:8888      │   │
│  └─ redis:6379 (internal)                │   │
│                                                 │
│  API Endpoint: localhost:8100/v1 OR localhost:3000 │
│  Search Endpoint: localhost:8888               │
│  (Container names only work container-to-container)
└─────────────────────────────────────────────────┘
```

**Key Points for Docker Compose**:
- **Host machine**: Use `localhost:<port>`
- **Container-to-container**: Use `<service-name>:<port>`
- **Open WebUI backend**: API server at `api_server:8100/v1` (container) or `localhost:8100/v1` (host)
- **n8n**: Currently NOT in docker-compose.yml (K3s only, see Task: Add docker-compose n8n)

### Pattern 2: K3s (Production Cluster)

```
┌──────────────────────────────────────────────────────────┐
│              K3s Cluster (192.168.1.0/24)               │
│                                                          │
│  ┌──────────────────────────────────────────────────┐   │
│  │  Traefik Ingress Controller (port 80, 443)       │   │
│  │                                                  │   │
│  ├─ https://openwebui.fluxibri.lan (TLS)           │   │
│  ├─ https://n8n.fluxibri.lan (TLS)                 │   │
│  ├─ https://comfyui.fluxibri.lan (TLS) [optional]  │   │
│  ├─ https://kubeai.fluxibri.lan (TLS)              │   │
│  ├─ https://prometheus.fluxibri.lan (TLS)          │   │
│  └─ https://grafana.fluxibri.lan (TLS)             │   │
│                                                      │   │
│  ┌──────────────────────────────────────────────────┐  │
│  │  Services (internal, service discovery)          │  │
│  │                                                  │  │
│  ├─ open-webui:3000 ◄─ Service: openwebui          │  │
│  ├─ n8n:5678 ◄─ Service: n8n                       │  │
│  ├─ comfyui:8188 ◄─ Service: comfyui (optional)    │  │
│  ├─ kubeai-gateway:8080 ◄─ Service: kubeai-gateway │  │
│  └─ prometheus:9090 ◄─ Service: prometheus         │  │
│                                                      │  │
│  ┌──────────────────────────────────────────────────┐  │
│  │  CoreDNS: .fluxibri.lan → 192.168.1.12          │  │
│  │  (Ingress controller IP)                         │  │
│  └──────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────┘
```

**Key Points for K3s**:
- **External (from browser)**: Use `https://<service>.fluxibri.lan` (DNS-resolved to 192.168.1.12)
- **Pod-to-pod**: Use `<service>:<port>` (Kubernetes DNS)
- **All services**: Behind Traefik Ingress with HTTPS
- **No hardcoded IPs**: Uses Kubernetes service discovery

---

## 📋 Service Endpoint Reference

### 1. Open WebUI (Chat Interface)

**Purpose**: User-facing chat interface for Fluxibri models

#### Docker Compose Configuration
```bash
# Access from host machine
http://localhost:3000

# Environment (.env)
OPEN_WEBUI_IMAGE=ghcr.io/open-webui/open-webui:main
OPEN_WEBUI_PORT=3000
OPENAI_API_BASE_URL=http://api_server:8100/v1  # API Server endpoint (local)

# Container-to-container (inside docker-compose.yml)
openwebui:
  environment:
    OPENAI_API_BASE_URL: "http://api_server:8100/v1"  # Use service name
    SEARXNG_QUERY_URL: "http://searxng:8080/search?q=<query>"
```

#### K3s Configuration
```yaml
# deploy/k3s/ingress-openwebui.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: openwebui-ingress
spec:
  rules:
  - host: openwebui.fluxibri.lan
    http:
      paths:
      - path: /
        backend:
          service:
            name: openwebui
            port:
              number: 3000

# Helm values: kubeai-values-open-webui-enhanced.yaml
open-webui:
  enabled: true
  openaiBaseApiUrl: https://kubeai.fluxibri.lan/openai/v1  # CANONICAL K3s endpoint
  commonEnvVars:
    - name: OPENAI_API_BASE_URL
      value: "https://kubeai.fluxibri.lan/openai/v1"
```

**Canonical Endpoint**:
- K3s: `https://kubeai.fluxibri.lan/openai/v1` (ingress routes to KubeAI gateway)
- Docker: `http://api_server:8100/v1` (Fluxibri API server)

---

### 2. n8n Automation Platform

**Purpose**: Workflow automation, integrations, scheduled jobs

#### Docker Compose Configuration
```bash
# STATUS: NOT CURRENTLY AVAILABLE IN docker-compose.yml
# TODO: Add docker-compose n8n service (see Priority Task below)

# Once added, access from host:
# http://localhost:5678

# Environment (.env)
N8N_DB_USER=n8n
N8N_DB_PASSWORD=<generated>
N8N_BASIC_AUTH_USER=fluxibri
N8N_BASIC_AUTH_PASSWORD=<generated>
N8N_ENCRYPTION_KEY=<generated>
```

#### K3s Configuration
```yaml
# deploy/k3s/n8n.yaml
apiVersion: v1
kind: Service
metadata:
  name: n8n
  namespace: default
spec:
  ports:
  - port: 5678
    targetPort: 5678
  selector:
    app: n8n

---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: n8n-ingress
spec:
  rules:
  - host: n8n.fluxibri.lan
    http:
      paths:
      - path: /
        backend:
          service:
            name: n8n
            port:
              number: 5678
```

**Canonical Endpoint**:
- K3s: `https://n8n.fluxibri.lan` (port 5678 via ingress)
- Docker Compose: Not yet available (use K3s or manual docker run)
- API Endpoint: `https://n8n.fluxibri.lan/api/v1` (REST API)

---

### 3. ComfyUI (Image Generation)

**Purpose**: Stable Diffusion image generation, visual workflows

#### Docker Compose Configuration
```bash
# STATUS: Can be run manually, not in docker-compose.yml
# docker run -d --name comfyui -p 8188:8188 comfyui/comfyui:latest

# Access from host:
# http://localhost:8188
```

#### K3s Configuration
```yaml
# deploy/k3s/comfyui-gpu.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: comfyui
spec:
  template:
    spec:
      containers:
      - name: comfyui
        image: comfyui/comfyui:latest
        ports:
        - containerPort: 8188
        resources:
          requests:
            nvidia.com/gpu: "1"
          limits:
            nvidia.com/gpu: "1"

---
apiVersion: v1
kind: Service
metadata:
  name: comfyui
spec:
  ports:
  - port: 8188
    targetPort: 8188
  selector:
    app: comfyui

---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui-ingress
spec:
  rules:
  - host: comfyui.fluxibri.lan
    http:
      paths:
      - path: /
        backend:
          service:
            name: comfyui
            port:
              number: 8188
```

**Canonical Endpoint**:
- K3s: `https://comfyui.fluxibri.lan` (port 8188 via ingress)
- Docker: `http://localhost:8188` (manual docker run, not in docker-compose)
- **Status**: Optional, GPU-required

---

### 4. KubeAI Gateway (Model Serving)

**Purpose**: OpenAI-compatible API for LLM inference (central service)

#### Architecture
```
Open WebUI → KubeAI Gateway → vLLM Pod (Qwen 7B, 14B, etc.)
     ↓                              ↓
   TLS/Ingress              Kubernetes networking
```

#### Docker Compose Configuration
```bash
# No KubeAI in Docker Compose (K3s only service)
# Docker Compose uses direct Fluxibri API Server:

# Access from host machine:
# http://localhost:8100 (direct API server, NOT KubeAI gateway)

# For Open WebUI in Docker Compose:
OPENAI_API_BASE_URL=http://api_server:8100/v1
```

#### K3s Configuration
```yaml
# deploy/k3s/kubeai-models-optimized.yaml
# Models deployed: Qwen 7B, Qwen 14B, Command-R 35B, etc.

apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: Model
metadata:
  name: qwen2.5-7b
  namespace: kubeai-system
spec:
  # vLLM deployment with optimization

---
apiVersion: v1
kind: Service
metadata:
  name: kubeai-gateway
  namespace: kubeai-system
spec:
  ports:
  - port: 8080
    targetPort: 8080

---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: kubeai-ingress
  namespace: kubeai-system
spec:
  rules:
  - host: kubeai.fluxibri.lan
    http:
      paths:
      - path: /
        backend:
          service:
            name: kubeai-gateway
            port:
              number: 8080
```

**Canonical Endpoint**:
- K3s: `https://kubeai.fluxibri.lan/openai/v1` (OpenAI-compatible API)
- K3s Internal: `http://kubeai-gateway.kubeai-system:8080` (pod-to-pod)
- Docker Compose: Use `http://api_server:8100/v1` (Fluxibri API Server, not KubeAI)

**API Routes**:
- `/openai/v1/models` - List available models
- `/openai/v1/chat/completions` - Chat completion endpoint
- `/openai/v1/embeddings` - Embedding endpoint (if supported)
- `/health` - Health check

---

## 🔗 Integration Points

### Open WebUI → KubeAI Gateway

**K3s (Production)**:
```yaml
# In kubeai-values-open-webui-enhanced.yaml
open-webui:
  enableOpenaiApi: true
  openaiBaseApiUrl: https://kubeai.fluxibri.lan/openai/v1

# Or environment variable
OPENAI_API_BASE_URL: https://kubeai.fluxibri.lan/openai/v1
```

**Docker Compose (Development)**:
```yaml
open-webui:
  environment:
    OPENAI_API_BASE_URL: "http://api_server:8100/v1"
```

### n8n → KubeAI Gateway

**Configuration** (in n8n Nodes):
```
KubeAI HTTP Node:
  URL: https://kubeai.fluxibri.lan/openai/v1/chat/completions
  Headers:
    Authorization: (optional, not needed for internal access)
    Content-Type: application/json
  Body:
    model: "qwen2.5-7b"
    messages: [...]
    temperature: 0.7
```

### ComfyUI → Open WebUI

**Integration** (in Open WebUI):
```
Settings → Integrations → Image Generation
  Engine: ComfyUI
  URL: https://comfyui.fluxibri.lan
```

---

## 🌍 Multi-Environment Variables

### Development (.env.local on Laptop)

```bash
# Docker Compose environment
OPENAI_API_BASE_URL=http://api_server:8100/v1  # Direct to API server
KUBEAI_ENDPOINT=http://localhost:8080          # Not applicable in Docker
GRAFANA_ENDPOINT=http://localhost:3000         # Local Grafana (if running)
PROMETHEUS_ENDPOINT=http://localhost:9090      # Local Prometheus

# For connecting to K3s cluster from laptop
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan
PROMETHEUS_ENDPOINT=https://prometheus.fluxibri.lan
GRAFANA_ENDPOINT=https://grafana.fluxibri.lan
```

### Production (K3s Cluster)

```bash
# K3s internal (pod-to-pod communication)
KUBEAI_ENDPOINT=http://kubeai-gateway.kubeai-system:8080

# External (from browser/external services)
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan
OPENAI_API_BASE_URL=https://kubeai.fluxibri.lan/openai/v1
PROMETHEUS_ENDPOINT=https://prometheus.fluxibri.lan
GRAFANA_ENDPOINT=https://grafana.fluxibri.lan

# Fallback (if DNS unavailable)
KUBEAI_ENDPOINT=http://192.168.1.12:30900/openai/v1  # NodePort
```

---

## 🔧 Configuration Precedence

All services follow this hierarchy (highest to lowest priority):

1. **Pod environment variables** (set in Kubernetes manifests)
2. **ConfigMap** (shared across pods)
3. **.env.local** (machine-specific, gitignored)
4. **.env** (repository defaults, tracked in git)
5. **Built-in defaults** (in application code)

**Example for Open WebUI**:
```bash
# Priority 1 (highest): Kustomize-generated ConfigMaps + Job
kubectl apply -k deploy/k3s/overlays/prod  # includes openwebui-config-seed + seeding job

# Priority 2: Helm values / overlay patches (deploy/k3s/kubeai-values-open-webui-enhanced.yaml)
openaiBaseApiUrl: https://kubeai.fluxibri.lan/openai/v1

# Priority 3: .env.local (developer override)
OPENAI_API_BASE_URL=https://my-custom-endpoint/v1

# Priority 4: .env (repository default)
OPENAI_API_BASE_URL=https://kubeai.fluxibri.lan/openai/v1

# Priority 5: Code default
# (if all above are unset)
```

---

## ✅ Deployment Verification Checklist

### Docker Compose

```bash
# 1. Check Open WebUI is running
curl http://localhost:3000

# 2. Check API Server is accessible
curl http://localhost:8100/v1/models

# 3. Check Open WebUI can reach API
docker exec open-webui curl -H "Content-Type: application/json" \
  http://api_server:8100/v1/models

# 4. Check SearxNG is running (for web search)
curl http://localhost:8888/health
```

### K3s

```bash
# 1. Check ingress rules
kubectl get ingress -n kubeai-system
kubectl get ingress -n default

# 2. Check services
kubectl get svc -n kubeai-system
kubectl get svc -n default

# 3. Verify DNS resolution (requires CoreDNS config)
nslookup openwebui.fluxibri.lan
nslookup kubeai.fluxibri.lan

# 4. Test endpoints
curl https://openwebui.fluxibri.lan (may need --insecure for self-signed cert)
curl https://kubeai.fluxibri.lan/health
curl https://kubeai.fluxibri.lan/openai/v1/models

# 5. Check service discovery from pod
kubectl exec -it <pod-name> -- \
  curl http://kubeai-gateway.kubeai-system:8080/health
```

---

## 🚨 Common Issues & Fixes

| Issue | Cause | Fix |
|-------|-------|-----|
| "Open WebUI can't connect to KubeAI" | Wrong KUBEAI_ENDPOINT | Check Priority hierarchy above; verify service is running |
| "Models not showing in Open WebUI" | KubeAI endpoint unreachable | `kubectl port-forward` to test; check ingress rules |
| "DNS resolution fails (.fluxibri.lan)" | CoreDNS not configured | Use `.nip.io` fallback (e.g., `kubeai.192.168.1.12.nip.io`) |
| "n8n can't reach KubeAI" | Missing integration setup | Add HTTP node in n8n with `https://kubeai.fluxibri.lan/openai/v1/chat/completions` |
| "Docker Compose Open WebUI stuck" | API Server not running | Check `docker compose logs api_server` |

---

## 📚 Related Documentation

- `INFRASTRUCTURE_INDEX.md` - Complete infrastructure navigation
- `prometheus-stack-values.yaml` - Monitoring configuration
- `kubeai-models-optimized.yaml` - Model deployment details
- `ingress-services-consolidated.yaml` - Ingress rules reference
- `deploy/k3s/bases/openwebui/openwebui-config-seed.json` - Open WebUI seed configuration

---

**Version**: 1.0
**Last Updated**: 2025-11-18
**Status**: ✅ Production Ready
