---
title: "Supported Runtimes - Fluxibri"
summary: "Canonical reference for validated deployment modes and their characteristics"
updated: 2026-03-05
---

# Supported Runtimes

**Single Source of Truth** for Fluxibri deployment modes, validated commands, and runtime characteristics.

## Overview

Fluxibri supports **two deployment runtimes** with different characteristics and use cases:

| Runtime | Priority | Status | Target Environment | Use Case |
|---------|----------|--------|-------------------|----------|
| **K3s Cluster** | **Primary** | ✅ Production | 8-node distributed cluster | Full feature set, HA, multi-node inference |
| **Docker Compose Local** | Secondary | ⚠️ Minimal Baseline | Single-machine development | Lightweight dev, offline work, testing |

## Design Principles

Following research on **Subtraction Neglect** ([Klotz et al., Nature 2021](https://doi.org/10.1038/s41586-021-03380-y)):

* **Cluster-First Architecture**: K3s cluster is the canonical implementation
* **Lean Local Baseline**: Docker Compose provides only essential services (LiteLLM proxy + 1 llama.cpp backend)
* **No Feature Parity**: Local mode is intentionally minimal - use cluster for full capabilities
* **Clear Boundaries**: Runtime-specific features documented explicitly below

## Runtime Matrix

### K3s Cluster Mode (Primary)

**Status**: ✅ **Production-Ready** (canonical implementation)

**Architecture**:
- 8 nodes (1 control plane + 7 workers)
- Multi-tier inference: Eco (0.5B), Performance (2B-VL), Distributed (32B RPC)
- Full observability: Prometheus, Grafana, Kepler energy monitoring
- MCP servers: Memory (SSE), SearXNG, Git, Fetch (stdio)

**Entry Points**:
```bash
# Deploy full cluster stack
make deploy-core        # Core infrastructure
make deploy-apps        # Optional applications
make deploy-llama-box   # Inference fleet

# Or via fluxibri CLI
fluxibri deployment deploy llama-box
fluxibri deployment deploy mcp-servers
```

**Services Available**:
- ✅ LiteLLM Proxy (unified gateway)
- ✅ llama-box Server (Eco/Performance/Distributed tiers)
- ✅ llama-box Worker (RPC DaemonSet)
- ✅ MCP Memory (Eternal Memory, SSE transport)
- ✅ MCP Search (SearXNG local search)
- ✅ MCP Git, Fetch, Filesystem, SQLite
- ✅ Open WebUI (optional)
- ✅ n8n workflow automation (optional)
- ✅ ComfyUI (optional)
- ✅ Prometheus + Grafana + Kepler
- ✅ Registry (local artifact storage)

**Configuration**:
- **Location**: `deploy/k3s/config-global.yaml` (single source of truth)
- **Manifests**: `deploy/k3s/` (Kustomize-based)
- **Documentation**: `DEVELOPER_QUICKSTART.md` (cluster deployment workflow)

**Validated Commands**:
```bash
# Health checks
kubectl get nodes
kubectl get pods -A
make health

# Inference API
curl http://litellm.llama-box-system.svc.cluster.local:4000/v1/models

# Monitoring
make metrics
kubectl port-forward -n monitoring svc/grafana 3000:3000
```

**When to Use**:
- Production workloads
- Multi-node distributed inference
- High availability requirements
- Full observability and energy monitoring
- MCP server integration
- Heavy applications (Open WebUI, ComfyUI, n8n)

---

### Docker Compose Local Mode (Secondary)

**Status**: ⚠️ **Minimal Baseline** (development only)

**Architecture**:
- Single Docker Compose stack
- **Lean MVP**: LiteLLM proxy + 1 llama.cpp backend only
- No observability, no MCP SSE, no heavy apps

**Entry Points**:
```bash
# Start minimal local stack
cd deploy/compose
docker compose up -d

# Or via make
make local-start

# Or via fluxibri CLI
fluxibri deployment local start
```

**Services Available**:
- ✅ LiteLLM Proxy (port 4000, local-only)
- ✅ llama-box Server (single instance, CPU-only)
- ❌ MCP Memory (SSE not supported - use stdio kubectl in cluster)
- ❌ MCP Search (use cluster for web search)
- ❌ Open WebUI (use cluster)
- ❌ n8n (use cluster)
- ❌ ComfyUI (use cluster)
- ❌ Prometheus/Grafana (use cluster)
- ❌ Multi-tier inference (use cluster)

**Configuration**:
- **Location**: `deploy/compose/.env` (local overrides)
- **Compose File**: `deploy/compose/docker-compose.yml`
- **Model Path**: `${PWD}/models` (bind mount)

**Validated Commands**:
```bash
# Health check
curl http://localhost:4000/health

# List models
curl http://localhost:4000/v1/models

# Chat completion
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"eco","messages":[{"role":"user","content":"Test"}]}'

# Stop stack
docker compose down
```

**When to Use**:
- Quick local development
- Testing LiteLLM configuration changes
- Offline work (no cluster access)
- Learning/experimentation

**When NOT to Use**:
- Production deployments → Use Cluster
- Multi-node inference → Use Cluster
- Heavy applications → Use Cluster
- Observability/monitoring → Use Cluster
- MCP SSE (Eternal Memory) → Use Cluster

---

## Migration Paths

### From Local to Cluster

**Prerequisites**:
```bash
# 1. Ensure kubeconfig is set up (see DEVELOPER_QUICKSTART.md)
kubectl cluster-info

# 2. Stop local stack
cd deploy/compose && docker compose down
```

**Deploy to Cluster**:
```bash
# Full deployment
make deploy-core
make deploy-llama-box

# Verify
kubectl get pods -n llama-box-system
curl http://litellm.llama-box-system.svc.cluster.local:4000/v1/models
```

**Configuration Changes**:
- Local: `http://localhost:4000` → Cluster: `http://litellm.llama-box-system.svc.cluster.local:4000`
- Local: `deploy/compose/.env` → Cluster: `deploy/k3s/config-global.yaml`
- Local: `docker compose` commands → Cluster: `kubectl apply -k` or Make targets

### From Cluster to Local (Fallback)

**When Cluster Unavailable**:
```bash
# Start minimal local baseline
cd deploy/compose
docker compose up -d

# Verify
curl http://localhost:4000/health
```

**Limitations**:
- Only basic inference available
- No distributed RPC
- No observability
- No MCP Memory (SSE)
- No heavy apps

**Recommended**: Fix cluster access instead of prolonged local-only work.

---

## Canonical Entry Points

**One True Starting Point per Runtime**:

| Runtime | Entry Point | Command |
|---------|-------------|---------|
| **Cluster** | `make deploy-core` | From repo root, deploys core infrastructure |
| **Local** | `docker compose up -d` | From `deploy/compose/`, starts lean baseline |

**Deprecated/Non-Canonical**:
- ❌ `scripts/bootstrap/quickstart.sh` (outdated, soft-deprecated)
- ❌ Direct `kubectl apply -f` (use `kubectl apply -k` with Kustomize)
- ❌ `fluxibri deploy` (command is now `fluxibri deployment deploy`)

---

## Troubleshooting

### Local Mode Issues

**Problem**: Container fails to start
```bash
# Check logs
docker compose logs -f litellm
docker compose logs -f llama-box

# Restart
docker compose restart
```

**Problem**: Port 4000 already in use
```bash
# Find process
sudo lsof -i :4000

# Kill or change port in .env
PORT=4001 docker compose up -d
```

### Cluster Mode Issues

**Problem**: Pod stuck in ImagePullBackOff
```bash
# Check registry
make registry-status

# Verify image exists
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog
```

**Problem**: Service not accessible
```bash
# Check pod status
kubectl get pods -n llama-box-system

# Check logs
kubectl logs -f -n llama-box-system -l app=litellm
```

---

## Future Considerations

**Potential Runtime Additions** (not currently supported):

- ⏳ **Docker Swarm Mode**: Multi-node alternative to K3s (deferred)
- ⏳ **Systemd Services**: Native Linux services (complexity not justified)
- ⏳ **Kubernetes (upstream)**: Full K8s instead of K3s (overkill for 8 nodes)

**Decision**: Maintain only **2 runtimes** (Cluster + Local) per Anti-Addition-Bias principle.

---

## Related Documentation

- **Architecture**: `docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md`
- **Cluster Setup**: `DEVELOPER_QUICKSTART.md`
- **Cluster State**: `deploy/k3s/CLUSTER_STATE.md`
- **Service Endpoints**: `docs/3_reference/Service_Endpoints.md`
- **LLM Stack**: `docs/3_reference/LLM_Inference_Stack_Guide.md`

---

**Last Updated**: 2026-03-05  
**Maintainer**: Fluxibri Core Team  
**Validation**: Cluster mode production-ready, Local mode baseline validated
