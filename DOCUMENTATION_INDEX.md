# Fluxibri Documentation Index

**Last Updated:** 2025-11-18
**Status:** Production K3s Cluster with KubeAI

---

## 🎯 Start Here

> Prefer a shorter navigation? The canonical docs landing page now lives
> at [`docs/index.md`](docs/index.md). This file is kept for folks who
> rely on the legacy index.

**New to Fluxibri?** Start with these documents in order:

1. **[README.md](./README.md)** - Project overview and quick start
2. **[CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md)** - Current cluster state and access
3. **[INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md)** - Detailed infrastructure review

**Need a fast start?**
- Quick tutorial → [docs/1_tutorials/quickstart_tldr.md](docs/1_tutorials/quickstart_tldr.md)
- Full setup → [docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md](docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md)

**Experiencing issues?**
- Service outages → [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#-troubleshooting)
- High availability → [HA_FIX_PLAN.md](./HA_FIX_PLAN.md)
- DNS/access issues → [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#issue-cant-access-fluxibri-lan-domains)

**Need IDE integration?**
- Quick setup → [docs/testing/CLINE_QUICKSTART.md](docs/testing/CLINE_QUICKSTART.md)
- Full reference (VS Code + MCP) → [docs/testing/CLINE_COMPLETE_SETUP_GUIDE.md](docs/testing/CLINE_COMPLETE_SETUP_GUIDE.md)

---

## 📚 Infrastructure Documentation

### Current State (November 2025)

| Document | Purpose | Status |
|----------|---------|--------|
| **[CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md)** | Current cluster state, access URLs, troubleshooting | ✅ Up-to-date |
| **[INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md)** | Complete infrastructure audit, issues, recommendations | ✅ Complete |
| **[CLUSTER_FINAL_STATUS.md](./CLUSTER_FINAL_STATUS.md)** | Node inventory, connectivity, critical issues | ✅ Updated |
| **[CLUSTER_ARCHITECTURE.md](./CLUSTER_ARCHITECTURE.md)** | K3s + KubeAI + vLLM architecture | ✅ Updated |
| **[HA_FIX_PLAN.md](./HA_FIX_PLAN.md)** | High availability implementation guide | ✅ Complete |

### Deployment Guides

| Document | Purpose | Status |
|----------|---------|--------|
| **[DEPLOYMENT_PLAN_HYBRID.md](./DEPLOYMENT_PLAN_HYBRID.md)** | Production KubeAI + Experimental Petals strategy | ✅ Complete |
| **[DEPLOYMENT_SUMMARY.md](./DEPLOYMENT_SUMMARY.md)** | What was deployed on 2025-11-10 | ✅ Current |
| **[PRODUCTION_READY_DISTRIBUTED_INFERENCE.md](./PRODUCTION_READY_DISTRIBUTED_INFERENCE.md)** | Strategy rationale and hardware analysis | ✅ Complete |
| **[docs/how-to/comfyui_Infrastructure_as_Code_Guide.md](docs/how-to/comfyui_Infrastructure_as_Code_Guide.md)** | Declarative ComfyUI deployment (KEDA + PVC workflow) | ✅ New |
| **[docs/how-to/Service_Configuration_Automation.md](docs/how-to/Service_Configuration_Automation.md)** | Unified automation plan for KubeAI, n8n, ComfyUI | ✅ New |
| **[HETEROGENEOUS_SWARM_DESIGN.md](./HETEROGENEOUS_SWARM_DESIGN.md)** | Original P2P distributed design (reference) | 📋 Reference |
| **[docs/how-to/deploy/K3s_Worker_Node_Setup.md](docs/how-to/deploy/K3s_Worker_Node_Setup.md)** | Add additional Raspberry Pi / workstation workers to the K3s/KubeAI cluster | ✅ Updated |

### Quick Reference

| Document | Purpose | Status |
|----------|---------|--------|
| **[INFRASTRUCTURE_QUICK_REFERENCE.md](./INFRASTRUCTURE_QUICK_REFERENCE.md)** | Quick deploy commands, common tasks | ✅ Updated |
| **[ABSOLUTE_FILE_PATHS_REFERENCE.md](./ABSOLUTE_FILE_PATHS_REFERENCE.md)** | File structure reference | ✅ Current |

---

## 🏗️ Architecture Documentation

### Production Architecture (K3s + KubeAI)

```
User → Traefik Ingress → Service (OpenWebUI/N8N/ComfyUI)
                              ↓
                        KubeAI Orchestrator
                              ↓
                ┌─────────────┼─────────────┐
                ▼             ▼             ▼
            vLLM (GPU)   Ollama (CPU)   Ollama (Edge)
         FluxibriServer  Pi Workers    Jetson (pending)
```

**Key Documents:**
- [CLUSTER_ARCHITECTURE.md](./CLUSTER_ARCHITECTURE.md) - Full architecture
- [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#%EF%B8%8F-current-infrastructure) - Current hardware
- [docs/architecture/Service_Coordination_Playbook.md](docs/architecture/Service_Coordination_Playbook.md) - Resource guardrails for KubeAI, n8n, ComfyUI

### Experimental Architecture (Petals P2P)

```
Llama-3.1-70B Model (80 transformer blocks)
              ↓
    ┌─────────┼─────────┐
    ▼         ▼         ▼
 GPU (20)  NPU (15)  CPU (45)  ← Heterogeneous nodes
FluxibriSrv Jetson  Pi workers
```

**Key Documents:**
- [DEPLOYMENT_PLAN_HYBRID.md](./DEPLOYMENT_PLAN_HYBRID.md#phase-4-deploy-petals-experimental-environment) - Petals setup
- [HETEROGENEOUS_SWARM_DESIGN.md](./HETEROGENEOUS_SWARM_DESIGN.md) - Original design

---

## 🔧 Operations

### Daily Operations

**Check cluster health:**
```bash
kubectl get nodes
kubectl get pods -A
```

**Monitor services:**
- Grafana: `http://192.168.1.13:30090`
- Prometheus: `kubectl port-forward -n prometheus svc/prometheus-kube-prometheus-prometheus 9090:9090`

**Restart services:**
```bash
kubectl rollout restart deployment/<name> -n kubeai-system
```

**See:** [INFRASTRUCTURE_QUICK_REFERENCE.md](./INFRASTRUCTURE_QUICK_REFERENCE.md#%EF%B8%8F-common-tasks)

### Troubleshooting

**Common Issues:**
1. Services offline → [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#-troubleshooting)
2. Can't access fluxibri.lan → [DNS/hosts configuration](./CLUSTER_STATUS_README.md#issue-cant-access-fluxibrilandomains)
3. Pod stuck pending → [Check node resources](./CLUSTER_STATUS_README.md#issue-model-pods-not-starting)

**See:** [INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md#5-immediate-action-plan-priority-order) for action plan

---

## 📋 Task Lists & Roadmaps

### Immediate Actions (This Week)

From [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#-immediate-action-items):

**Priority 0: Critical Fixes**
1. Remove ThinkPad from cluster
2. Remove duplicate Prometheus
3. Document pi-worker-1

**Priority 1: High Availability**
- Implement HA fixes (1 hour) - [HA_FIX_PLAN.md](./HA_FIX_PLAN.md)

**Priority 2: Expand Cluster**
- Join Jetson Orin Nano
- Deploy Petals experimental

### Backlog Documents

| Document | Purpose | Status |
|----------|---------|--------|
| **[DEVELOPMENT_BACKLOG.md](./DEVELOPMENT_BACKLOG.md)** | Prioritized development tasks | 📋 Active |
| **[IMPLEMENTATION_ROADMAP.md](./docs/archive/implementations/IMPLEMENTATION_ROADMAP.md)** | Week-by-week implementation plan | 📋 Reference |
| **[TODO.md](./TODO.md)** | General task list | 📋 Active |

---

## 🔬 Technical Deep Dives

### Infrastructure Analysis

| Document | Topic | Audience |
|----------|-------|----------|
| **[INFRASTRUCTURE_AUDIT_2025_11_09.md](./INFRASTRUCTURE_AUDIT_2025_11_09.md)** | Initial audit | DevOps |
| **[INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md)** | Updated audit with HA analysis | DevOps |
| **[INFRASTRUCTURE_CONSOLIDATION_SUMMARY.md](./INFRASTRUCTURE_CONSOLIDATION_SUMMARY.md)** | Consolidation decisions | Architecture |
| **[SERVICES_INTEGRATION_AUDIT_COMPLETE.md](./SERVICES_INTEGRATION_AUDIT_COMPLETE.md)** | Service integration audit | DevOps |

### Strategy Documents

---

## 🗂 Legacy llm-d References

Legacy design/test plans that still mention the llm-d gateway live under
[docs/legacy/llm-d/README.md](docs/legacy/llm-d/README.md). Use that
index when you need to trace historical behavior, and prefer the KubeAI
guides (`docs/technical/guides/HTTP_BACKEND_ORCHESTRATION_STRATEGY.md`,
`docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md`) for current work.

| Document | Topic | Status |
|----------|-------|--------|
| **[PRODUCTION_READY_DISTRIBUTED_INFERENCE.md](./PRODUCTION_READY_DISTRIBUTED_INFERENCE.md)** | Why not Petals for production | ✅ Current |
| **[HETEROGENEOUS_SWARM_DESIGN.md](./HETEROGENEOUS_SWARM_DESIGN.md)** | Original heterogeneous design | 📋 Reference |
| **Duale Inferenz-Backend-Strategie** | Dual-strategy rationale (German) | 📋 In docs/ |

---

## 📊 Monitoring & Metrics

### Available Dashboards

**Grafana:** `http://192.168.1.13:30090`
- Username: `admin`
- Password: `Ham2025c0deA1` ⚠️ **CHANGE THIS!**

**Prometheus Queries:**
```promql
# GPU memory usage
vllm_gpu_cache_usage_perc

# Model inference latency (P95)
histogram_quantile(0.95, sum by (model) (rate(vllm_time_to_first_token_seconds_bucket[5m])))

# Node resource usage
node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes
```

**See:** [INFRASTRUCTURE_QUICK_REFERENCE.md](./INFRASTRUCTURE_QUICK_REFERENCE.md#-key-metrics-copy-paste-into-prometheus)

---

## 🗺️ Documentation by Audience

### For Operators

**Daily tasks:**
1. [INFRASTRUCTURE_QUICK_REFERENCE.md](./INFRASTRUCTURE_QUICK_REFERENCE.md)
2. [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md)

**Incident response:**
1. [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#-troubleshooting)
2. [INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md#6-testing--validation-checklist)

### For Architects

**System design:**
1. [CLUSTER_ARCHITECTURE.md](./CLUSTER_ARCHITECTURE.md)
2. [PRODUCTION_READY_DISTRIBUTED_INFERENCE.md](./PRODUCTION_READY_DISTRIBUTED_INFERENCE.md)
3. [HA_FIX_PLAN.md](./HA_FIX_PLAN.md)

**Decision rationale:**
1. [INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md)
2. [DEPLOYMENT_PLAN_HYBRID.md](./DEPLOYMENT_PLAN_HYBRID.md)

### For Developers

**Getting started:**
1. [README.md](./README.md)
2. [AGENTS.md](./AGENTS.md) - AI assistant guidelines
3. [DEVELOPMENT_BACKLOG.md](./DEVELOPMENT_BACKLOG.md)

**Code structure:**
1. [ABSOLUTE_FILE_PATHS_REFERENCE.md](./ABSOLUTE_FILE_PATHS_REFERENCE.md)
2. Package docs in `pkg/*/doc.go`

---

## 🔄 Document Maintenance

### When to Update

**After cluster changes:**
- Update [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md)
- Update [CLUSTER_FINAL_STATUS.md](./CLUSTER_FINAL_STATUS.md)

**After adding nodes:**
- Update [CLUSTER_ARCHITECTURE.md](./CLUSTER_ARCHITECTURE.md)
- Update node inventory tables

**After service deployments:**
- Update [DEPLOYMENT_SUMMARY.md](./DEPLOYMENT_SUMMARY.md)
- Update access URLs in [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md)

**After incidents:**
- Document in [INFRASTRUCTURE_AUDIT](./INFRASTRUCTURE_AUDIT_2025_11_10.md) appendix
- Update troubleshooting guides

---

## 📞 Support

**Issue type → Document:**
- Service outage → [CLUSTER_STATUS_README.md](./CLUSTER_STATUS_README.md#-troubleshooting)
- Architecture question → [CLUSTER_ARCHITECTURE.md](./CLUSTER_ARCHITECTURE.md)
- HA concerns → [HA_FIX_PLAN.md](./HA_FIX_PLAN.md)
- General help → [README.md](./README.md)

**Monitoring:**
- Grafana: `http://192.168.1.13:30090`
- Prometheus: Internal cluster endpoint

---

## 📝 Document Status Legend

- ✅ **Up-to-date** - Current, accurate information
- 📋 **Active** - Being updated regularly
- 📚 **Reference** - Historical or background information
- ⚠️ **Outdated** - Needs updating
- 🚧 **In Progress** - Being written

---

**Last Documentation Update:** 2025-11-10
**Next Review:** After HA implementation (1 week)
