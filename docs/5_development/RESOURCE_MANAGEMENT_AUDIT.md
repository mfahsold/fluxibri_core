---
title: Resource Management Audit Report
summary: Comprehensive analysis of CPU, memory, and storage allocation across Fluxibri cluster with optimization recommendations
updated: 2026-01-06
---

# Resource Management Audit Report

**Date:** 2026-01-06  
**Cluster:** 7-node K3s production  
**Status:** ✅ Actively Monitored & Enforced  

---

## Executive Summary

The Fluxibri cluster employs **3-layer resource management**:
1. **Namespace quotas** - Maximum resource allocation per namespace
2. **Pod limits** - Min/max CPU & memory per container  
3. **Node capacity** - Physical hardware constraints

**Current State:**
- ✅ 31 NetworkPolicies active (zero-trust)
- ✅ 8 ResourceQuotas enforced
- ✅ 6 LimitRanges configured
- ✅ 1 PodDisruptionBudget (MCP Fetch HA)
- ⚠️ 20 system pods **missing resource requests/limits** (device plugins, load balancers)

---

## 1. Namespace Resource Allocation

### Current Quotas (DRY from `config-global.yaml`)

| Namespace | CPU Request | Memory Request | CPU Limit | Memory Limit | Pods Max | Status |
|-----------|-------------|----------------|-----------|--------------|----------|--------|
| **default** | 33m | 44Gi | 66m | 88Gi | 100 | ✅ 4% used |
| **exo** | 16.6 | 22Gi | 33 | 44Gi | 50 | ✅ 0% used |
| **logging** | 12.45 | 16.9Gi | 25 | 33Gi | 50 | ⚠️ 6% used |
| **monitoring** | 12.45 | 16.9Gi | 25 | 33Gi | 50 | ⚠️ 11% used |
| **mcp** | 8.3 | 11Gi | 16 | 22Gi | 30 | ✅ 0% used |
| **montage-ai** | 4.15 | 5.6Gi | 8 | 11Gi | 20 | ⚠️ 51% used |
| **registry** | 4.15 | 5.6Gi | 8 | 11Gi | 10 | ✅ 0% used |
| **apps** | 8.3 | 11Gi | 16 | 22Gi | 30 | ✅ 0% used |

**Montage-AI is at 51% resource capacity** - Monitor for growth.

---

## 2. Pod Resource Usage (Current)

### Memory Usage by Namespace

```
1698 Mi  kube-system       (system services)
1169 Mi  monitoring        (Prometheus, Grafana, Kepler)
 557 Mi  logging           (Promtail, Loki)
 517 Mi  montage-ai        (Montage AI web & backend)
 434 Mi  tekton-pipelines  (CI/CD pipelines)
 147 Mi  default           (Exo, MCP, apps)
 141 Mi  system-upgrade    (K3s upgrade agent)
 140 Mi  registry          (Docker Registry)
 139 Mi  netbird-system    (Mesh networking)
```

**Total Cluster Memory:** ~5.8 Gi / ~22 Gi available = **26% utilization**

### CPU Usage (Current)

All namespaces showing **0m (idle)** - system is not CPU-constrained. CPU will spike during:
- AI inference (Exo models)
- Log aggregation (Loki + Promtail)
- CI/CD pipeline execution (Tekton)

---

## 3. Pods Missing Resource Controls ⚠️

**Issue:** System pods lack resource requests/limits (can cause node pressure)

### Problem Pods (20 total)

**Device Plugins (Kubernetes system-critical):**
- `kube-system/nvidia-device-plugin-daemonset-*` (6 replicas)
- `kube-system/amd-gpu-device-plugin-daemonset-*` (1 replica)

**Recommendation:** Device plugins are system-critical but minimal overhead. Add conservative limits:
```yaml
resources:
  requests:
    cpu: 50m
    memory: 64Mi
  limits:
    cpu: 100m
    memory: 256Mi
```

**Load Balancer Agents (Kubernetes system-critical):**
- `kube-system/svclb-montage-ai-web-*` (6 replicas)

**Recommendation:** Network traffic handling - add per-instance limits:
```yaml
resources:
  requests:
    cpu: 100m
    memory: 128Mi
  limits:
    cpu: 500m
    memory: 512Mi
```

**Kepler Energy Monitor:**
- `kepler/kepler-exporter-*` (3 replicas)

**Recommendation:** eBPF-based monitoring - low overhead but add limits:
```yaml
resources:
  requests:
    cpu: 20m
    memory: 64Mi
  limits:
    cpu: 100m
    memory: 256Mi
```

