---
title: "K3s + KubeAI GPU Worker Configuration - Implementation Plan"
summary: Best practices-basierter Implementierungsplan für 4-Node K3s Cluster mit AMD RX 7900 XT GPU Worker
updated: 2025-11-12
---

# K3s + KubeAI GPU Worker Configuration - Implementation Plan

**Erstellt**: 2025-11-12  
**Basiert auf**: KubeAI Official Documentation + K3S_KUBEAI_CURRENT_STATE_2025_11_12.md  
**Ziel**: K3s-native Konfiguration mit proper GPU node targeting

---

## 📚 BEST PRACTICES RESEARCH - ERGEBNISSE

### KubeAI Resource Profile Pattern (Official)

**Quelle**: https://www.kubeai.org/how-to/configure-resource-profiles/

```yaml
resourceProfiles:
  nvidia-gpu-l4:
    nodeSelector:
      cloud.google.com/gke-accelerator: "nvidia-l4"  # <-- GPU targeting!
      cloud.google.com/gke-spot: "true"
    limits:
      nvidia.com/gpu: "1"
    requests:
      nvidia.com/gpu: "1"
      cpu: "3"
      memory: "12Gi"
```

**Key Insights**:
- ✅ **nodeSelector** ist THE mechanism für GPU node targeting
- ✅ Custom resource profiles für AMD GPUs fully supported (nicht nur NVIDIA)
- ✅ Models referenzieren profiles by name: `resourceProfile: amd-gpu-rx7900:1`
- ✅ Optional: custom model server images per resource profile

### Model Deployment Pattern (Official)

```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: llama-3-8b-gpu
spec:
  features: [TextGeneration]
  url: hf://meta-llama/Llama-3.1-8B-Instruct
  engine: VLLM
  resourceProfile: nvidia-gpu-l4:1  # References profile name
  minReplicas: 1
  maxReplicas: 3
  targetRequests: 250
  scaleDownDelaySeconds: 45
```

### Node Labeling Best Practices (Kubernetes)

**Pattern**: Hierarchical labels für flexible scheduling

```yaml
# Hardware-specific labels
gpu-type: amd-rx7900xt           # Exact GPU model
kubeai.org/device: amd-gpu       # Generic device category

# Role-based labels
kubeai.org/role: inference-worker # KubeAI-specific role
workload-type: gpu-inference      # Workload category
```

**Source**: KubeAI examples + Kubernetes Scheduling docs

---

## 🎯 CURRENT STATE ANALYSIS

### ✅ **Was funktioniert bereits**

1. **K3s Cluster**: 4 Nodes operational, alle Ready
2. **KubeAI Deployment**: Controller running, models deploying
3. **Node Labels**: Bereits korrekt gesetzt auf `codeai-fluxibriserver`!
   ```bash
   gpu-type=amd-rdna3
   kubeai.org/device=amd-gpu
   kubeai.org/role=inference-worker
   workload-type=gpu-inference
   ```
4. **Resource Profiles**: `amd-gpu-rx7900` bereits definiert in kubeai-resource-profiles-enhanced.yaml
5. **GPU Hardware**: AMD RX 7900 XT functional, Vulkan enabled

### ❌ **Was fehlt noch**

1. **Resource Profile nodeSelector**: `amd-gpu-rx7900` fehlt `nodeSelector` für Node targeting
2. **.env.local Cleanup**: Obsolete Docker Compose Variablen noch vorhanden
3. **GPU Model Deployment**: Keine Models mit `amd-gpu-rx7900` profile deployed
4. **Node Labels Validation**: Jetson + Pi Nodes brauchen consistent labeling
5. **Documentation Update**: Mehrere Docs referenzieren alte IPs/Config

---

## 📋 IMPLEMENTATION PLAN - STEP BY STEP

### Phase 1: Resource Profile Enhancement (KRITISCH)

**Ziel**: `amd-gpu-rx7900` resource profile mit nodeSelector ausstatten

