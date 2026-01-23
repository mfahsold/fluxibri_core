---
title: "Fluxibri Features & Status"
summary: "Complete feature list, deployment status, and capabilities across 7-node cluster"
updated: 2026-01-06
---

# Fluxibri Features & Current Status

**Cluster:** 7 nodes (1 CP + 6 workers), K3s 1.34.3
**Status:** Production-ready + 🔄 Active AMD64 expansion
**Last Update:** 2026-01-06

---

## 🚀 Core Features

### Distributed Inference (Exo v0.3.0)

| Feature | Status | Coverage | Notes |
|---------|--------|----------|-------|
| **Distributed P2P Models** | ✅ | 4/4 ARM64 nodes | Multi-node model sharding |
| **OpenAI-Compatible API** | ✅ | All nodes | HTTP/REST `/v1/chat/completions` |
| **73+ Models** | ✅ | Ready to load | Llama 3.x, Mistral, DeepSeek, Gemma, Phi, Qwen, etc. |
| **Model Caching** | ✅ | NFS-backed PVC | Shared across nodes |
| **GPU Acceleration** | ✅ | Jetson Orin only | NVIDIA Tegra CUDA (50-150 tok/s with GPU) |
| **CPU Inference** | ✅ | All nodes | Fallback for non-GPU nodes (10-50 tok/s) |
| **AMD64 Support** | 🔄 | In progress | Native build on codeai-esprimo-q958 (ETA: +20 min) |

**Performance:**
- ARM64 nodes: 50-120 tok/s (CPU)
- Jetson GPU: 75-150 tok/s (NVIDIA CUDA)
- Distributed: P2P model sharding for large models

---

### Web Search (MCP SearXNG)

| Feature | Status | Details |
|---------|--------|---------|
| **Web Search Tool** | ✅ | `web_search` — query local SearXNG (70+ engines) |
| **Search Health** | ✅ | `search_health` — service status + engine count |
| **Local Processing** | ✅ | No external API calls (privacy-first) |
| **70+ Engines** | ✅ | Google, DDG, Wikipedia, arXiv, GitHub, Stack Overflow, PyPI, etc. |
| **Rate Limiting** | ✅ | 100 req/min per client (Traefik middleware) |
| **Configuration** | ✅ | VSCode, Claude, Cursor examples in `examples/` |

**Performance:**
- Latency: 2-8s typical (SearXNG aggregation)
- Max timeout: 30s
- Payload: 5-20 KB per result

---

### MCP Servers (Model Context Protocol)

| Server | Status | Pods | Purpose |
|--------|--------|------|---------|
| **mcp-filesystem** | ✅ | 2/2 | File read/write/list/delete |
| **mcp-fetch** | ✅ | 3/3 | HTTP GET/POST/HEAD requests |
| **mcp-git** | ✅ | 2/2 | Git clone/status/log/commit |
| **mcp-searxng** | ✅ | 2/2 | Web search (local SearXNG) |
| **mcp-sqlite** | ✅ | 1/1 | Database queries + schema |
| **mcp-router** | ✅ | 2/2 | Stdio proxy for routing |

**Connectivity:**
- Transport: stdio (JSON-RPC over pipes)
- Clients: VSCode Copilot, Claude (Cline), Cursor, Continue.dev
- Configuration examples: All in `examples/` directory

---

### Monitoring & Energy (Prometheus + Kepler)

| Component | Status | Metrics |
|-----------|--------|---------|
| **Prometheus** | ✅ | All endpoints scraped; 15-day retention |
| **Grafana** | ✅ | Dashboards: CPU, RAM, disk, network |
| **Kepler** | ✅ | Per-pod energy tracking (eBPF) |
| **Audit Logging** | ✅ | Security events logged |

**Data:**
- CPU: 3-8% baseline, 84% peak
- RAM: 27% average, ~4.3 GB used
- Disk: <30% most nodes, 70% peak (models cache)

---

### Security & Compliance

| Feature | Status | Details |
|---------|--------|---------|
| **Pod Security Standards** | ✅ | Restricted profile enforced |
| **RBAC** | ✅ | Role-based access control |
| **Network Policies** | ✅ | Zero-trust (gradual enablement) |
| **TLS** | ✅ | Registry + Traefik (self-signed) |
| **Non-root Pods** | ✅ | Default UID 1000 |
| **GDPR Compliance** | ✅ | Local-first (no external data egress) |

---

### Infrastructure (K3s)

| Component | Status | Details |
|-----------|--------|---------|
| **K3s** | ✅ | v1.34.3+k3s1 (all nodes) |
| **containerd** | ✅ | 2.1.5-k3s1 |
| **CoreDNS** | ✅ | Cluster DNS (2/2 pods) |
| **Traefik** | ✅ | Ingress controller (2/2 pods) |
| **Registry** | ✅ | Private Docker registry (TLS) |
| **Storage** | ✅ | NFS-backed PVCs for models |

---

## 📊 Cluster Capacity

### Node Inventory

