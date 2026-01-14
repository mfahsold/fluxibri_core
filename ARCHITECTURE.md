---
title: "Fluxibri Architecture & Cluster State"
summary: "Single source of truth: 8-node K3s cluster, Exo v0.3.0 distributed inference, MCP servers, monitoring stack"
updated: 2026-01-06
version: "1.0.0"
---

# Fluxibri Architecture & Cluster State

> Note: Live cluster state (nodes, IPs, endpoints) is maintained in deploy/k3s/CLUSTER_STATE.md. This document focuses on conceptual architecture; do not use it as a status source.

**Last Updated:** 2026-01-06
**Status:** Production-ready (4/4 ARM64 Exo nodes Running; 3/3 AMD64 nodes awaiting nightly Rust fix)
**Cluster:** 8 nodes (1 CP + 7 workers), K3s 1.34.3, containerd 2.1.5

---

## 📊 Cluster Topology

### Physical Layout (8 Nodes)

| Hostname | Role | Arch | IP | OS | Status | Exo |
|----------|------|------|----|----|--------|-----|
| **raspillm8850** | Control Plane + Worker | ARM64 | 192.168.1.12 | Debian 13 | Ready ✅ | ✅ Running |
| **pi-worker-1** | Worker | ARM64 | 192.168.1.17 | Debian 13 | Ready ✅ | ✅ Running |
| **codeai-thinkpad-t14s-gen-6** | Worker | ARM64 | 192.168.1.237 | Ubuntu 24.04 | Ready ✅ | ✅ Running |
| **codeaijetson-desktop** | Worker | ARM64 | 192.168.1.15 | Ubuntu 22.04 | Ready ✅ | ✅ Running |
| **codeai-esprimo-q958** | Worker | AMD64 | 192.168.1.157 | Ubuntu 24.04 | Ready ✅ | ❌ Excluded* |
| **codeai-fluxibriserver** | Worker | AMD64 | 192.168.1.16 | Ubuntu 24.04 | NotReady | ❌ Excluded* |
| **codeai-worker-amd64** | Worker | AMD64 | 192.168.1.37 | Ubuntu 24.04 | SchedulingDisabled | ❌ Excluded* |
| **codeai** | Worker | AMD64 | 192.168.1.240 | Ubuntu 24.04 | Ready ✅ | ❌ Excluded* |

**\* AMD64 nodes excluded from Exo due to Rust nightly QEMU build limitation (see [Exo AMD64 Constraint](docs/3_reference/Exo_AMD64_Build_Constraint.md))**

### Resource Summary

```
Total Capacity:
  CPU:    32+ cores (4x ARM + 12x AMD64 cores)
  RAM:    128+ GB
  Storage: 2+ TB aggregate

Current Usage (Jan 2026):
  CPU:    3-8% baseline, 84% peak (GPU inference)
  RAM:    27% (4.3 GB / 16 GB cluster total)
  Disk:   70% peak (control plane models cache), <30% others
```

---

## 🏗️ Architecture (DRY - Single Diagram)