**Before** (aktueller Zustand):
```yaml
amd-gpu-rx7900:
  imageName: amd-gpu
  requests:
    cpu: "2"
    memory: 8Gi
  limits:
    amd.com/gpu: "1"
  tolerations:
  - effect: NoSchedule
    key: amd.com/gpu
    operator: Equal
    value: present
  # ❌ FEHLT: nodeSelector!
```

**After** (Target State):
```yaml
amd-gpu-rx7900:
  imageName: amd-gpu
  nodeSelector:
    gpu-type: amd-rdna3              # Matches existing label!
    kubeai.org/device: amd-gpu       # Additional specificity
  requests:
    cpu: "2"
    memory: 8Gi
  limits:
    amd.com/gpu: "1"
  tolerations:
  - effect: NoSchedule
    key: amd.com/gpu
    operator: Equal
    value: present
```

**Steps**:
```bash
# 1. Edit resource profile
vim deploy/k3s/kubeai-resource-profiles-enhanced.yaml

# 2. Apply updated ConfigMap
kubectl apply -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml

# 3. Restart KubeAI controller (picks up new config)
kubectl rollout restart deployment/kubeai -n kubeai-system

# 4. Verify ConfigMap updated
kubectl get configmap kubeai-config -n kubeai-system -o yaml | grep -A 10 "amd-gpu-rx7900"
```

**Validation**:
- [ ] ConfigMap contains nodeSelector for amd-gpu-rx7900
- [ ] KubeAI controller pod restarted successfully
- [ ] No errors in KubeAI controller logs

---

### Phase 2: Node Labels Consistency (HIGH PRIORITY)

**Ziel**: Einheitliche Labeling-Strategie über alle 4 Nodes

#### 2.1 - Control Plane (raspillm8850)

**Target Labels**:
```bash
kubectl label node raspillm8850 \
  workload-type=control-plane \
  kubeai.org/role=control-plane \
  gpu-type=none \
  --overwrite
```

#### 2.2 - Pi Worker-1 (pi-worker-1)

**Target Labels**:
```bash
kubectl label node pi-worker-1 \
  workload-type=cpu-inference \
  kubeai.org/role=cpu-worker \
  gpu-type=none \
  --overwrite
```

#### 2.3 - GPU Worker (codeai-fluxibriserver)

**Status**: ✅ **Already correct!** No changes needed.

**Existing Labels** (validiert):
```yaml
gpu-type: amd-rdna3
kubeai.org/device: amd-gpu
kubeai.org/role: inference-worker
workload-type: gpu-inference
```

#### 2.4 - Jetson Worker (codeaijetson-desktop)

**Target Labels**:
```bash
kubectl label node codeaijetson-desktop \
  workload-type=arm-gpu-inference \
  kubeai.org/role=arm-gpu-worker \
  gpu-type=nvidia-tegra \
  kubeai.org/device=nvidia-gpu \
  --overwrite
```

**Validation**:
```bash
# Verify all nodes have consistent labels
kubectl get nodes -o custom-columns=\
NAME:.metadata.name,\
WORKLOAD:.metadata.labels.workload-type,\
ROLE:.metadata.labels.'kubeai\.org/role',\
GPU:.metadata.labels.gpu-type
```

**Expected Output**:
```
NAME                     WORKLOAD          ROLE              GPU
raspillm8850             control-plane     control-plane     none
pi-worker-1              cpu-inference     cpu-worker        none
codeai-fluxibriserver    gpu-inference     inference-worker  amd-rdna3
codeaijetson-desktop     arm-gpu-inference arm-gpu-worker    nvidia-tegra
```

---

### Phase 3: .env.local Cleanup (KRITISCH)

**Ziel**: Remove all Docker Compose orchestration variables incompatible mit K3s worker role

