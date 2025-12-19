---
title: "INFRASTRUCTURE INDEX"
summary: "INFRASTRUCTURE INDEX documentation for Fluxibri."
updated: 2025-12-19
---

# Fluxibri Infrastructure Documentation Index

**Last Updated**: 2025-11-09
**Status**: Complete Infrastructure as Code ✅
**Audience**: DevOps engineers, infrastructure maintainers, operations teams

---

## 📋 Quick Navigation

### 🚀 **Getting Started** (New to Fluxibri infrastructure?)
1. [K3s Cluster Setup](./K3s_Production_Deployment_Guide.md) - Single-node K3s baseline
2. [Worker Node Setup](./K3s_Worker_Node_Setup.md) - Multi-node worker configuration
3. [Platform Services Overview](./Fluxibri_Platform_Services_Overview.md) - Architecture overview

### 📊 **Monitoring & Observability** (NEW - Phase 2.1 Infrastructure Audit)
1. [Prometheus Stack Deployment](./Prometheus_Stack_Deployment.md) ⭐ **NEW**
   - Complete IaC setup with Helm
   - Grafana dashboards
   - AlertManager routing
   - Troubleshooting guide

2. [KubeAI Models Configuration](../../../deploy/k3s/kubeai-models-optimized.yaml) ⭐ **NEW**
   - vLLM model deployments
   - KV-cache optimization (PrefixHash)
   - Autoscaling policies
   - Performance metrics

3. [Ingress Configuration](../../../deploy/k3s/ingress-services-consolidated.yaml) ⭐ **NEW**
   - DNS-based service routing
   - HTTPS with Let's Encrypt
   - CoreDNS integration
   - Multi-service ingress rules

### ⚙️ **Configuration Management**
1. [Environment Configuration Guide](../../2_how-to/guides/Config_Pattern_Comparison.md)
   - Configuration hierarchy (.env → .env.local → ENV)
   - DRY principles (Phase 1.1 completed)
   - New variables added in Phase 1.2

2. [.env.example](../../../.env.example) - Complete environment variables
   - High-level service URLs (NEW)
   - Ollama coding model configuration (NEW)
   - REGISTRY configuration (critical for multi-node)

### 🔧 **Model Deployment**
1. [KubeAI CPU Worker Setup](./KubeAI_CPU_Worker_Setup.md)
   - CPU-based vLLM inference
   - Model serving architecture
   - Resource planning

2. [Add Second Worker Node](./Add_Second_Pi5_to_KubeAI_Cluster.md)
   - Multi-node cluster scaling
   - Service discovery
   - Load balancing

### 🎯 **Optimization Guides**
1. [KubeAI Optimization Summary](./KUBEAI_OPTIMIZATION_FINAL_SUMMARY.md)
   - Performance tuning
   - PrefixHash caching
   - Autoscaling configuration
   - Monitoring dashboard setup

2. [Hybrid Worker Setup](./HYBRID_WORKER_README.md)
   - Multi-backend inference
   - Axera NPU integration
   - Task routing

### 🛠️ **Advanced Topics**
1. [Hybrid Worker Testing Guide](./HYBRID_WORKER_TESTING_GUIDE.md)
   - Test plan execution
   - Performance benchmarks
   - Debugging procedures

2. [Axera NPU Integration](./Fluxibri_Axera_Hybrid_Worker.md)
   - AX8850 NPU configuration
   - Hardware-specific optimization
   - Driver setup

3. [External Storage Setup](./External_Storage_Setup_Plan.md)
   - NFS/SMB configuration
   - Model cache persistence
   - Multi-node storage

4. [Development Environment](./Dev_Environment_Test_Plan.md)
   - Testing procedures
   - Integration tests
   - Performance validation

---

## 📁 Infrastructure as Code Artifacts

### **Helm Charts & Values Files**

| File | Purpose | Status |
|------|---------|--------|
| [`prometheus-stack-values.yaml`](../../../deploy/k3s/prometheus-stack-values.yaml) | Prometheus+Grafana+AlertManager Helm values | ✅ Complete (Phase 2.1) |
| [`kubeai-values-open-webui-enhanced.yaml`](../../../deploy/k3s/kubeai-values-open-webui-enhanced.yaml) | KubeAI Helm chart values | ✅ Existing |
| [`kubeai-cpu-models.yaml`](../../../deploy/k3s/kubeai-cpu-models.yaml) | CPU-optimized model deployments | ✅ Existing |

### **Kubernetes Manifests**

| File | Purpose | Status |
|------|---------|--------|
| [`kubeai-models-optimized.yaml`](../../../deploy/k3s/kubeai-models-optimized.yaml) | vLLM models (7B, 14B, 35B) with optimization | ✅ NEW (Phase 2.2) |
| [`ingress-services-consolidated.yaml`](../../../deploy/k3s/ingress-services-consolidated.yaml) | Unified ingress for all services | ✅ NEW (Phase 2.3) |
| [`coredns-custom.yaml`](../../../deploy/k3s/coredns-custom.yaml) | CoreDNS custom domain (.fluxibri.lan) | ✅ Existing |
| [`kubeai-prometheus-rules.yaml`](../../../deploy/k3s/kubeai-prometheus-rules.yaml) | Alert rules for KubeAI models | ✅ Existing |
| [`ingress-openwebui.yaml`](../../../deploy/k3s/ingress-openwebui.yaml) | Open WebUI ingress | ✅ Existing |
| [`ingress-grafana.yaml`](../../../deploy/k3s/ingress-grafana.yaml) | Grafana ingress | ✅ Existing |