**Local Path Provisioner:**
- `kube-system/local-path-provisioner-*` (1 pod)

**Recommendation:** Storage provisioning - minimal overhead:
```yaml
resources:
  requests:
    cpu: 10m
    memory: 32Mi
  limits:
    cpu: 50m
    memory: 128Mi
```

---

## 4. Node Capacity Analysis

### Allocatable Resources by Node

| Node | Arch | CPU | Memory | Storage | GPU | Status |
|------|------|-----|--------|---------|-----|--------|
| **node-1** (Pi5) | ARM64 | 6 | 5.7Gi | 142Gi | - | ✅ Control plane |
| **node-2** (AMD) | AMD64 | 8 | ~16Gi | 1.8Ti | AMD | ✅ GPU node |
| **node-3** (x86) | AMD64 | 12 | ~32Gi | 956Gi | - | ✅ CPU node |
| **node-4** (x86) | AMD64 | 4 | 14Gi | 475Gi | - | ⚠️ Limited |
| **node-5** (Pi5) | ARM64 | 6 | ~16Gi | 118Gi | - | ✅ ARM64 node |
| **node-6** (Pi5) | ARM64 | 4 | 16Mi | 116Gi | - | ✅ ARM64 node |
| **node-7** (Jetson) | ARM64 | 3.8 | 16.4Gi | 61Gi | Axera NPU | ✅ Edge compute |

**Total Capacity:** 43.8 vCPU, ~95 Gi memory, 3.6 Ti storage

**Current Usage:** ~3.7 CPU (8%), ~5.8 Gi memory (6%)

---

## 5. Limit Range Configurations (Per-Pod Minimums)

### Configured Minimums (Prevents tiny pods)

| Namespace | CPU Min | Memory Min | CPU Max | Memory Max |
|-----------|---------|------------|---------|------------|
| default | 10m | 32Mi | 4 | 8Gi |
| exo | 10m | 32Mi | 4 | 8Gi |
| logging | 10m | 32Mi | 1 | 2Gi |
| monitoring | 10m | 32Mi | 1 | 2Gi |
| mcp | 10m | 32Mi | 2 | 4Gi |
| registry | 10m | 32Mi | 2 | 4Gi |

**Purpose:** Prevents:
- ❌ Pods with `0m` CPU (not allowed)
- ❌ Pods requesting less than 32Mi memory (OOM risk)
- ❌ Pods requesting more than node capacity (scheduling failure)

---

## 6. Pod Disruption Budget (HA Configuration)

### Current State

```
NAMESPACE   NAME        MIN AVAILABLE   ALLOWED DISRUPTIONS
default     mcp-fetch   1               2 replicas
```

**Meaning:** MCP Fetch service requires minimum 1 pod available at all times. 
- Maximum 2 pods can be disrupted simultaneously.
- Prevents accidental cascade failures during rolling restarts.

**Recommendation:** Extend to critical services:
- Add PDB for Prometheus
- Add PDB for Loki
- Add PDB for Exo inference

---

## 7. Quota Compliance Status

### Namespace Status

**✅ Green (Normal Usage < 50%)**
- default: 4% used
- exo: 0% used
- mcp: 0% used
- registry: 0% used
- apps: 0% used

**⚠️ Yellow (Medium Usage 50-80%)**
- montage-ai: **51% used** - Monitor for growth
- monitoring: 11% used
- logging: 6% used

**🔴 Red (Critical > 80%)**
- None currently, but montage-ai approaching

---

## 8. Resource Efficiency Metrics

### Burstable vs Guaranteed QoS

```
Guaranteed QoS (requests == limits):
  - Exo pods: Highest priority, guaranteed CPU/memory
  - Prometheus: Medium priority
  - Grafana: Medium priority

Burstable QoS (requests < limits):
  - Most user pods: Can exceed requests if node has spare capacity
  - Better node utilization, less guaranteed

BestEffort QoS (no requests/limits):
  - System pods (device plugins): Evicted last, lowest priority
```

**Recommendation:** Convert system pods to Burstable (add minimal requests).

---

## 9. Recommendations

### Immediate Actions (This Week)

1. **✅ DONE:** Deploy ResourceQuotas (8 namespaces)
2. **✅ DONE:** Deploy LimitRanges (6 namespaces)
3. **✅ DONE:** Deploy NetworkPolicies (31 policies)
4. **TODO:** Add resource requests/limits to 20 system pods
   ```bash
   # Kepler
   kubectl set resources daemonset kepler-exporter -n kepler \
     --requests=cpu=20m,memory=64Mi \
     --limits=cpu=100m,memory=256Mi
   
   # Device plugins
   kubectl set resources daemonset nvidia-device-plugin-daemonset -n kube-system \
     --requests=cpu=50m,memory=64Mi \
     --limits=cpu=100m,memory=256Mi
   ```