**Before** (.env.local aktuell):
```bash
# ❌ OBSOLETE - Docker Compose Multi-Node Config
REGISTRY=192.168.1.13:5000
WORKER_SMALL_ADDR=192.168.1.215:8082
WORKER_BIG_ADDR=192.168.1.215:8083
ORCHESTRATOR_ADDR=192.168.1.13:9000
REDIS_URL=redis://:my_password@192.168.1.13:6379/0
ENABLE_ORCHESTRATOR=0
ENABLE_API_SERVER=0
ENABLE_RETRIEVER=0
ENABLE_REDIS=0
ENABLE_EMBED_SERVER=0

# ✅ KEEP - Hardware/Build Settings
HF_TOKEN=hf_xxx...
HUGGINGFACE_TOKEN=hf_xxx...
GGML_USE_VULKAN=1
LLAMA_N_GPU_LAYERS=-1
MAKE_JOBS=8
CMAKE_BUILD_PARALLEL_LEVEL=8
MODEL_CACHE=/models
LLAMA_ARM_BASELINE=armv8-a
QUICKSTART_STACK_PLATFORMS=linux/amd64

# ✅ KEEP - New Endpoints (from Phase 1.1)
KUBEAI_ENDPOINT=http://192.168.1.13:30000/openai/v1
PROMETHEUS_ENDPOINT=http://192.168.1.13:30090
GRAFANA_ENDPOINT=http://192.168.1.13:30091
```

**After** (.env.local Target State):
```bash
# ========================================
# .env.local - K3s Worker Node Configuration
# ========================================
# Machine: codeai-fluxibriserver (192.168.1.215)
# Role: LLM Worker Node (CPU + GPU)
# Cluster: K3s v1.33.5+k3s1
# Updated: 2025-11-12
# ========================================

# ========================================
# Hugging Face Credentials
# ========================================
HF_TOKEN=hf_xxx...
HUGGINGFACE_TOKEN=hf_xxx...

# ========================================
# Hardware Configuration (AMD RX 7900 XT)
# ========================================
GGML_USE_VULKAN=1                    # Enable Vulkan backend
LLAMA_N_GPU_LAYERS=-1                # All layers on GPU
MAKE_JOBS=8                          # Build parallelism
CMAKE_BUILD_PARALLEL_LEVEL=8         # CMake parallelism

# ========================================
# Model Storage
# ========================================
MODEL_CACHE=/models                  # Local model cache path

# ========================================
# Build Configuration
# ========================================
LLAMA_ARM_BASELINE=armv8-a           # ARM baseline architecture
QUICKSTART_STACK_PLATFORMS=linux/amd64  # Docker build platform

# ========================================
# KubeAI Endpoints (K3s Cluster Services)
# ========================================
KUBEAI_ENDPOINT=http://192.168.1.13:30000/openai/v1
PROMETHEUS_ENDPOINT=http://192.168.1.13:30090
GRAFANA_ENDPOINT=http://192.168.1.13:30091

# ========================================
# NOTE: Docker Compose variables removed!
# This machine is part of K3s cluster.
# All model deployment managed via KubeAI.
# ========================================
```

**Steps**:
```bash
# 1. Backup current .env.local
cp .env.local .env.local.backup_2025_11_12_phase3

# 2. Create cleaned version
cat > .env.local.new << 'EOF'
# [Content from "After" section above]
EOF

# 3. Review diff
diff .env.local .env.local.new

# 4. Apply changes
mv .env.local.new .env.local

# 5. Verify no Fluxibri processes running locally
ps aux | grep -E "(orchestrator|api_server|retriever)" | grep -v grep
```

**Variables REMOVED** (15 total):
- `REGISTRY`
- `WORKER_SMALL_ADDR`, `WORKER_BIG_ADDR`
- `ORCHESTRATOR_ADDR`
- `REDIS_URL`
- `ENABLE_ORCHESTRATOR`, `ENABLE_API_SERVER`, `ENABLE_RETRIEVER`, `ENABLE_REDIS`, `ENABLE_EMBED_SERVER`
- All other Docker Compose multi-node coordination variables