### **Docker Compose**

| File | Purpose | Status |
|------|---------|--------|
| [`docker-compose.yml`](../../../deploy/compose/docker-compose.yml) | Single-host development stack | ✅ Existing |
| [`docker-compose.override.yml`](../../../deploy/compose/docker-compose.override.yml) | Local development overrides | ✅ Existing |

---

## 🏗️ Architecture Diagrams

### **Multi-Node Infrastructure**

```
┌─────────────────────────────────────────────────────────────┐
│                    K3s Cluster (192.168.1.0/24)             │
│                                                              │
│  ┌──────────────────────────────────┐  ┌────────────────┐   │
│  │ Coordinator (192.168.1.12)       │  │ Worker         │   │
│  │ - K3s Master + Traefik           │  │ (192.168.1.215)│   │
│  │ - KubeAI Gateway                 │  │ - K3s Node     │   │
│  │ - Prometheus Stack               │  │ - vLLM Pods    │   │
│  │ - Grafana                        │  │                │   │
│  │ - Open WebUI                     │  │                │   │
│  │ - Redis (coordinator)            │  │ (more workers) │   │
│  │ - Orchestrator                   │  │                │   │
│  │ - Retriever                      │  │                │   │
│  │ - Registry (5000)                │  │                │   │
│  └──────────────────────────────────┘  └────────────────┘   │
│           │                                    │              │
│           └────────────────────────────────────┘              │
│              Internal Service Discovery                      │
└─────────────────────────────────────────────────────────────┘
          │
          │ Ingress (Traefik)
          │
    ┌─────┴──────────────────────────────────────┐
    │                                             │
    ▼                                             ▼
https://kubeai.fluxibri.lan          https://grafana.fluxibri.lan
https://prometheus.fluxibri.lan     https://openwebui.fluxibri.lan
```

### **KubeAI Model Gateway Architecture**

```
Client Request (OpenAI-compatible API)
    │
    ▼
┌─────────────────────────────────┐
│  KubeAI Gateway Service         │
│  - Load balancing               │
│  - Request routing              │
│  - Rate limiting                │
└─────────────────────────────────┘
    │
    ├─────────────────┬──────────────┬──────────────┐
    │                 │              │              │
    ▼                 ▼              ▼              ▼
┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐
│ Qwen 7B  │  │ Qwen 14B │  │Command-R │  │(More)    │
│(Small)   │  │(Big)     │  │35B(Micro)│  │Models    │
│vLLM Pod  │  │vLLM Pod  │  │vLLM Pod  │  │          │
│Port 8000 │  │Port 8001 │  │Port 8002 │  │Port 8003+│
└──────────┘  └──────────┘  └──────────┘  └──────────┘
```

### **Monitoring Stack**

```
Applications                  Collection                    Visualization
(K3s, vLLM, nodes)           (Prometheus)                  (Grafana)
    │                            │                             │
    ├─ kubelet                   ├─ Scrape (30s)              ├─ Dashboard
    ├─ vLLM /metrics             ├─ ServiceMonitor            ├─ Alerts
    ├─ Node Exporter             ├─ PodMonitor               ├─ Datasources
    ├─ Kube-State-Metrics        ├─ PrometheusRule           └─ Explore
    └─ Custom apps               │
                                 └─ 15 days retention (PVC)
```

---

## 🔄 Infrastructure Audit Phases (2025-11-09)

### **Phase 1: Configuration Standardization** ✅ Complete
- **1.1**: Standardize `.env.local` (corrected REGISTRY IP, removed duplicates)
- **1.2**: Expand `.env.example` with new variables (KubeAI, Prometheus, Grafana endpoints)

### **Phase 2: Infrastructure as Code** ✅ In Progress (2.1-2.3 Complete)
- **2.1**: Prometheus Stack IaC (`prometheus-stack-values.yaml` + deployment guide)
- **2.2**: KubeAI Models export (`kubeai-models-optimized.yaml`)
- **2.3**: Ingress configuration (`ingress-services-consolidated.yaml`)

### **Phase 3: Documentation Synchronization** ⏳ Next
- **3.1**: Deployment guide updates (K3s pattern standardization)
- **3.2**: Architecture topology documentation
- **3.3**: Configuration management guide

### **Phase 4: Operational Excellence** ⏳ Later
- **4.1**: Drift detection script
- **4.2**: Reproducibility test harness

---

## 🔐 Security Considerations

### **TLS/HTTPS**
- [ ] Change Grafana admin password (`FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD`)
- [ ] Enable cert-manager for Let's Encrypt certificates
- [ ] Update ClusterIssuer email in `ingress-services-consolidated.yaml`
- [ ] Set `cert-manager.io/cluster-issuer: letsencrypt-prod` after testing