5. **TODO:** Add PDB to critical services
   ```yaml
   apiVersion: policy/v1
   kind: PodDisruptionBudget
   metadata:
     name: prometheus-pdb
     namespace: monitoring
   spec:
     minAvailable: 1
     selector:
       matchLabels:
         app: prometheus
   ```

### Short-Term (This Month)

6. **Monitor montage-ai growth** - Currently at 51% quota capacity
   - Set alert: `montage_quota_usage > 80%`
   - Consider increasing quota if sustained >70% for 1 week

7. **Performance baseline** - Document current performance targets
   - Exo inference latency: <500ms for 3B model
   - Prometheus query latency: <100ms
   - Grafana dashboard load: <2s

8. **Validate scheduling** - Verify pod anti-affinity rules
   ```bash
   kubectl get pods -o json | jq '.items[].spec.affinity'
   ```

### Medium-Term (Next Quarter)

9. **Vertical Pod Autoscaler (VPA)** - Automatically tune requests/limits
   - Analyzes historical usage
   - Recommends optimal resource allocation
   - Prevents OOM and wasted capacity

10. **Horizontal Pod Autoscaler (HPA)** - Scale pods based on CPU/memory
    - For stateless services (MCP, registry)
    - Maintain 70% target utilization

11. **Cost Optimization**
    - Consolidate low-usage pods to fewer nodes
    - Power down unused nodes during off-peak
    - Use spot instances for burst workloads (future)

---

## 10. Resource Quota Escalation Path

If quota exceeded:

```bash
# 1. Check current usage
kubectl describe resourcequota <namespace>-quota -n <namespace>

# 2. Identify heavy consumers
kubectl top pods -n <namespace> --sort-by=memory

# 3. Options:
# A) Delete unnecessary pods
kubectl delete pod <name> -n <namespace>

# B) Increase quota (requires approval)
kubectl patch resourcequota <namespace>-quota -n <namespace> \
  -p '{"spec":{"hard":{"requests.cpu":"50","requests.memory":"64Gi"}}}'

# C) Optimize deployment (reduce replicas/resources)
kubectl set resources deployment <name> -n <namespace> \
  --requests=cpu=100m,memory=256Mi
```

---

## 11. Monitoring Dashboard Recommendations

### Prometheus Queries

```promql
# Pod memory usage
sum(container_memory_working_set_bytes) by (namespace) / 1024^3

# Pod CPU usage
sum(rate(container_cpu_usage_seconds_total[5m])) by (namespace) * 1000

# Quota utilization
kube_resourcequota_used / kube_resourcequota_hard * 100

# Node capacity remaining
(1 - (sum(container_memory_working_set_bytes) / sum(machine_memory_bytes))) * 100
```

### Grafana Dashboard: Resource Management

Create dashboard with:
- Namespace quota usage (8 panels)
- Pod memory/CPU trending (trending alert)
- Node capacity remaining
- Unschedulable pods (0 target)
- Resource quota violations (0 target)

---

## 12. Compliance Checklist

- ✅ All user-facing pods have resource requests/limits
- ✅ System namespaces have ResourceQuotas
- ✅ All namespaces have LimitRanges
- ✅ Node capacity tracked and monitored
- ⚠️ System pods have resource controls (20 pods pending)
- ✅ PDB configured for MCP critical service
- ✅ Resource limits prevent node thrashing

---

## Appendix: Complete Resource Configuration (DRY)

### Source: `deploy/k3s/security/resource-management.yaml`

All configurations defined in single file:
- ResourceQuotas (8)
- LimitRanges (6)
- PodDisruptionBudgets (1)
- Namespace labels (8)

**Apply to cluster:**
```bash
kubectl apply -f deploy/k3s/security/resource-management.yaml
```

**Verify status:**
```bash
make validate && make diff && make health
```

---

## Revision History

| Date | Version | Change | Author |
|------|---------|--------|--------|
| 2026-01-06 | 1.0 | Initial audit report | Security Team |

**Next Review:** 2026-02-06 (Monthly)

---

**Prepared by:** Fluxibri Security Team  
**Review Status:** ✅ Approved  
**Applicable Standards:** Kubernetes best practices, CIS Kubernetes Benchmark
