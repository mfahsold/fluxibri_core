---
title: "K3s GPU Worker Configuration - Executive Summary"
summary: Quick reference for K3s + KubeAI GPU worker implementation based on best practices research
updated: 2025-11-12
---

# K3s GPU Worker Configuration - Executive Summary

**Status**: RESEARCH COMPLETE - Ready for Implementation  
**Dokument**: `K3S_KUBEAI_IMPLEMENTATION_PLAN_2025_11_12.md`  
**Geschätzte Dauer**: 2-3 Stunden

---

## 🎯 WAS WURDE ERREICHT

### ✅ Best Practices Research

Erfolgreich durchgeführte Recherche der **KubeAI Official Documentation**:

1. **Resource Profiles**: `nodeSelector` ist THE mechanism für GPU node targeting
2. **Custom AMD Profiles**: Fully supported (nicht nur NVIDIA)
3. **Model Deployment**: Models referenzieren profiles by name (`amd-gpu-rx7900:1`)
4. **Autoscaling**: Per-model configuration (minReplicas, maxReplicas, targetRequests)

**Quellen**:
- https://www.kubeai.org/how-to/configure-resource-profiles/
- https://www.kubeai.org/how-to/configure-autoscaling/
- https://www.kubeai.org/concepts/resource-profiles/

### ✅ Current State Analysis

**Status Quo** (validiert via kubectl):

**POSITIVE**:
- K3s Cluster: ✅ 4 Nodes operational
- KubeAI: ✅ Controller running, models deploying
- Node Labels: ✅ **Bereits korrekt gesetzt!**
  ```
  gpu-type=amd-rdna3
  kubeai.org/device=amd-gpu
  kubeai.org/role=inference-worker
  workload-type=gpu-inference
  ```
- GPU Hardware: ✅ AMD RX 7900 XT functional (Vulkan enabled)

**PROBLEME IDENTIFIZIERT**:
1. Resource Profile `amd-gpu-rx7900` fehlt `nodeSelector` → Pods können GPU node nicht gezielt ansteuern
2. `.env.local` enthält obsolete Docker Compose Variablen incompatible mit K3s worker role
3. Keine GPU models mit `amd-gpu-rx7900` profile deployed (nur CPU models)

---

## 📋 IMPLEMENTIERUNGSPLAN - 5 PHASEN

### Phase 1: Resource Profile Enhancement (KRITISCH - 15 min)

**Ziel**: `nodeSelector` zu `amd-gpu-rx7900` resource profile hinzufügen

**Änderung**:
```yaml
amd-gpu-rx7900:
  nodeSelector:
    gpu-type: amd-rdna3              # Matches existing label!
    kubeai.org/device: amd-gpu
```

**Steps**:
1. Edit `deploy/k3s/kubeai-resource-profiles-enhanced.yaml`
2. `kubectl apply -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml`
3. `kubectl rollout restart deployment/kubeai -n kubeai-system`

---

### Phase 2: Node Labels Consistency (HIGH - 10 min)

**Ziel**: Einheitliche Labels über alle 4 Nodes

**Änderungen**:
- **raspillm8850** (Control Plane): `workload-type=control-plane`
- **pi-worker-1** (CPU Worker): `workload-type=cpu-inference`
- **codeai-fluxibriserver** (GPU Worker): ✅ Already correct!
- **codeaijetson-desktop** (ARM GPU): `workload-type=arm-gpu-inference`

**Steps**:
```bash
kubectl label node raspillm8850 workload-type=control-plane --overwrite
kubectl label node pi-worker-1 workload-type=cpu-inference --overwrite
kubectl label node codeaijetson-desktop workload-type=arm-gpu-inference --overwrite
```

---

### Phase 3: .env.local Cleanup (KRITISCH - 20 min)

**Ziel**: Remove Docker Compose orchestration variables

**REMOVE** (15 variables):
- `REGISTRY`, `WORKER_SMALL_ADDR`, `WORKER_BIG_ADDR`
- `ORCHESTRATOR_ADDR`, `REDIS_URL`
- `ENABLE_ORCHESTRATOR`, `ENABLE_API_SERVER`, etc.

**KEEP** (11 variables):
- `HF_TOKEN`, `HUGGINGFACE_TOKEN`
- `GGML_USE_VULKAN`, `LLAMA_N_GPU_LAYERS`
- `MAKE_JOBS`, `CMAKE_BUILD_PARALLEL_LEVEL`
- `MODEL_CACHE`, `KUBEAI_ENDPOINT`, etc.

**Steps**:
1. Backup: `cp .env.local .env.local.backup_2025_11_12_phase3`
2. Create cleaned version (see plan for template)
3. Review diff: `diff .env.local .env.local.new`
4. Apply: `mv .env.local.new .env.local`