**Variables KEPT** (11 total):
- `HF_TOKEN`, `HUGGINGFACE_TOKEN`
- `GGML_USE_VULKAN`, `LLAMA_N_GPU_LAYERS`
- `MAKE_JOBS`, `CMAKE_BUILD_PARALLEL_LEVEL`
- `MODEL_CACHE`
- `LLAMA_ARM_BASELINE`, `QUICKSTART_STACK_PLATFORMS`
- `KUBEAI_ENDPOINT`, `PROMETHEUS_ENDPOINT`, `GRAFANA_ENDPOINT`

---

### Phase 4: GPU Model Deployment with Scale-to-Zero (✅ PARTIALLY COMPLETE)

**Status**: Scale-from-zero mechanism validated, full inference blocked by GPU resource leak  
**Completed**: 2025-11-12  
**Documentation**: `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md`

**Ziel**: Deploy GPU-accelerated models targeting `amd-gpu-rx7900` resource profile with scale-to-zero autoscaling

**⚠️ CRITICAL DISCOVERY**: Single GPU requires scale-to-zero for multi-model sharing!

#### GPU Sharing Architecture

**Problem**: Single AMD RX 7900 XT cannot run multiple models simultaneously  
**Solution**: KubeAI native scale-to-zero (`minReplicas: 0`)

**Lifecycle**:
```
Idle (0 pods, GPU free) 
  ↓ Request arrives
Scale-up (KubeAI holds request, creates pod, allocates GPU)
  ↓ Pod Ready
Serving (forwards queued request)
  ↓ Idle for scaleDownDelaySeconds
Scale-down (terminates pod, frees GPU)
  ↓
Back to Idle (GPU available for other models)
```


#### 4.1 - Create GPU Test Model with Scale-to-Zero (✅ COMPLETE)

**File**: `deploy/k3s/models/qwen2-5-3b-gpu-test.yaml` (CREATED)

```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-3b-gpu-test
  namespace: kubeai-system  # ⚠️ MUST be kubeai-system (controller namespace)
  labels:
    gpu-optimized: "true"
    backend: vllm
spec:
  features: [TextGeneration]
  url: hf://Qwen/Qwen2.5-3B-Instruct
  engine: VLLM
  args:
    - --max-model-len=16384
    - --gpu-memory-utilization=0.85
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 0              # ✅ SCALE-TO-ZERO: GPU freed when idle
  maxReplicas: 1              # Single GPU constraint
  targetRequests: 10          # Scale up at 10 concurrent requests
  scaleDownDelaySeconds: 300  # Wait 5 min idle before scaling down
```

**Applied**:
```bash
kubectl apply -f deploy/k3s/models/qwen2-5-3b-gpu-test.yaml
# Output: model.kubeai.org/qwen2-5-3b-gpu-test configured
```

**Validation**:
```bash
# Check initial state (should be 0 replicas, no pods)
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.spec.replicas}'
# Output: 0 ✅

kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Output: (no pods) ✅
```

#### 4.2 - Test Scale-from-Zero (✅ VALIDATED)

**Send inference request**:
```bash
# Start port-forward
kubectl port-forward -n kubeai-system svc/kubeai 8000:80 &

# Send request (triggers scale-up)
curl -X POST http://localhost:8000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-3b-gpu-test",
    "messages": [{"role": "user", "content": "Test"}],
    "max_tokens": 10
  }'
```

**Observed Behavior** (✅ CORRECT):
```bash
# After request sent, check model replicas
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.spec.replicas}'
# Output: 1 ✅ (scaled from 0 → 1)

# Check pod creation
kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Output: model-qwen2-5-3b-gpu-test-655f87476c-5vmg9   0/1   Pending   5s
# ✅ Pod created automatically by KubeAI autoscaler!
```

**Scale-from-Zero Mechanism CONFIRMED** ✅

#### 4.3 - Issues Encountered & Resolved

**Issue 1: GPU Resource Leak (AMD Device Plugin Bug)**

**Symptom**: Pod stuck in Pending with "Insufficient amd.com/gpu" despite no pods using GPU

**Root Cause**: AMD Device Plugin does not deallocate GPU resources when pods terminate

