---
title: "Cluster Status Report — 2025-11-10"
summary: "Original Fluxibri K3s + KubeAI status snapshot prior to Axera deactivation."
updated: 2025-11-10
---

## Fluxibri Cluster Status & Infrastructure

**Current Version:** K3s Production Cluster with KubeAI + Experimental Petals
**Last Updated:** 2025-11-10
**Status:** ✅ Operational | ⚠️ HA Improvements Needed

---

## 🎯 Quick Status

| Component | Status | Notes |
|-----------|--------|-------|
| **K3s Cluster** | ✅ Running | 3 nodes ready (1 master, 2 workers) |
| **GPU Inference** | ✅ Operational | AMD RX 7900 XTX 20GB VRAM |
| **KubeAI Models** | ✅ Deployed | Qwen2.5-14B, Qwen2.5-7B, Qwen2.5-3B |
| **OpenWebUI** | ✅ Running | Chat interface accessible |
| **N8N** | ✅ Running | Workflow automation active |
| **ComfyUI** | ✅ Running | Image generation ready |
| **High Availability** | ⚠️ **NEEDS ATTENTION** | Single replicas, node-bound storage |

**Quick Access:**

- OpenWebUI: `http://openwebui.fluxibri.lan:30551` or `http://192.168.1.220:30551`
- N8N: `http://n8n.fluxibri.lan:30551` or `http://192.168.1.220:30551`
- ComfyUI: `http://comfyui.fluxibri.lan:30551` or `http://192.168.1.220:30551`
- Grafana: `http://192.168.1.13:30090` (admin / Ham2025c0deA1)

---

## 🖥️ Current Infrastructure

### Cluster Nodes

| Node | IP | Role | Hardware | K3s Status | Workloads |
|------|-----|------|----------|------------|-----------|
| **raspillm8850** | 192.168.1.13 | Master | ARM Cortex-A76, 8GB RAM | ✅ Ready | Control plane, Grafana, N8N |
| **codeai-fluxibriserver** | 192.168.1.215 | GPU Worker | x86_64, 48GB RAM, AMD RX 7900 XTX 20GB | ✅ Ready | vLLM models, ComfyUI, OpenWebUI |
| **pi-worker-1** | 192.168.1.220 | Worker | ARM, RAM unknown | ✅ Ready | Prometheus, Ollama models |
| **codeaijetson-desktop** | 192.168.1.155 | Edge (pending) | ARM Cortex-A57, 8GB RAM, Tegra Orin | ⚠️ Not joined | Available for edge inference |
| **codeai-thinkpad-x1-carbon-5th** | 192.168.1.37 | Control | x86_64 | ❌ NotReady | To be removed from cluster |

### GPU Resources

**Primary GPU:** AMD Radeon RX 7900 XTX