---

### Phase 4: GPU Model Deployment (VALIDATION - 30-60 min)

**Ziel**: Deploy GPU models targeting AMD RX 7900 XT

**Models**:
1. `qwen2-5-7b-gpu` (VLLM, amd-gpu-rx7900:1)
2. `deepseek-coder-6-7b-gpu` (VLLM, amd-gpu-rx7900:1)

**Steps**:
1. Apply model manifests: `kubectl apply -f deploy/k3s/models/qwen2-5-7b-gpu.yaml`
2. Wait for Ready: `kubectl wait --for=condition=ready pod -l model=qwen2-5-7b-gpu`
3. Test inference:
   ```bash
   curl -X POST http://192.168.1.13:30000/openai/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{"model":"qwen2-5-7b-gpu","messages":[{"role":"user","content":"Hello"}]}'
   ```
4. Verify pod on correct node: `kubectl get pod -o wide | grep codeai-fluxibriserver`

---

### Phase 5: Documentation Updates (MEDIUM - 45 min)

**Ziel**: Update docs to reflect K3s-native architecture

**Files**:
1. `INFRASTRUCTURE_AUDIT_2025_11_09.md` → Mark Phase 1.1-1.3 complete
2. `docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md` → Add K3s migration section
3. `docs/how-to/deploy/KubeAI_Quick_Reference.md` → Add AMD GPU setup
4. `.env.local.k3s-worker.example` → Create minimal example
5. `README.md` → Update deployment section

---

## ✅ SUCCESS CRITERIA

Implementation erfolgreich wenn:

1. ✅ GPU models schedule **exclusively** to `codeai-fluxibriserver`
2. ✅ Inference latency **<2s** for simple queries (GPU acceleration working)
3. ✅ `.env.local` contains only K3s-worker-relevant variables
4. ✅ All 4 nodes have consistent labeling strategy
5. ✅ Documentation updated to reflect K3s-native architecture

**Final Validation Command**:
```bash
kubectl apply -f deploy/k3s/models/qwen2-5-7b-gpu.yaml && \
kubectl wait --for=condition=ready pod -l model=qwen2-5-7b-gpu --timeout=600s && \
curl -X POST http://192.168.1.13:30000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2-5-7b-gpu","messages":[{"role":"user","content":"Say hello"}]}' && \
kubectl get pod -l model=qwen2-5-7b-gpu -o wide | grep "codeai-fluxibriserver"
```

---

## 🚨 TROUBLESHOOTING QUICK REFERENCE

### Pod not scheduling to GPU node

**Error**: `0/4 nodes are available: 4 node(s) didn't match Pod's node affinity/selector`

**Fix**:
```bash
# Verify nodeSelector in resource profile
kubectl get configmap kubeai-config -n kubeai-system -o yaml | grep -A 5 "amd-gpu-rx7900"

# Verify node labels
kubectl get node codeai-fluxibriserver --show-labels | grep -E "(gpu-type|kubeai)"
```

### Model downloads but fails to start

**Error**: `CUDA initialization failed` (in AMD GPU pod!)

**Fix**: Verify no CUDA-specific args in model spec:
```yaml
# ❌ DON'T: --gpu-memory-fraction (CUDA-specific)
# ✅ DO: --gpu-memory-utilization (generic)
```

### Inference slow (using CPU instead of GPU)

**Diagnosis**:
```bash
kubectl logs <pod-name> | grep -i "vulkan\|gpu\|device"

# Expected: INFO: Vulkan device: AMD Radeon RX 7900 XT
```

---

## 📚 REFERENZEN

1. **Detaillierter Plan**: `K3S_KUBEAI_IMPLEMENTATION_PLAN_2025_11_12.md`
2. **Current State**: `K3S_KUBEAI_CURRENT_STATE_2025_11_12.md`
3. **Infrastructure Audit**: `INFRASTRUCTURE_AUDIT_2025_11_09.md`
4. **KubeAI Docs**: https://www.kubeai.org/how-to/configure-resource-profiles/

---

## 🚀 NÄCHSTER SCHRITT

**START HERE**:

```bash
# Phase 1: Add nodeSelector to resource profile
vim deploy/k3s/kubeai-resource-profiles-enhanced.yaml

# Add to amd-gpu-rx7900 section:
#   nodeSelector:
#     gpu-type: amd-rdna3
#     kubeai.org/device: amd-gpu

kubectl apply -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml
kubectl rollout restart deployment/kubeai -n kubeai-system
```

**Estimated Total Time**: 2-3 hours (including validation)

---

**Erstellt**: 2025-11-12  
**Basis**: KubeAI Official Best Practices + Current Cluster State Analysis  
**Status**: Ready for implementation 🚀
