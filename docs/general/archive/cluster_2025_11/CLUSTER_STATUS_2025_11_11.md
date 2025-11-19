# Fluxibri K3s Cluster Status Report
**Generated:** 2025-11-11 22:58:21  
**Cluster Version:** K3s v1.33.5+k3s1  
**KubeAI Version:** v0.22.1

---

## 📊 Executive Summary

**Cluster Health:** ✅ **STABLE** (4/4 nodes Ready)

- **Total Nodes:** 4 (1 control-plane, 3 workers)
- **GPU Resources:** 3 GPUs total (1x NVIDIA Jetson, 2x AMD RX7900)
- **Running Models:** 1/10 (qwen2-5-0-5b-ollama)
- **Pending Models:** 9 (resource constraints)
- **Storage:** 277 GiB allocated across 6 PVCs

---

## 🖥️ Node Inventory

| Node | Status | Role | Arch | CPU | RAM | GPU | GPU Type | Workload | Hardware |
|------|--------|------|------|-----|-----|-----|----------|----------|----------|
| **codeai-fluxibriserver** | ✅ Ready | worker | amd64 | 8 | 46 GB | 2x AMD | amd-rdna3 | gpu-inference | server |
| **codeaijetson-desktop** | ✅ Ready | worker | arm64 | 6 | 7 GB | 1x NVIDIA | nvidia-jetson | gpu-inference | jetson |
| **pi-worker-1** | ✅ Ready | worker | arm64 | 4 | 16 GB | - | none | cpu-inference | raspberry-pi |
| **raspillm8850** | ✅ Ready | control-plane | arm64 | 4 | 16 GB | - | none | cpu-inference | raspberry-pi |

### 🎮 GPU Resources

**NVIDIA GPUs:**
- `codeaijetson-desktop`: 1x NVIDIA (nvidia-jetson)

**AMD GPUs:**
- `codeai-fluxibriserver`: 2x AMD (amd-rdna3)

### 📈 Resource Utilization

| Node | CPU Usage | CPU % | Memory Usage | Memory % |
|------|-----------|-------|--------------|----------|
| codeai-fluxibriserver | 57m | 0% | 5.4 GiB | 11% |
| codeaijetson-desktop | 86m | 1% | 2.2 GiB | 29% |
| pi-worker-1 | 295m | 7% | 4.1 GiB | 26% |
| raspillm8850 | 265m | 6% | 6.3 GiB | 40% |

---

## 🤖 KubeAI Model Status

| Model | Replicas | Resource Profile | Status | Node |
|-------|----------|------------------|--------|------|
| qwen2-5-0-5b-ollama | 1/1 | cpu-light:1 | ✅ **Running** | pi-worker-1 |
| deepseek-coder-6-7b | 0/1 | cpu-medium:4 | ⏸ Pending | unscheduled |
| llama3-2-3b | 0/1 | cpu-medium:4 | ⏸ Pending | unscheduled |
| qwen2-5-coder-7b | 0/1 | cpu-medium:4 | ⏸ Pending | unscheduled |
| qwen2-5-0-5b-cpu | 0/0 | cpu-light:1 | ⏸ Pending | unscheduled |
| qwen2-5-14b-instruct | 0/0 | amd-gpu-rx7900:1 | ⏸ Pending | unscheduled |
| qwen2-5-3b-instruct | 0/0 | cpu:4 | ⏸ Pending | unscheduled |
| qwen2-5-7b | 0/0 | amd-gpu-rx7900:1 | ⏸ Pending | unscheduled |
| tinyllama-1-1b-cpu | 0/1 | cpu-light:1 | ⏸ Pending | unscheduled |
| tinyllama-1-1b-ollama | 0/0 | cpu-light:1 | ⏸ Pending | unscheduled |

### 📋 Model Status Summary
- ✅ **Running:** 1 model (qwen2-5-0-5b-ollama on pi-worker-1)
- ⏸ **Pending:** 9 models (resource constraints)
- ❌ **Failed:** 0 models

---

## 🔧 Service Health

### Core Services (kubeai-system namespace)

| Service | Status | Restarts | Age | Node |
|---------|--------|----------|-----|------|
| kubeai-7cb89bd74d-j4g4l | ✅ Running | 0 | 4m | codeaijetson-desktop |
| comfyui-664d8d9fd7-htthx | ✅ Running | 0 | 30h | codeai-fluxibriserver |
| open-webui-0 | ✅ Running | 0 | 44m | codeai-fluxibriserver |
| n8n-84bcf848d9-shkcd | ✅ Running | 0 | 24m | raspillm8850 |
| postgres-n8n-558bb5f58b-24lmx | ✅ Running | 2 | 6d1h | pi-worker-1 |
| searxng-6b94d58f8c-hp7nt | ✅ Running | 1 | 3d22h | pi-worker-1 |
| splash-screen-856985f87c-mjdr2 | ✅ Running | 0 | 13h | pi-worker-1 |
| mcpo-779d4db665-cvszv | ✅ Running | 9 | 5d12h | pi-worker-1 |

**Service Health:** ✅ All core services running

---

## 💾 Storage

| Namespace | PVC Name | Status | Volume | Capacity | Storage Class |
|-----------|----------|--------|--------|----------|---------------|
| kubeai-system | comfyui-custom-nodes | Bound | pvc-4b90944b... | 10 GiB | local-path |
| kubeai-system | comfyui-models | Bound | pvc-aa462147... | 200 GiB | local-path |
| kubeai-system | comfyui-output | Bound | pvc-960e2446... | 50 GiB | local-path |
| kubeai-system | n8n-pvc | Bound | pvc-0f7c5f2f... | 5 GiB | local-path |
| kubeai-system | open-webui | Bound | pvc-7d71ea7f... | 2 GiB | local-path |
| kubeai-system | postgres-n8n-pvc | Bound | pvc-e6fa7a21... | 5 GiB | local-path |