- **VRAM:** 20GB GDDR6
- **Location:** FluxibriServer (192.168.1.215)
- **K3s Detection:** ✅ Detected as `amd.com/gpu: 2`
- **Driver:** ROCm (AMD's CUDA equivalent)
- **Workloads:** vLLM inference, ComfyUI image generation

**Integrated GPU:** AMD Raphael (iGPU)

- **VRAM:** 512MB
- **Usage:** System graphics only

### Deployed Models

**Production Models (via KubeAI):**

| Model | Size | Backend | Purpose | Status |
|-------|------|---------|---------|--------|
| qwen2.5-14b-instruct | 14B | Ollama (GPU) | Best balanced 2025 model | ✅ Deployed |
| qwen2.5-7b-instruct | 7B | Ollama (GPU) | Fast general purpose | ✅ Running |
| qwen2.5-3b-instruct | 3B | Ollama (CPU/Jetson) | Edge inference | ✅ Deployed |
| deepseek-coder-6.7b | 6.7B | Ollama | Coding specialist | ✅ Available |
| qwen2.5-0.5b-ollama | 0.5B | Ollama (CPU) | Ultra-fast responses | ✅ Running |

**Experimental (Petals P2P - to be deployed):**

- Llama-3.1-70B-Instruct (distributed across GPU + NPU + CPU)

---

## ⚠️ High Availability Status

### Current Issues

### ❌ Problem 1: Single Point of Failure

```text
Services:         replicas: 1 (no redundancy)
OpenWebUI:       1 replica (StatefulSet)
ComfyUI:         1 replica (Deployment)
N8N:             1 replica (Deployment)
```

**Impact:** When FluxibriServer went offline (GPU replacement), ALL services became unavailable.

### ❌ Problem 2: Node-Bound Storage

```text
Storage:         local-path (ReadWriteOnce)
OpenWebUI PVC:   Bound to FluxibriServer's local disk
```

**Impact:** Cannot reschedule OpenWebUI to other nodes when FluxibriServer is down (data is physically on that node).

### ❌ Problem 3: StatefulSet Behavior

```text
OpenWebUI:       StatefulSet with persistent volume
Behavior:        Waits for original node to return
```

**Impact:** StatefulSets don't automatically failover to other nodes with local storage.

### Why This Matters

**Kubernetes clusters should maintain availability!** The current configuration violates HA best practices:

1. **No Redundancy:** Single replicas mean zero fault tolerance
2. **Local Storage:** PVCs bound to specific nodes prevent pod migration
3. **No Pod Distribution:** Multiple replicas could land on same node

**Result:** One node failure = complete service outage (unacceptable for production)

---

## 🎯 HA Fix Plan (Documented)

### Quick Overview

| Solution | Effort | Benefit | Status |
|----------|--------|---------|--------|
| **Option A: Add Replicas** | 30 min | Quick fix for stateless services | 📋 Documented |
| **Option B: Distributed Storage** | 2-4 hours | Full HA for all services | 📋 Documented |
| **Option C: Hybrid (Recommended)** | 1 hour | Cost-effective, good enough | 📋 **RECOMMENDED** |

### Option C: Hybrid Approach (Recommended)

**What we'll do:**

1. **Scale stateless services to 2 replicas** with anti-affinity
   - ComfyUI: 2 replicas (spread across nodes)
   - N8N: Change strategy to RollingUpdate

2. **Add simple NFS for OpenWebUI**
   - Deploy NFS server on master node (192.168.1.13)
   - Migrate OpenWebUI to NFS storage (ReadWriteMany)
   - Scale OpenWebUI to 2 replicas

3. **Add pod disruption budgets**
   - Prevent accidental disruption of critical services

**Benefits:**

- ✅ Quick to implement (1 hour)
- ✅ Cost-effective (no new hardware)
- ✅ Good enough for most failures
- ✅ Chat history preserved on OpenWebUI

**Limitations:**

- ⚠️ NFS server on master node is still single point of failure
- ⚠️ For true enterprise HA, need Longhorn or Ceph (Option B)

**Implementation Guide:** See [`HA_FIX_PLAN.md`](../../HA_FIX_PLAN.md)

---

## 📋 Immediate Action Items

### Priority 0: Fix Critical Issues (From Audit)

1. **Remove ThinkPad from cluster**

   ```bash
   kubectl drain codeai-thinkpad-x1-carbon-5th --ignore-daemonsets --delete-emptydir-data
   kubectl delete node codeai-thinkpad-x1-carbon-5th
   ```

2. **Remove duplicate Prometheus stack**

   ```bash
   # Keep prometheus namespace, remove monitoring namespace
   helm uninstall monitoring -n monitoring
   kubectl delete namespace monitoring
   ```

3. **Document pi-worker-1**
   - Establish SSH access
   - Document hardware specs
   - Label node appropriately

### Priority 1: Implement HA (Option C)

**Time Estimate:** 1 hour

**Steps:**

1. Scale ComfyUI and N8N (10 min)
2. Add anti-affinity rules (10 min)
3. Set up NFS on master node (20 min)
4. Migrate OpenWebUI to NFS (20 min)

**Guide:** [`HA_FIX_PLAN.md`](../../HA_FIX_PLAN.md)

### Priority 2: Join Jetson Orin Nano

**Time Estimate:** 10 minutes

```bash
# On Jetson
ssh codeaijetson@192.168.1.155
bash /tmp/join_k3s_cluster.sh

# From control node
kubectl label node codeaijetson-desktop node.fluxibri.dev/type=edge
kubectl label node codeaijetson-desktop node.fluxibri.dev/gpu=tegra-orin
```

### Priority 3: Deploy Petals Experimental

**Time Estimate:** 30 minutes

```bash
# Deploy Petals P2P swarm
bash /tmp/petals_deploy_fluxibri.sh

# Test
python3 /home/codeai/fluxibri_core/test_petals_swarm.py
```

---

## 🔗 Related Documentation

**Infrastructure:**

- [`INFRASTRUCTURE_AUDIT_2025_11_10.md`](../../INFRASTRUCTURE_AUDIT_2025_11_10.md) - Complete infrastructure review
- [`CLUSTER_ARCHITECTURE.md`](../../CLUSTER_ARCHITECTURE.md) - K3s + KubeAI architecture
- [`CLUSTER_FINAL_STATUS.md`](../../CLUSTER_FINAL_STATUS.md) - Current cluster state
- [`HA_FIX_PLAN.md`](../../HA_FIX_PLAN.md) - High availability implementation

**Deployment:**

- [`DEPLOYMENT_PLAN_HYBRID.md`](../../DEPLOYMENT_PLAN_HYBRID.md) - KubeAI + Petals hybrid approach
- [`DEPLOYMENT_SUMMARY.md`](../../DEPLOYMENT_SUMMARY.md) - What was deployed today
- [`PRODUCTION_READY_DISTRIBUTED_INFERENCE.md`](../../PRODUCTION_READY_DISTRIBUTED_INFERENCE.md) - Strategy rationale

**Operations:**

- [`INFRASTRUCTURE_QUICK_REFERENCE.md`](../../INFRASTRUCTURE_QUICK_REFERENCE.md) - Quick commands
- Grafana dashboard: `http://192.168.1.13:30090`

---

## 🆘 Troubleshooting

### Issue: Can't access fluxibri.lan domains

**Root Cause:** DNS not configured for `.fluxibri.lan` TLD

#### Solution 1: Use NodePort with Host header

```bash
curl -H "Host: openwebui.fluxibri.lan" http://192.168.1.220:30551
```

#### Solution 2: Add /etc/hosts entries

```bash
# On your local machine
sudo tee -a /etc/hosts <<EOF
192.168.1.220 fluxibri.lan
192.168.1.220 openwebui.fluxibri.lan
192.168.1.220 n8n.fluxibri.lan
192.168.1.220 comfyui.fluxibri.lan
EOF
```

#### Solution 3: Use IP:NodePort directly

```bash
http://192.168.1.220:30551  # Works with Host header routing via Traefik
```

### Issue: Services offline after node failure

**Root Cause:** Single replicas + local-path storage (no HA)

**Immediate Fix:** Wait for node to come back online

**Permanent Fix:** Implement HA plan (see [`HA_FIX_PLAN.md`](../../HA_FIX_PLAN.md))

### Issue: Model pods not starting

**Check GPU allocation:**

```bash
kubectl describe node codeai-fluxibriserver | grep -A 10 "Allocated resources"
```

**Check model logs:**

```bash
kubectl logs -n kubeai-system -l model=qwen2-5-14b-instruct
```

---

## 📊 Monitoring

**Grafana Dashboard:** `http://192.168.1.13:30090`

- Username: `admin`
- Password: `Ham2025c0deA1` ⚠️ **CHANGE THIS!**

**Prometheus:** Internal endpoint `prometheus-kube-prometheus-prometheus.prometheus.svc.cluster.local:9090`

**Key Metrics to Watch:**

- Node resource usage (CPU, RAM, GPU)
- Pod status and restarts
- Model inference latency
- GPU memory utilization

---

## 🚀 What's Next

**Immediate (This Week):**

1. ✅ Implement HA fixes (Option C)
2. ✅ Join Jetson Orin Nano
3. ✅ Deploy Petals experimental
4. ✅ Rotate default passwords

**Short Term (Next Week):**

1. Add GPU metrics exporter (AMD GPU monitoring)
2. Set up automated backups (Velero)
3. Add resource quotas per namespace
4. Document pi-worker-1 fully

**Medium Term (Next Month):**

1. Upgrade to distributed storage (Longhorn/Ceph) for full HA
2. Add energy-aware orchestration
3. Implement GPU auto-scaling
4. Add distributed tracing (OpenTelemetry)

---

**For complete infrastructure documentation, start here:**
**[INFRASTRUCTURE_AUDIT_2025_11_10.md](../../INFRASTRUCTURE_AUDIT_2025_11_10.md)**