```
┌─────────────────────────────────────────────────────────────────┐
│                      K3s Cluster (8 nodes)                       │
│                                                                   │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Service Mesh (Networking)                               │    │
│  │  • Traefik Ingress (TLS, rate limit, buffering)         │    │
│  │  • Netbird Mesh VPN (private, secure)                   │    │
│  │  • zrok Tunnel (public access, optional)                │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Inference Layer (Exo Distributed P2P)                   │    │
│  │                                                           │    │
│  │  DaemonSet: exo-node (ARM64 only, 4 nodes)              │    │
│  │  ├─ Node 1: raspillm8850 (192.168.1.12)   ✅ Running   │    │
│  │  ├─ Node 2: pi-worker-1 (192.168.1.17)    ✅ Running   │    │
│  │  ├─ Node 3: codeai-thinkpad (192.168.1.237) ✅ Running │    │
│  │  └─ Node 4: codeaijetson (192.168.1.15)   ✅ Running   │    │
│  │                                                           │    │
│  │  API: http://exo-api:80 (ClusterIP)                     │    │
│  │  Models: 73+ (Llama 3.x, Mistral, DeepSeek, Gemma, etc) │    │
│  │  Model Cache: Shared NFS PVC (shared-models-cache)      │    │
│  │  Harmony Vocab: EmptyDir cache (per-pod)                │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Data & Search Layer (LanceDB, SearXNG)                  │    │
│  │                                                           │    │
│  │  • LanceDB: In-process embeddings (no external DB)      │    │
│  │  • SearXNG: Local web search (70+ engines)              │    │
│  │  • OpenAI Harmony: Token encoding (cached at build)     │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ MCP Servers (Model Context Protocol)                    │    │
│  │                                                           │    │
│  │  • mcp-filesystem (2/2 pods): File operations           │    │
│  │  • mcp-fetch (3/3 pods): HTTP requests                  │    │
│  │  • mcp-git (2/2 pods): Git operations                   │    │
│  │  • mcp-searxng (2/2 pods): Web search                   │    │
│  │  • mcp-sqlite (1/1 pod): Database queries               │    │
│  │  • mcp-router (2/2 pods): Stdio proxy                   │    │
│  │                                                           │    │
│  │  Transport: stdio (JSON-RPC over pipes)                 │    │
│  │  Clients: VSCode Copilot, Claude (Cline), Cursor        │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Monitoring & Energy (Prometheus, Grafana, Kepler)       │    │
│  │                                                           │    │
│  │  • Prometheus: 15-day retention, all endpoints scraped   │    │
│  │  • Grafana: Dashboards (CPU, RAM, disk, power)          │    │
│  │  • Kepler: Per-pod energy tracking (eBPF)               │    │
│  │  • Tekton: CI/CD pipeline (optional)                    │    │
│  │  • Audit Logging: Security events                       │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Core Infrastructure (K3s, Networking, Storage)          │    │
│  │                                                           │    │
│  │  • CoreDNS: Cluster DNS                                 │    │
│  │  • Registry: Private (registry.registry.svc.cluster.local:5000, TLS)           │    │
│  │  • PersistentVolumes: NFS (models cache, data)          │    │
│  │  • Pod Security: Restricted, RBAC enabled               │    │
│  │  • Network Policies: Zero-trust (gradual enablement)    │    │
│  └─────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────┘
```

---

## 🚀 Core Services Status

| Service | Namespace | Replicas | Status | Purpose |
|---------|-----------|----------|--------|---------|
| **exo-node** | exo-system | 4/4 | ✅ Running | Distributed inference (ARM64 only) |
| **exo-api** | exo-system | 4/4 | ✅ Running | OpenAI-compatible API endpoint |
| **traefik** | kube-system | 2/2 | ✅ Running | Ingress controller (TLS, routing) |
| **prometheus** | monitoring | 1/1 | ✅ Running | Metrics collection (15d retention) |
| **grafana** | monitoring | 1/1 | ✅ Running | Dashboards (CPU, RAM, energy) |
| **kepler** | kepler | 8/8 | ✅ Running | Energy monitoring (all nodes) |
| **coredns** | kube-system | 2/2 | ✅ Running | Cluster DNS |
| **registry** | registry | 1/1 | ✅ Running | Private Docker registry (TLS) |
| **mcp-filesystem** | default | 2/2 | ✅ Running | File operations (stdio MCP) |
| **mcp-fetch** | default | 3/3 | ✅ Running | HTTP requests (stdio MCP) |
| **mcp-git** | default | 2/2 | ✅ Running | Git operations (stdio MCP) |
| **mcp-searxng** | default | 2/2 | ✅ Running | Web search (stdio MCP) |
| **searxng** | search | 1/1 | ✅ Running | Search engine backend |

**Total:** ~88 pods running (full stack with monitoring), all healthy ✅

---

## 📡 API Endpoints

### Exo Inference (OpenAI-Compatible)

**Internal (ClusterIP):**
```
http://exo-api.exo-system:80/v1/chat/completions
http://exo-api.exo-system:80/v1/models
```

**Via Traefik Ingress:**
```
https://exo.fluxibri.lan/v1/chat/completions
https://exo.fluxibri.lan/v1/models
```

**Direct Node IP (for testing):**
```
http://192.168.1.237:52415/v1/chat/completions
http://192.168.1.237:52415/v1/models
```

### MCP Search Endpoints

**Configuration Examples:**
- VSCode: [`examples/vscode-copilot-mcp-fluxibri-search.json`](examples/vscode-copilot-mcp-fluxibri-search.json)
- Claude: [`examples/cline-mcp-fluxibri-search.json`](examples/cline-mcp-fluxibri-search.json)
- Cursor: [`examples/cursor-mcp-fluxibri-search.json`](examples/cursor-mcp-fluxibri-search.json)

**Tools:**
- `web_search`: Query the local SearXNG engine (70+ aggregated engines)
- `search_health`: Check SearXNG service status

---

## 🔧 Deployment Strategy

### Build & Deployment (DRY)