**Solution**:
```bash
# Restart device plugin to force resource resync
kubectl delete pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin

# Verify new pod starts
kubectl get pods -n kube-system | grep amdgpu
# amdgpu-device-plugin-daemonset-xxxxx   1/1   Running   0   10s
```

**Issue 2: ComfyUI Blocking GPU**

**Symptom**: ComfyUI deployment permanently allocated the single GPU

**Solution**:
```bash
# Temporarily scale to 0 (long-term: convert to scale-to-zero)
kubectl scale deployment comfyui -n kubeai-system --replicas=0
```

**Issue 3: Stale Pods from Previous Tests**

**Symptom**: `model-qwen-14b-gpu` pod running despite `replicas: 0`

**Solution**:
```bash
# Find stale GPU pods
kubectl get pods -n kubeai-system -o json | \
  jq '.items[] | select(.spec.nodeName=="codeai-fluxibriserver") | {name, gpu: .spec.containers[].resources.requests["amd.com/gpu"]}'

# Delete manually
kubectl delete pod model-qwen-14b-gpu-598b996f58-gf6jr -n kubeai-system
```

#### 4.4 - Additional GPU Models (⏳ PENDING)

**File**: `deploy/k3s/models/qwen2-5-7b-gpu.yaml`
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-gpu
  namespace: default
  labels:
    gpu-optimized: "true"
    backend: vllm
spec:
  features: [TextGeneration]
  url: hf://Qwen/Qwen2.5-7B-Instruct
  engine: VLLM
  args:
    - --max-model-len=32768
    - --gpu-memory-utilization=0.9
    - --tensor-parallel-size=1
  resourceProfile: amd-gpu-rx7900:1  # Uses AMD GPU profile!
  minReplicas: 0                     # Scale from zero
  maxReplicas: 1                     # Single GPU
  targetRequests: 10
  scaleDownDelaySeconds: 300         # 5 min idle before scale-down
```

**File**: `deploy/k3s/models/deepseek-coder-6-7b-gpu.yaml`
```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: deepseek-coder-6-7b-gpu
  namespace: default
  labels:
    gpu-optimized: "true"
    backend: vllm
spec:
  features: [TextGeneration]
  url: hf://deepseek-ai/deepseek-coder-6.7b-instruct
  engine: VLLM
  args:
    - --max-model-len=16384
    - --gpu-memory-utilization=0.85
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 0
  maxReplicas: 1
  targetRequests: 15
```

#### 4.2 - Deploy Models

```bash
# Apply GPU models
kubectl apply -f deploy/k3s/models/qwen2-5-7b-gpu.yaml
kubectl apply -f deploy/k3s/models/deepseek-coder-6-7b-gpu.yaml

# Watch pod scheduling
kubectl get pods -l 'gpu-optimized=true' -w

# Check events for scheduling decisions
kubectl get events --sort-by='.lastTimestamp' | grep -E "(qwen|deepseek)"
```

#### 4.3 - Validation Checks

**Check 1: Pod Scheduled to Correct Node**
```bash
kubectl get pods -o wide | grep -E "(qwen2-5-7b|deepseek-coder)" 

# Expected: NODE column shows "codeai-fluxibriserver"
```

**Check 2: nodeSelector Matched**
```bash
kubectl get pod <pod-name> -o jsonpath='{.spec.nodeSelector}' | jq .

# Expected:
# {
#   "gpu-type": "amd-rdna3",
#   "kubeai.org/device": "amd-gpu"
# }
```

**Check 3: GPU Resource Allocated**
```bash
kubectl describe node codeai-fluxibriserver | grep -A 10 "Allocated resources"

# Expected: amd.com/gpu: 1 (used)
```

**Check 4: Model Inference Test**
```bash
# Wait for model to be Ready (may take 5-10 min for download)
kubectl wait --for=condition=ready pod -l model=qwen2-5-7b-gpu --timeout=600s

# Test inference via KubeAI endpoint
curl -X POST http://192.168.1.13:30000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-7b-gpu",
    "messages": [{"role": "user", "content": "What is the capital of France?"}],
    "max_tokens": 50
  }'