### **RBAC & Access Control**
- [ ] Configure Prometheus scrape authorization (optional mTLS)
- [ ] Restrict Grafana admin API access
- [ ] Set up OAuth2 Proxy for external ingress (recommended for production)

### **Registry Security**
- [ ] Change local registry credentials (if exposed)
- [ ] Use REGISTRY=192.168.1.12:5000 (not localhost:5000) in multi-node
- [ ] Consider image scanning with Trivy

---

## 📊 Key Metrics & Dashboards

### **Prometheus Metrics**
```promql
# Time-To-First-Token (TTFT) - P95 latency
histogram_quantile(0.95, sum by (model) (rate(vllm_time_to_first_token_seconds_bucket[5m])))

# Token generation throughput
sum by (model) (rate(vllm_tokens_generated_total[1m]))

# GPU memory usage
vllm_gpu_cache_usage_perc

# Cache hit rate (PrefixHash efficiency)
sum by (model) (rate(vllm_cache_hit_total[5m])) / sum by (model) (rate(vllm_cache_lookup_total[5m]))

# Request queue depth
vllm_num_requests_waiting
```

### **Grafana Dashboards** (import IDs)
- `1860`: Node Exporter Full
- `3119`: Kubernetes Cluster Monitoring
- `14891`: Prometheus Overview
- `3662`: Kubernetes Deployment Statefulset Metrics

Custom dashboards:
- KubeAI vLLM Metrics (auto-generated from rules)
- Fluxibri Infrastructure (manual dashboard TBD)

---

## 🚨 Troubleshooting Quick Links

| Issue | Solution |
|-------|----------|
| Registry push fails | Check REGISTRY env: `192.168.1.12:5000` (not localhost) |
| Prometheus scrape fails | Verify ServiceMonitor: `kubectl get servicemonitors -n monitoring` |
| Grafana datasource unavailable | Check Prometheus service: `kubectl get svc -n monitoring` |
| Ingress not working | Check Traefik: `kubectl get pod -n kube-system -l app=traefik` |
| TLS cert not issued | Check cert-manager: `kubectl logs -n cert-manager` |
| Model pod crash loop | Check resource limits: `kubectl describe pod <pod> -n kubeai-system` |

---

## 📚 Related Documentation

### **Technical Guides**
- [`Config_Pattern_Comparison.md`](../../2_how-to/guides/Config_Pattern_Comparison.md)
- [`GPU_Offload_Adreno_OpenCL_Fix.md`](../../2_how-to/guides/GPU_Offload_Adreno_OpenCL_Fix.md)
- [`Multi_Backend_Strategy.md`](../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md)

### **Audit Reports**
- [`INFRASTRUCTURE_AUDIT_2025_11_09.md`](../../../INFRASTRUCTURE_AUDIT_2025_11_09.md) - Complete analysis

### **Performance Data**
- [`KUBEAI_OPTIMIZATION_FINAL_SUMMARY.md`](./KUBEAI_OPTIMIZATION_FINAL_SUMMARY.md) - Optimization results
- [`KUBEAI_OPTIMIZATION_RECOMMENDATIONS.md`](../../../deploy/k3s/KUBEAI_OPTIMIZATION_RECOMMENDATIONS.md) - Tuning guide

---

## 🤝 Contributing to Infrastructure

### **Adding New Services**
1. Create Kubernetes manifests in `deploy/k3s/`
2. Document in this index with status badge
3. Add Prometheus ServiceMonitor for metrics
4. Add Ingress rule in `ingress-services-consolidated.yaml`
5. Document troubleshooting in relevant deployment guide

### **Updating Configuration**
1. Update `.env.example` with new variables
2. Update `.env.local` for your machine (gitignored)
3. Document in `.env.example` comments
4. Reference configuration hierarchy: ENV > .env.local > .env > defaults

---

## ✅ Deployment Checklist

Before deploying to production:

- [ ] Review security checklist (TLS, RBAC, passwords)
- [ ] Increase Prometheus retention: 30d+
- [ ] Allocate PVC storage: 50Gi+ for metrics
- [ ] Set up AlertManager routing (Slack, email, PagerDuty)
- [ ] Configure backup strategy for Grafana dashboards
- [ ] Test failover (kill pod, verify auto-recovery)
- [ ] Document runbook for common alerts

---

## 📞 Support & Escalation

**Questions about infrastructure?**
1. Check this index first
2. Review relevant deployment guide
3. Check troubleshooting section
4. Review `INFRASTRUCTURE_AUDIT_2025_11_09.md` for detailed analysis
5. Check Prometheus metrics/Grafana dashboards for health status

**Reporting Issues**
- Include: `kubectl get pod -A`, `kubectl logs <pod>`, Prometheus screenshots
- Timestamp: When did issue start?
- Context: What changed? (deployment, config, hardware?)

---

**Version**: 1.0
**Last Audit**: 2025-11-09
**Maintained By**: Infrastructure Team
**Status**: ✅ Production Ready