**Single Dockerfile for Exo (ARM64 only):**
- [`Dockerfile.exo-production`](Dockerfile.exo-production): Rust nightly + PyO3 bindings + Harmony vocab prefetch
- Build: `docker buildx build --platform linux/arm64 -t registry.registry.svc.cluster.local:5000/exo:prod-arm64-harmony-20260106 -f Dockerfile.exo-production .`
- Push: Automatic to private registry
- Rollout: `kubectl set image daemonset/exo-node exo=registry.registry.svc.cluster.local:5000/exo:prod-arm64-harmony-20260106 -n exo-system`

**Kubernetes Manifests (GitOps):**
- DaemonSet: [`deploy/k3s/exo/exo.yaml`](deploy/k3s/exo/exo.yaml) (node affinity: `kubernetes.io/arch: arm64`)
- Service: ClusterIP, ports 52415 (HTTP) + 50051 (gRPC) + 5678 (Discovery UDP)
- InitContainers: setup-harmony-cache, init-model-cache
- Volumes: shared-models-cache (NFS), harmony-cache (EmptyDir), GPU/device mounts

**MCP Servers (Kustomize):**
- Deployment: [`deploy/k3s/core/mcp-servers/`](deploy/k3s/core/mcp-servers/)
- Build: `bash deploy/k3s/core/mcp-servers/build-all-mcp-servers.sh`
- Multi-arch: linux/amd64 + linux/arm64 via BuildKit

---

## 📊 Performance Baselines (Jan 2026)

### Cluster Metrics

| Metric | Baseline | Peak | Notes |
|--------|----------|------|-------|
| **CPU Usage** | 3-8% | 84% | GPU inference on Jetson Orin |
| **Memory** | 27% (4.3 GB) | ~30% | Exo pods: 259-701 MB each |
| **Disk** | <30% avg | 70% peak | Control plane models cache |
| **Network Latency** | <2ms | - | Local LAN |
| **Pod Count** | ~60 | - | All healthy, no evictions |

### Exo Performance

| Metric | ARM64 | Notes |
|--------|-------|-------|
| **Inference Latency** | 50-150 tok/s | CPU baseline; Jetson Orin adds GPU support |
| **Model Count** | 73 | Llama 3.x, Mistral, DeepSeek R1, Gemma2, Phi-4, Qwen 2.5, etc. |
| **Node Count** | 4/7 | ARM64 only (AMD64 awaiting fix) |
| **Distributed** | ✅ | P2P model sharding across nodes |

### Search Endpoints

| Metric | Value | Notes |
|--------|-------|-------|
| **Latency** | 2-8s | SearXNG aggregates 70+ engines |
| **Rate Limit** | 100 req/min | Per client, via Traefik middleware |
| **Payload** | 5-20 KB | Per result |
| **Engines** | 70+ | Google, DDG, Wikipedia, arXiv, GitHub, Stack Overflow, PyPI, etc. |

---

## 🔒 Security & Compliance

- ✅ **Pod Security Standards:** Restricted profile enforced cluster-wide
- ✅ **RBAC:** Role-based access control enabled
- ✅ **Network Policies:** Zero-trust (gradual enablement)
- ✅ **TLS:** Registry and Traefik use self-signed certificates (TLS-enabled)
- ✅ **Audit Logging:** Security events logged
- ✅ **Non-root Pods:** Default UID 1000 (non-privileged)
- ✅ **GDPR Compliance:** Local-first (no external data egress for search)

---

## 📚 Documentation Index

### For Different Roles

**Operators/Admins:**
- [Deployment Guide](docs/2_how-to/deploy/) — Setup, scaling, troubleshooting
- [Search Endpoint Deployment](docs/2_how-to/deploy/Search_Endpoint_Deployment.md) — MCP server setup
- [Bare Metal Optimization](docs/3_reference/Bare_Metal_Optimization_Guide.md) — Hardware tuning

**Developers:**
- [Search Endpoint Usage](docs/2_how-to/use/Search_Endpoint_Usage_Guide.md) — How to use web_search + search_health
- [MCP Search Reference](docs/3_reference/MCP_Search_Endpoint_Reference.md) — OpenAPI-style API spec
- [Exo AMD64 Build Constraint](docs/3_reference/Exo_AMD64_Build_Constraint.md) — Why AMD64 excluded, workarounds

**Architects:**
- **ARCHITECTURE.md** (this file) — Cluster topology, services, APIs
- [AGENTS.md](AGENTS.md) — Agent guidelines, integration patterns
- [CHANGELOG.md](CHANGELOG.md) — Version history and breaking changes

### Quick Reference