# Expected: JSON response with "Paris" in content
```

**Check 5: GPU Utilization**
```bash
# SSH to codeai-fluxibriserver
ssh codeai@192.168.1.215

# Check GPU usage (if radeontop installed)
radeontop -d - -l 1

# Or check via kubectl exec into pod
kubectl exec -it <pod-name> -- nvidia-smi  # Won't work for AMD
# For AMD: Check llama.cpp logs for Vulkan device info
kubectl logs <pod-name> | grep -i vulkan
```

---

### Phase 5: Documentation Updates (MEDIUM PRIORITY)

**Files to Update**:

1. **INFRASTRUCTURE_AUDIT_2025_11_09.md**
   - Update Phase 1.1 status: ✅ COMPLETE
   - Update Phase 1.2: .env.local cleanup DONE
   - Add Phase 1.3: Resource profile nodeSelector enhancement DONE

2. **docs/how-to/deploy/Multinode_RPi5_Setup_Guide.md**
   - Add section: "Migration from Docker Compose to K3s"
   - Document .env.local cleanup pattern
   - Reference K3S_KUBEAI_CURRENT_STATE_2025_11_12.md

3. **docs/how-to/deploy/KubeAI_Quick_Reference.md**
   - Add "AMD GPU Worker Setup" section
   - Document amd-gpu-rx7900 resource profile
   - Add troubleshooting: "Pod not scheduling to GPU node"

4. **.env.example**
   - Add comment: "# NOTE: For K3s worker nodes, see .env.local.k3s-worker.example"
   - Create `.env.local.k3s-worker.example` with minimal config

5. **README.md** (if applicable)
   - Update "Deployment" section to mention K3s as primary path
   - Add link to K3S_KUBEAI_CURRENT_STATE_2025_11_12.md

---

## 🔍 VALIDATION CHECKLIST

### Pre-Implementation Checks
- [x] K3s cluster operational (4 nodes Ready)
- [x] KubeAI controller running
- [x] Node labels exist on GPU worker
- [x] GPU hardware functional (Vulkan enabled)
- [x] Resource profile defined (amd-gpu-rx7900)

### Phase 1 - Resource Profile (CRITICAL)
- [ ] ConfigMap updated with nodeSelector
- [ ] KubeAI controller restarted
- [ ] No errors in controller logs
- [ ] `kubectl get configmap kubeai-config` shows new nodeSelector

### Phase 2 - Node Labels (HIGH)
- [ ] All 4 nodes have consistent labels
- [ ] `kubectl get nodes -o custom-columns=...` shows expected pattern
- [ ] No scheduling errors in events

### Phase 3 - .env.local Cleanup (CRITICAL)
- [ ] Backup created (`.env.local.backup_2025_11_12_phase3`)
- [ ] 15 obsolete variables removed
- [ ] 11 essential variables retained
- [ ] No local Fluxibri processes running

### Phase 4 - GPU Model Deployment (VALIDATION)
- [ ] GPU models deployed (qwen2-5-7b-gpu, deepseek-coder-6-7b-gpu)
- [ ] Pods scheduled to `codeai-fluxibriserver` node
- [ ] nodeSelector correctly applied
- [ ] GPU resource allocated (amd.com/gpu: 1)
- [ ] Inference test successful (curl returns valid response)
- [ ] GPU utilization visible in logs/monitoring

### Phase 5 - Documentation (MEDIUM)
- [ ] INFRASTRUCTURE_AUDIT updated
- [ ] Multinode setup guide updated
- [ ] KubeAI quick reference updated
- [ ] .env.example updated
- [ ] .env.local.k3s-worker.example created

---

## 🚨 TROUBLESHOOTING GUIDE

### Issue: Pod not scheduling to GPU node

**Symptoms**:
```
kubectl get pods
NAME                              READY   STATUS    ...   NODE
model-qwen2-5-7b-gpu-xxx-yyy      0/1     Pending   ...   <none>
```

**Diagnosis**:
```bash
kubectl describe pod <pod-name> | grep -A 20 "Events:"
```

**Common Causes**:

1. **nodeSelector mismatch**
   - **Error**: `0/4 nodes are available: 4 node(s) didn't match Pod's node affinity/selector`
   - **Fix**: Verify labels match between resource profile and node
   ```bash
   # Check resource profile nodeSelector
   kubectl get configmap kubeai-config -n kubeai-system -o yaml | grep -A 5 "amd-gpu-rx7900"
   
   # Check node labels
   kubectl get node codeai-fluxibriserver --show-labels | grep -E "(gpu-type|kubeai)"
   ```

2. **GPU resource not available**
   - **Error**: `0/4 nodes are available: 4 Insufficient amd.com/gpu`
   - **Fix**: Check GPU already allocated to another pod
   ```bash
   kubectl describe node codeai-fluxibriserver | grep -A 10 "Allocated resources"
   ```

3. **Tolerations missing**
   - **Error**: `0/4 nodes are available: 1 node(s) had untolerated taint {amd.com/gpu: present}`
   - **Fix**: Verify tolerations in resource profile
   ```yaml
   tolerations:
   - effect: NoSchedule
     key: amd.com/gpu
     operator: Equal
     value: present
   ```

4. **Resource profile not found**
   - **Error**: Model status shows `resourceProfile not found: amd-gpu-rx7900`
   - **Fix**: Verify ConfigMap applied and controller restarted

### Issue: Model downloads but fails to start

**Symptoms**:
```
kubectl logs <pod-name>
Error: CUDA initialization failed
```

**Diagnosis**:
- AMD GPUs don't use CUDA! Check for NVIDIA-specific engine/args
- Verify `engine: VLLM` supports AMD GPUs (it does via ROCm/Vulkan)

**Fix**:
```yaml
# Ensure no CUDA-specific args
spec:
  args:
    - --max-model-len=32768
    # ❌ DON'T: --gpu-memory-fraction (CUDA-specific)
    # ✅ DO: --gpu-memory-utilization (generic)