**Total Storage Allocated:** 277 GiB

---

## 🌐 Network Services

| Service | Type | Cluster IP | External IP | Ports | Age |
|---------|------|------------|-------------|-------|-----|
| kubeai | ClusterIP | 10.43.88.2 | - | 80/TCP | 7d23h |
| open-webui | ClusterIP | 10.43.124.237 | - | 8080/TCP | 7d5h |

**Ingress:** Traefik (http://fluxibri.lan) - ✅ Operational

---

## 🔍 Known Issues & Resolutions

### ✅ RESOLVED: Jetson Node Integration
- **Issue:** NVIDIA Jetson was missing from cluster (5th node expected)
- **Root Cause:** k3s-agent service failing with "Error: --token is required"
- **Resolution:** Manually created `/etc/systemd/system/k3s-agent.service.env` with K3S_URL and K3S_TOKEN
- **Status:** ✅ Jetson successfully joined cluster, NVIDIA GPU detected (nvidia.com/gpu: 1)

### ✅ RESOLVED: ThinkPad Node Instability
- **Issue:** codeai-thinkpad-x1-carbon-5th node stuck in NotReady state
- **Root Cause:** Kubelet stopped posting node status (network/power instability)
- **Resolution:** Node removed from cluster (kubectl delete node)
- **Impact:** Reduced cluster from 5 to 4 nodes (no critical workloads affected)

### ⚠️ ONGOING: Model Scheduling Constraints
- **Issue:** 9 models in Pending state due to insufficient CPU resources
- **Analysis:**
  - `cpu-medium:4` models require 4 CPU cores
  - Only amd64 nodes have sufficient CPU (codeai-fluxibriserver: 8 CPU)
  - ARM64 nodes (Pi 5, Jetson) have 4-6 CPU but constrained by other workloads
- **Recommendation:** Scale up models incrementally, test autoscaling behavior

### ✅ RESOLVED: KubeAI Controller CrashLoopBackOff
- **Issue:** Controller crashing after ConfigMap edit attempts
- **Root Cause:** ConfigMap corrupted by manual edit (missing required fields)
- **Resolution:** Restored from backup, controller now stable on Jetson node
- **Lesson:** Use Helm values for ResourceProfile changes, not direct ConfigMap edits

---

## 📝 Recommendations

### Short-Term (Next 24h)
1. ✅ **Test model inference on running model** (qwen2-5-0-5b-ollama)
   ```bash
   curl -X POST http://fluxibri.lan/openai/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{"model":"qwen2-5-0-5b-ollama","messages":[{"role":"user","content":"Hello"}]}'
   ```

2. 🔄 **Scale up one GPU model on Jetson**
   ```bash
   # Create test model with nvidia-gpu profile targeting Jetson
   kubectl patch model <model-name> -n kubeai-system -p '{"spec":{"minReplicas":1}}'
   ```

3. 📊 **Monitor resource utilization during model inference**
   ```bash
   kubectl top nodes
   kubectl top pods -n kubeai-system
   ```

### Medium-Term (Next Week)
1. **Add Jetson-specific ResourceProfile to KubeAI** (via Helm values)
   - Profile: `nvidia-gpu-jetson` with nodeSelector for `gpu-type: nvidia-jetson`
   - Resources: 2-4 CPU, 4-6Gi memory, 1x nvidia.com/gpu

2. **Re-evaluate ThinkPad as worker node**
   - Fix kubelet stability issues
   - Re-join to cluster for CPU workload capacity

3. **Optimize model resource profiles**
   - Test actual memory requirements for each model
   - Adjust CPU requests/limits based on performance metrics

### Long-Term (Next Month)
1. **Implement cluster autoscaling** (if adding more nodes)
2. **Set up Prometheus + Grafana** for detailed monitoring
3. **Create model deployment playbook** with resource allocation guidelines
4. **Document model-to-hardware mapping strategy** (CPU vs GPU workloads)

---

## 📚 References

- **Cluster Endpoint:** https://192.168.1.13:6443
- **Traefik Ingress:** http://fluxibri.lan
- **Open Web UI:** http://fluxibri.lan (via Traefik)
- **KubeAI API:** http://kubeai.kubeai-system.svc.cluster.local/openai/v1

### Useful Commands
```bash
# Check cluster health
kubectl get nodes -o wide
kubectl get pods -A | grep -v Running

# View model status
kubectl get model -n kubeai-system

# Check GPU availability
kubectl describe nodes | grep -A5 "Allocatable:"

# View KubeAI logs
kubectl logs -n kubeai-system -l app.kubernetes.io/name=kubeai --tail=100

# Test model inference
curl -X POST http://fluxibri.lan/openai/v1/models

# Monitor resources
watch kubectl top nodes
```

---

## 🎯 Next Steps

**Priority 1 (Immediate):**
- [ ] Test inference on running model (qwen2-5-0-5b-ollama)
- [ ] Deploy one test model on Jetson GPU
- [ ] Verify AMD GPU model scheduling on fluxibriserver

**Priority 2 (This Week):**
- [ ] Add nvidia-gpu-jetson ResourceProfile via Helm
- [ ] Scale up 2-3 additional models
- [ ] Document model performance benchmarks

**Priority 3 (Next Week):**
- [ ] Implement monitoring stack
- [ ] Create model deployment runbook
- [ ] Optimize resource allocation strategy

---

**Report Status:** ✅ COMPLETE  
**Last Updated:** 2025-11-11 22:58:21  
**Next Review:** 2025-11-12 (after model inference testing)