| Hostname | Arch | CPU | RAM | Status | Exo |
|----------|------|-----|-----|--------|-----|
| **raspillm8850** (CP) | ARM64 | 4 | 8GB | ✅ Ready | ✅ Running |
| **pi-worker-1** | ARM64 | 4 | 8GB | ✅ Ready | ✅ Running |
| **codeai-thinkpad** | ARM64 | 8 | 32GB | ✅ Ready | ✅ Running |
| **codeaijetson** | ARM64 | 8 | 8GB | ✅ Ready | ✅ GPU Ready |
| **codeai-esprimo-q958** | AMD64 | 8 | 32GB | ✅ Ready | 🔄 Building |
| **codeai-fluxibriserver** | AMD64 | 8 | 32GB | ✅ Ready | ⏳ Pending |
| **codeai-worker-amd64** | AMD64 | 4 | 16GB | ✅ Ready | ⏳ Pending |

**Summary:**
- **All 7 nodes:** Ready + healthy
- **ARM64 (4 nodes):** Exo running ✅
- **AMD64 (3 nodes):** Waiting for native build 🔄

---

## 🔧 Deployment Status

### Services Running

```
✅ ~88 pods total (with monitoring)
├─ exo-node (4/4 ARM64) → Inference
├─ mcp-* (11/11) → Model Context Protocol
├─ prometheus (1/1) → Metrics
├─ grafana (1/1) → Dashboards
├─ kepler (7/7) → Energy monitoring
├─ traefik (2/2) → Ingress
├─ registry (1/1) → Docker images
└─ searxng (1/1) → Search backend
```

### Current Builds

| Build | Status | Node | ETA |
|-------|--------|------|-----|
| **Exo AMD64 native** | 🔄 In progress | codeai-esprimo-q958 (<NFS_SERVER_IP>) | ~10-15 min |

Once complete:
1. Image pushed to registry: `registry.registry.svc.cluster.local:5000/exo:prod-amd64-native-20260106`
2. DaemonSet updated (no affinity constraint)
3. Pods deploy to all 7 nodes
4. **7/7 Exo nodes online** ✅

---

## 📚 Documentation

### Quick Links

| Document | Purpose | Audience |
|----------|---------|----------|
| [ARCHITECTURE.md](ARCHITECTURE.md) | Cluster topology, services, APIs | All |
| [Search Endpoint Usage](docs/2_how-to/use/Search_Endpoint_Usage_Guide.md) | Quick start, parameters | Developers |
| [Search Endpoint Deployment](docs/2_how-to/deploy/Search_Endpoint_Deployment.md) | Setup, scaling, manifests | Operators |
| [Exo AMD64 Constraint](docs/3_reference/Exo_AMD64_Build_Constraint.md) | Why native build needed, details | Engineers |
| [Search Integration README](docs/2_how-to/deploy/Search_Integration_README.md) | Hub doc, navigation | All |

---

## 🚦 Known Issues & TODOs

### Active Work
- [ ] **AMD64 Exo Build:** Native build in progress on codeai-esprimo-q958 (ETA: 10-15 min)
- [ ] **DaemonSet Rollout:** Once image ready, deploy to 3 AMD64 nodes

### Completed (This Session)
- [x] ARM64 Exo deployment (4/4 nodes) ✅
- [x] Harmony vocab caching (EmptyDir solution) ✅
- [x] Search endpoint documentation consolidation ✅
- [x] Architecture & constraint documentation ✅
- [x] Configuration examples (VSCode, Claude, Cursor) ✅

### Future Enhancements
- [ ] ReadinessProbes: Enable HTTP `/health` once available
- [ ] Horizontal scaling: Add GPU workers
- [ ] CGpu integration: Cloud GPU burst
- [ ] Model hot-reload: Dynamic model loading
- [ ] Multi-arch builds: Combined AMD64+ARM64 manifest

---

## 📈 Roadmap

### Phase 1: AMD64 Expansion (This Week)
```
✅ ARM64 Exo running (4/4 nodes)
🔄 Native AMD64 build (in progress)
⏳ Deploy to 3 AMD64 nodes
  → Goal: 7/7 nodes running Exo
```

### Phase 2: Scaling (Next Month)
```
⏳ Horizontal scaling (more pods per node)
⏳ GPU acceleration (AMD, NVIDIA)
⏳ ReadinessProbes (health checks)
```

### Phase 3: Cloud Integration (Future)
```
⏳ CGpu integration (cloud burst)
⏳ Hybrid local+cloud inference
⏳ Cost optimization (cloud vs local)
```

---

## 🔗 Quick Commands

### Check Cluster Health
```bash
kubectl get nodes -L kubernetes.io/arch
kubectl get pods -A --no-headers | wc -l
curl http://<EXO_API_IP>:52415/v1/models | jq '.data | length'
```

### Monitor AMD64 Build
```bash
ssh <user>@<NFS_SERVER_IP> "tail -20 /tmp/exo-build-amd64.log"
```

### Deploy AMD64 Build (Once Ready)
```bash
kubectl set image daemonset/exo-node -n kubeai-system \
  exo=registry.registry.svc.cluster.local:5000/exo:prod-amd64-native-20260106
kubectl rollout status daemonset/exo-node -n kubeai-system
```

### Test Exo API
```bash
curl http://<EXO_API_IP>:52415/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello"}]}'
```

---

**Status:** 4/7 nodes active (57%), AMD64 expansion in progress
**Next Update:** Upon AMD64 build completion (~30 min from start)