```

### Issue: Inference slow or using CPU instead of GPU

**Symptoms**:
- Response time >10s for simple query
- `kubectl logs <pod-name>` shows no Vulkan initialization

**Diagnosis**:
```bash
kubectl logs <pod-name> | grep -i "vulkan\|gpu\|device"

# Expected output:
# INFO: Vulkan device: AMD Radeon RX 7900 XT
# INFO: Using GPU layers: -1 (all on GPU)
```

**Fix**:
1. Verify GPU resource allocated
2. Check llama.cpp compiled with Vulkan support
3. Ensure pod has access to GPU device (`/dev/dri`)

---

## 📊 EXPECTED RESULTS

### After Phase 1 (Resource Profile)
- `kubectl get configmap kubeai-config -n kubeai-system` shows `nodeSelector` for amd-gpu-rx7900
- KubeAI controller pod restarted successfully

### After Phase 2 (Node Labels)
- All 4 nodes have consistent `workload-type`, `kubeai.org/role`, `gpu-type` labels
- No "didn't match node affinity" errors in events

### After Phase 3 (.env.local Cleanup)
- `.env.local` contains only 11 essential variables
- No Docker Compose orchestration references
- Backup exists for rollback if needed

### After Phase 4 (GPU Models)
- GPU models scheduled to `codeai-fluxibriserver` exclusively
- Inference latency: <2s for simple queries (50 tokens)
- GPU utilization visible in monitoring/logs
- `curl` test returns valid JSON with correct model name

### After Phase 5 (Documentation)
- INFRASTRUCTURE_AUDIT reflects Phase 1-3 completion
- New developers can follow .env.local.k3s-worker.example
- Troubleshooting guide covers AMD GPU-specific issues

---

## 🔄 ROLLBACK PROCEDURES

### If Resource Profile Update Fails

```bash
# 1. Revert ConfigMap
kubectl apply -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml.backup

# 2. Restart controller
kubectl rollout restart deployment/kubeai -n kubeai-system