| Topic | File | Purpose |
|-------|------|---------|
| Exo Inference | [docs/2_how-to/deploy/](docs/2_how-to/deploy/) | Setup, API testing, troubleshooting |
| Search Endpoints | [docs/2_how-to/use/Search_Endpoint_Usage_Guide.md](docs/2_how-to/use/Search_Endpoint_Usage_Guide.md) | Quick start, parameters, examples |
| MCP Servers | [docs/3_reference/MCP_Search_Endpoint_Reference.md](docs/3_reference/MCP_Search_Endpoint_Reference.md) | Server deployment, scaling |
| AMD64 Limitation | [docs/3_reference/Exo_AMD64_Build_Constraint.md](docs/3_reference/Exo_AMD64_Build_Constraint.md) | Why 3 nodes excluded, timeline |
| Build System | [Dockerfile.exo-production](Dockerfile.exo-production) | Source of truth for Exo image |
| Kubernetes Manifests | [deploy/k3s/](deploy/k3s/) | All K3s deployments (GitOps) |

---

## 🔄 Operational Workflows

### Deploy Exo Update

```bash
# Build new image (ARM64 only)
docker buildx build --platform linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/exo:prod-arm64-YYYYMMDD \
  -f Dockerfile.exo-production \
  --push .

# Deploy to cluster
kubectl set image daemonset/exo-node -n exo-system \
  exo=registry.registry.svc.cluster.local:5000/exo:prod-arm64-YYYYMMDD

# Verify
kubectl get pods -n exo-system -l app=exo -o wide
kubectl logs -n exo-system -l app=exo --tail=50
```

### Test Exo API

```bash
# List models
curl http://192.168.1.237:52415/v1/models

# Simple chat
curl -X POST http://192.168.1.237:52415/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.2-3b",
    "messages": [{"role": "user", "content": "Hello"}],
    "max_tokens": 100
  }'
```

### Troubleshoot Pod Crash

```bash
# Check pod status
kubectl describe pod exo-node-xxxxx -n exo-system

# View logs
kubectl logs exo-node-xxxxx -n exo-system --all-containers=true

# Check node health
kubectl top nodes
kubectl top pods -n exo-system -l app=exo
```

---

## 🚀 Known Limitations & Future Work

### Current Constraints

| Item | Status | Impact | Timeline |
|------|--------|--------|----------|
| **AMD64 Exo Support** | ❌ Blocked | 3/8 nodes (38%) cannot run Exo | TBD (awaiting Rust nightly QEMU fix or Exo stable Rust support) |
| **GPU Acceleration (AMD64)** | ❌ N/A | No GPU on AMD64 worker nodes | N/A |
| **Stable Rust Build** | ❌ Not available | Exo pyo3 0.27.2 requires nightly | Depends on upstream (Exo, pyo3) |
| **Harmony Vocab Offline** | ⚠️ Workaround | Prefetch at build; runtime cache via EmptyDir | Acceptable (first inference downloads, subsequent cached) |

### Future Improvements

- [ ] **AMD64 Native Build:** Setup x86_64 buildkit agent for native compilation (no QEMU cross-compile)
- [ ] **Exo Stable Rust Support:** Track Exo releases for stable Rust compatibility
- [ ] **ReadinessProbes:** Enable HTTP `/health` checks once endpoint is available
- [ ] **Horizontal Scaling:** Add GPU workers (NVIDIA RTX, AMD RDNA) for burst workloads
- [ ] **CGpu Integration:** Cloud GPU burst for heavy workloads (already in roadmap)
- [ ] **Model Hot-Reload:** Dynamically add/remove models without pod restart

---

## 📞 Support & Quick Help

**Issue:** Exo pods not starting
→ Check: `kubectl logs exo-node-xxx --all-containers=true` (look for Harmony vocab errors)

**Issue:** API returning 500 errors
→ Check: `kubectl get pods -n exo-system -l app=exo` (ensure all 4/4 Running)

**Issue:** Search endpoints not recognized in AI editor
→ Check: MCP server pod status `kubectl get pods -l app=mcp-searxng`

**Issue:** AMD64 node can't run Exo
→ Expected: Current limitation (documented in AMD64 Build Constraint doc)

---

## 📊 Quick Status Check

```bash
# All-in-one cluster health
kubectl get nodes -o wide && \
echo "---" && \
kubectl get pods -n exo-system -l app=exo && \
echo "---" && \
kubectl get pods -l app=mcp-searxng && \
echo "---" && \
curl -s http://192.168.1.237:52415/v1/models | jq '.data | length'
```

**Expected Output:**
```
8 nodes (all Ready)
4 exo-node pods (all Running)
2 mcp-searxng pods (all Running)
73 (available models)
```

---

**Last Sync:** 2026-01-06 (Exo rollout: 4/4 ARM64 nodes ✅, AMD64 constraint documented)
**Next Review:** 2026-02-06
**Maintainer:** Fluxibri Core Team