# 3. Verify old config restored
kubectl get configmap kubeai-config -n kubeai-system -o yaml | grep -A 10 "amd-gpu-rx7900"
```

### If .env.local Cleanup Breaks Something

```bash
# 1. Restore backup
cp .env.local.backup_2025_11_12_phase3 .env.local

# 2. Verify restoration
diff .env.local .env.local.backup_2025_11_12_phase3
# (should show no differences)
```

### If GPU Model Deployment Fails

```bash
# 1. Delete problematic models
kubectl delete model qwen2-5-7b-gpu deepseek-coder-6-7b-gpu

# 2. Check for stuck pods
kubectl get pods -l 'gpu-optimized=true'
kubectl delete pod <pod-name> --force --grace-period=0

# 3. Re-verify resource profile
kubectl get configmap kubeai-config -n kubeai-system -o yaml | grep -A 15 "amd-gpu-rx7900"
```

---

## 📅 ESTIMATED TIMELINE

| Phase                       | Duration    | Dependencies             |
| --------------------------- | ----------- | ------------------------ |
| Phase 1: Resource Profile   | 15 min      | None                     |
| Phase 2: Node Labels        | 10 min      | Phase 1 complete         |
| Phase 3: .env.local Cleanup | 20 min      | None (parallel with 1-2) |
| Phase 4: GPU Models         | 30-60 min   | Phase 1-2 complete       |
| Phase 5: Documentation      | 45 min      | Phase 1-4 complete       |
| **TOTAL**                   | **2-3 hrs** | Including validation     |

**Critical Path**: Phase 1 → Phase 2 → Phase 4  
**Parallel Path**: Phase 3 (can be done anytime)

---

## 🎯 SUCCESS CRITERIA

Implementation is complete when:

1. ✅ GPU models schedule exclusively to `codeai-fluxibriserver`
2. ✅ Inference latency <2s for simple queries (AMD GPU acceleration working)
3. ✅ `.env.local` contains only K3s-worker-relevant variables
4. ✅ All 4 nodes have consistent labeling strategy
5. ✅ Documentation updated to reflect K3s-native architecture
6. ✅ Rollback procedures tested and documented

**Final Validation Command**:
```bash
# One-line test: Deploy model → Wait Ready → Test Inference → Check Node
kubectl apply -f deploy/k3s/models/qwen2-5-7b-gpu.yaml && \
kubectl wait --for=condition=ready pod -l model=qwen2-5-7b-gpu --timeout=600s && \
curl -X POST http://192.168.1.13:30000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2-5-7b-gpu","messages":[{"role":"user","content":"Say hello"}]}' && \
kubectl get pod -l model=qwen2-5-7b-gpu -o wide | grep "codeai-fluxibriserver"
```

If all steps succeed → **Implementation successful! ✅**

---

## 📚 REFERENCES

1. **KubeAI Documentation**
   - Resource Profiles: https://www.kubeai.org/how-to/configure-resource-profiles/
   - Autoscaling: https://www.kubeai.org/how-to/configure-autoscaling/
   - Concepts: https://www.kubeai.org/concepts/resource-profiles/

2. **Internal Documentation**
   - Current State: `K3S_KUBEAI_CURRENT_STATE_2025_11_12.md`
   - Infrastructure Audit: `INFRASTRUCTURE_AUDIT_2025_11_09.md`
   - KubeAI Optimizations: `KUBEAI_OPTIMIZATION_*.md` (5 files)

3. **Kubernetes Best Practices**
   - Node Selectors: https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/
   - Labels & Annotations: https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/

4. **AMD GPU Resources**
   - ROCm Documentation: https://rocm.docs.amd.com/
   - Vulkan SDK: https://vulkan.lunarg.com/

---

**Next Step**: Execute Phase 1 (Resource Profile Enhancement)

```bash
# Start here:
vim deploy/k3s/kubeai-resource-profiles-enhanced.yaml
# Add nodeSelector to amd-gpu-rx7900 profile (see Phase 1 section)
```
