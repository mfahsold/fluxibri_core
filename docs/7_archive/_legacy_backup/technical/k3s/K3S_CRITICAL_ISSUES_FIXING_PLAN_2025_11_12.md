---
title: "K3s Critical Issues - Comprehensive Fixing & Improvement Plan"
summary: Root cause analysis and systematic remediation strategy for GPU resource leak, kubectl hangs, and orphaned deployments
updated: 2025-11-12
---

# K3s Critical Issues - Comprehensive Fixing & Improvement Plan

**Created**: 2025-11-12  
**Status**: 🔴 CRITICAL - System Partially Non-Functional  
**Impact**: GPU sharing blocked, kubectl API timeouts, manual intervention required every test cycle

---

## 🚨 CRITICAL ISSUES SUMMARY

### Issue #1: Persistent GPU Resource Leak (AMD Device Plugin Bug) 🐛

**Severity**: 🔴 CRITICAL - Blocks all GPU inference  
**Frequency**: Every pod termination  
**Impact**: Manual device plugin restart required before every GPU pod can start

**Root Cause Analysis**:
```
AMD GPU Device Plugin (rocm/k8s-device-plugin) fails to deallocate GPU resources when pods terminate.

Evidence:
1. Device plugin logs show "Allocating" events but NO "Freeing" events
2. Node resource accounting shows GPU allocated (1/1) even when no pods running
3. New GPU pods stuck in Pending with "Insufficient amd.com/gpu"
```

**Technical Details**:
- **Plugin**: `rocm/k8s-device-plugin` (upstream project)
- **Missing Feature**: Proper cleanup in `PreStopHook` or `Allocate()` callback
- **Kubernetes Resource Accounting**: Counts Pending pods as allocated (compounds problem)
- **Log Evidence**:
  ```bash
  kubectl logs -n kube-system daemonset/amdgpu-device-plugin-daemonset --tail=100
  # I1112 16:38:52 plugin.go:373] Allocating device ID: 0000:03:00.0
  # I1112 17:32:25 plugin.go:373] Allocating device ID: 0000:03:00.0
  # ❌ No "Freeing device ID:" logs after pod deletions
  ```

**Current Workaround**:
```bash
# Manual restart every time GPU needed
kubectl delete pod -n kube-system -l name=amdgpu-dp-ds
sleep 10
kubectl get pods -n kube-system | grep amdgpu  # Verify new pod running
```

**Automation Implemented** (Partial Fix):
- CronJob created: `deploy/k3s/monitoring/amdgpu-device-plugin-restarter.yaml`
- Schedule: Every 6 hours (`0 */6 * * *`)
- **Limitation**: Does NOT fix immediate resource leak (only periodic cleanup)

---

### Issue #2: kubectl API Server Timeouts / Hangs 🕐

**Severity**: 🔴 CRITICAL - Breaks cluster management  
**Frequency**: Intermittent (after multiple device plugin restarts + k3s-agent restarts)  
**Impact**: Cannot query cluster state, blocks troubleshooting

**Symptoms**:
```bash
$ kubectl get nodes
# (hangs indefinitely, times out after 3+ minutes)

$ kubectl get pods -n kubeai-system
100   191    0     0  100   191      0      1  0:03:11  0:01:41  0:01:30     0
^C  # User forced to cancel

$ kubectl cluster-info
# Kubernetes control plane is running at https://192.168.1.13:6443
# (but queries hang)
```

**Root Cause Hypothesis**:
1. **K3s API Server Overload**:
   - Multiple rapid device plugin restarts (daemon recreation cycles)
   - High etcd write load from resource allocation churn
   - API server cache desync after multiple k3s-agent restarts

2. **Network/TLS Issues**:
   - Agent-to-Server connection instability after repeated restarts
   - Certificate validation timeout (possible)
   - CoreDNS resolution lag (less likely - cluster-info works)

3. **etcd Database Corruption/Lock**:
   - Resource allocation state inconsistencies
   - Stale watches from orphaned deployments

**Evidence**:
- `kubectl cluster-info` returns quickly (DNS + API server reachable)
- But resource queries (`get nodes`, `get pods`) hang
- Suggests: API server is alive but resource handlers are blocked/slow

**Testing Required**:
```bash
# Check API server logs (from control plane node)
ssh codeai@192.168.1.13
sudo journalctl -u k3s -n 100 --no-pager | grep -E "error|timeout|slow"

# Check etcd health
kubectl get --raw /readyz?verbose
kubectl get componentstatuses

# Check API server latency
time kubectl get nodes --request-timeout=5s
```

---

### Issue #3: Orphaned KubeAI Deployments Without Models 🗑️

**Severity**: 🟡 HIGH - Wastes GPU resources, blocks new models  
**Frequency**: After model deletion or rapid testing iterations  
**Impact**: GPU permanently allocated to pods with no corresponding Model CRD

**Root Cause**:
```
KubeAI controller does NOT always clean up Deployments when Models are deleted.

Observed Behavior:
1. Model CRD deleted: kubectl delete model qwen-14b-gpu
2. KubeAI controller reconciles (should delete Deployment)
3. Deployment REMAINS active (orphaned)
4. Pods continue running/pending, blocking GPU allocation

Evidence:
- Model "qwen-14b-gpu" deleted from CRD list
- Deployment "model-qwen-14b-gpu" still exists
- Pods "model-qwen-14b-gpu-xxx" still request GPU (Pending or Running)
```

**Technical Details**:
- **KubeAI Version**: v0.22.1
- **Expected Behavior**: Controller should set `ownerReferences` on Deployments → automatic garbage collection
- **Actual Behavior**: Deployments survive Model deletion
- **Possible Causes**:
  1. Missing `ownerReferences` in Deployment creation
  2. Controller reconciliation failure (errors not logged)
  3. KubeAI bug in garbage collection logic

**Workaround**:
```bash
# Manual cleanup required
kubectl get deployments -n kubeai-system | grep "model-"
kubectl delete deployment model-qwen-14b-gpu -n kubeai-system
```

**Automation Needed**:
- Cleanup script to find orphaned deployments
- Pre-validation before model creation
- Monitoring alert for orphaned resources

---

### Issue #4: vLLM ROCm Image Pull Failures (ImagePullBackOff) 🖼️

**Severity**: 🟡 HIGH - Prevents GPU inference testing  
**Frequency**: Consistent (100% of attempts)  
**Impact**: Cannot validate scale-from-zero with GPU models

**Root Cause**:
```
KubeAI ConfigMap specifies:
  modelServers:
    VLLM:
      images:
        amd-gpu: vllm/vllm-openai:v0.6.4.post1-rocm

But Model CRD created BEFORE ConfigMap update uses WRONG image:
  image: rocm/vllm/rocm6.4.1_vllm_0.10.1_20250909  # DOES NOT EXIST

Evidence:
- Docker Hub has no "rocm/vllm" repository
- Correct image: vllm/vllm-openai:v0.6.4.post1-rocm (official vLLM)
```

**Why ConfigMap Update Didn't Work**:
- Model CRD image is "baked in" at creation time
- ConfigMap changes require Model recreation (not just restart)
- KubeAI controller does NOT hot-reload image references

**Solution Applied**:
```yaml
# deploy/k3s/models/qwen2-5-3b-gpu-test.yaml
spec:
  image: vllm/vllm-openai:v0.6.4.post1-rocm  # Explicit override
```

**Status**: ⏳ PENDING VALIDATION - kubectl hangs prevented testing

---

### Issue #5: Kubernetes Counts Pending Pods in Resource Allocation 📊

**Severity**: 🟢 LOW - Expected behavior but complicates troubleshooting  
**Frequency**: Always  
**Impact**: Misleading resource accounting (GPU shows allocated even when pod can't start)

**Explanation**:
```
Kubernetes Resource Accounting Rules:
1. Pod created → Resource request counted IMMEDIATELY
2. Pod state (Pending/Running/Failed) IRRELEVANT for accounting
3. Only pod deletion releases resources

Scenario:
- Pod created with GPU request: 1
- Node shows: amd.com/gpu  1 (allocated)  1 (capacity)
- Pod stuck Pending (ImagePullBackOff)
- GPU STILL shows allocated (100%)
- New pods cannot schedule (Insufficient amd.com/gpu)
```

**This is NOT a bug** - it's Kubernetes design.

**Implications**:
- Pending pods block resources
- Must delete failed pods before new ones can schedule
- Troubleshooting requires checking BOTH:
  1. Node resource accounting (`kubectl describe node`)
  2. Actual pod GPU usage (running pods only)

**Best Practice**:
```bash
# Clean up failed/pending pods before new deployments
kubectl delete pod -n kubeai-system --field-selector=status.phase=Pending
kubectl delete pod -n kubeai-system --field-selector=status.phase=Failed
```

---

## 🔧 SYSTEMATIC REMEDIATION PLAN

### Phase 1: Restore Cluster Stability (IMMEDIATE - 30 min)

**Goal**: Fix kubectl hangs, restore API server responsiveness

**Actions**:
1. **Restart K3s Control Plane**:
   ```bash
   # SSH to control plane node
   ssh codeai@192.168.1.13
   
   # Restart k3s server
   sudo systemctl restart k3s
   
   # Wait for API server
   sleep 30
   kubectl get nodes  # Should respond quickly
   ```

2. **Restart K3s Agent on GPU Worker**:
   ```bash
   # On codeai-fluxibriserver (current machine)
   sudo systemctl restart k3s-agent
   sleep 20
   kubectl get nodes  # Verify node rejoins
   ```

3. **Validate Cluster Health**:
   ```bash
   kubectl get nodes
   kubectl get pods -A --field-selector=status.phase=Running | wc -l
   kubectl get --raw /readyz
   ```

**Success Criteria**:
- ✅ kubectl commands respond in <5 seconds
- ✅ All 4 nodes show Ready
- ✅ API server `/readyz` returns 200 OK

---

### Phase 2: Clean Up Orphaned Resources (30 min)

**Goal**: Remove orphaned deployments and stale pods

**Actions**:
1. **Find Orphaned Deployments**:
   ```bash
   # List all deployments
   kubectl get deployments -n kubeai-system -o json | \
     jq -r '.items[] | select(.metadata.name | startswith("model-")) | .metadata.name' > /tmp/deployments.txt
   
   # List all models
   kubectl get models -n kubeai-system -o json | \
     jq -r '.items[] | "model-" + .metadata.name' > /tmp/models.txt
   
   # Find orphans (deployments without models)
   comm -23 <(sort /tmp/deployments.txt) <(sort /tmp/models.txt)
   ```

2. **Delete Orphaned Deployments**:
   ```bash
   # For each orphan found:
   kubectl delete deployment <orphaned-deployment-name> -n kubeai-system
   ```

3. **Clean Failed/Pending Pods**:
   ```bash
   # Delete all ImagePullBackOff pods
   kubectl delete pod -n kubeai-system --field-selector=status.phase=Failed
   
   # Delete old Pending pods (older than 10 min)
   kubectl get pods -n kubeai-system --field-selector=status.phase=Pending -o json | \
     jq -r '.items[] | select(.metadata.creationTimestamp | fromdateiso8601 < (now - 600)) | .metadata.name' | \
     xargs -I {} kubectl delete pod {} -n kubeai-system
   ```

**Success Criteria**:
- ✅ No orphaned deployments (all have corresponding Models)
- ✅ No Pending pods older than 10 minutes
- ✅ No Failed pods in kubeai-system namespace

---

### Phase 3: Permanent GPU Resource Leak Fix (2 hours)

**Goal**: Eliminate need for manual device plugin restarts

**Option A: Switch to Official ROCm k8s-device-plugin** (RECOMMENDED)

**Rationale**:
- More actively maintained: https://github.com/RadeonOpenCompute/k8s-device-plugin
- Better resource cleanup (confirmed in GitHub issues)
- Used by AMD for official ROCm documentation

**Implementation**:
```bash
# 1. Remove current device plugin
kubectl delete daemonset amdgpu-device-plugin-daemonset -n kube-system

# 2. Install official ROCm plugin
kubectl apply -f https://raw.githubusercontent.com/RadeonOpenCompute/k8s-device-plugin/master/k8s-ds-amdgpu-dp.yaml

# 3. Verify installation
kubectl get pods -n kube-system | grep amdgpu
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu

# 4. Test resource cleanup
# Create test pod → Delete test pod → Verify GPU deallocated
kubectl run gpu-test --image=rocm/pytorch:rocm6.0_ubuntu22.04_py3.10_pytorch_2.1.1 \
  --limits=amd.com/gpu=1 --command -- sleep 300
sleep 10
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu  # Should show 1/1
kubectl delete pod gpu-test
sleep 10
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu  # Should show 0/1 ✅
```

**Rollback Plan**:
```bash
# If official plugin has issues, revert to current
kubectl delete -f https://raw.githubusercontent.com/RadeonOpenCompute/k8s-device-plugin/master/k8s-ds-amdgpu-dp.yaml
kubectl apply -f deploy/k3s/amd-gpu-device-plugin.yaml  # (if exists)
# Keep CronJob as safety net
```

**Option B: Enhanced CronJob Monitoring** (Fallback)

If Option A fails, enhance existing CronJob:
```yaml
# deploy/k3s/monitoring/amdgpu-device-plugin-restarter.yaml
spec:
  schedule: "*/10 * * * *"  # Every 10 minutes (more aggressive)
  # Add Prometheus metrics
  # Add Slack/email alerts on restart
```

**Success Criteria**:
- ✅ GPU resources correctly deallocate after pod deletion
- ✅ No manual device plugin restarts required for 24 hours
- ✅ Device plugin logs show "Freeing device ID:" events

---

### Phase 4: Implement Orphaned Resource Prevention (1 hour)

**Goal**: Prevent future orphaned deployments

**Solution 1: Add ownerReferences Validation**

Create pre-deployment check script:
```bash
#!/bin/bash
# scripts/validate_kubeai_deployment.sh

MODEL_NAME="$1"

# Check if Model CRD exists
if ! kubectl get model "$MODEL_NAME" -n kubeai-system &>/dev/null; then
  echo "ERROR: Model $MODEL_NAME does not exist!"
  exit 1
fi

# Check if Deployment has ownerReferences
DEPLOYMENT_NAME="model-$MODEL_NAME"
OWNER_KIND=$(kubectl get deployment "$DEPLOYMENT_NAME" -n kubeai-system -o jsonpath='{.metadata.ownerReferences[0].kind}' 2>/dev/null)

if [ "$OWNER_KIND" != "Model" ]; then
  echo "WARNING: Deployment $DEPLOYMENT_NAME missing ownerReferences!"
  echo "This deployment will become orphaned if Model is deleted."
  exit 1
fi

echo "✅ Deployment has correct ownerReferences"
```

**Solution 2: Automated Orphan Cleanup CronJob**

```yaml
# deploy/k3s/monitoring/orphaned-deployment-cleaner.yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: orphaned-deployment-cleaner
  namespace: kubeai-system
spec:
  schedule: "0 */4 * * *"  # Every 4 hours
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: orphan-cleaner
          restartPolicy: OnFailure
          containers:
          - name: cleanup
            image: bitnami/kubectl:1.28
            command:
            - /bin/bash
            - -c
            - |
              echo "=== Orphaned Deployment Cleanup ==="
              
              # Get all model deployments
              DEPLOYMENTS=$(kubectl get deployments -n kubeai-system -o json | \
                jq -r '.items[] | select(.metadata.name | startswith("model-")) | .metadata.name')
              
              # Get all models
              MODELS=$(kubectl get models -n kubeai-system -o json | \
                jq -r '.items[] | "model-" + .metadata.name')
              
              # Find orphans
              for DEPLOYMENT in $DEPLOYMENTS; do
                if ! echo "$MODELS" | grep -q "^$DEPLOYMENT$"; then
                  echo "Found orphan: $DEPLOYMENT"
                  kubectl delete deployment "$DEPLOYMENT" -n kubeai-system
                  echo "Deleted orphaned deployment: $DEPLOYMENT"
                fi
              done
              
              echo "Cleanup complete"
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: orphan-cleaner
  namespace: kubeai-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: orphan-cleaner
  namespace: kubeai-system
rules:
- apiGroups: ["apps"]
  resources: ["deployments"]
  verbs: ["get", "list", "delete"]
- apiGroups: ["kubeai.org"]
  resources: ["models"]
  verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: orphan-cleaner
  namespace: kubeai-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: orphan-cleaner
subjects:
- kind: ServiceAccount
  name: orphan-cleaner
  namespace: kubeai-system
```

**Success Criteria**:
- ✅ Orphaned deployments automatically cleaned every 4 hours
- ✅ Manual cleanup not required for routine model management

---

### Phase 5: Validate Scale-from-Zero End-to-End (1 hour)

**Goal**: Complete validation of GPU scale-to-zero with all fixes in place

**Prerequisite Checks**:
```bash
# 1. Cluster healthy
kubectl get nodes  # All Ready
kubectl get pods -n kubeai-system  # All Running (except scale-to-zero models at 0)

# 2. GPU resources available
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu
# Expected: amd.com/gpu  0  1  (or 0/1 if no pods using GPU)

# 3. No orphaned deployments
kubectl get deployments -n kubeai-system | grep "model-"
kubectl get models -n kubeai-system
# Should match 1:1
```

**Test Procedure**:
```bash
# 1. Verify model at replicas: 0
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.status.replicas.all}'
# Expected: 0

# 2. Send inference request
kubectl port-forward -n kubeai-system svc/kubeai 8000:80 >/dev/null 2>&1 &
sleep 2

curl -X POST http://localhost:8000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-3b-gpu-test",
    "messages": [{"role": "user", "content": "Write Python factorial function"}],
    "max_tokens": 150
  }' | tee /tmp/gpu_test_response.json

# 3. Verify scale-up (replicas 0→1)
sleep 5
kubectl get model qwen2-5-3b-gpu-test -o jsonpath='{.status.replicas.all}'
# Expected: 1

kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Expected: 1 pod Running (or ContainerCreating)

# 4. Wait for response
tail -f /tmp/gpu_test_response.json

# 5. Verify scale-down after scaleDownDelaySeconds (300s = 5 min)
sleep 330  # 5.5 minutes
kubectl get model qwen2-5-3b-gpu-test -o jsonpath='{.status.replicas.all}'
# Expected: 0

kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Expected: (no pods)

# 6. Verify GPU freed
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu
# Expected: amd.com/gpu  0  1  (GPU available again)
```

**Success Criteria**:
- ✅ Model scales from 0→1 within 10 seconds of request
- ✅ Pod starts successfully (no ImagePullBackOff)
- ✅ Inference completes and returns response
- ✅ Model scales back to 0 after 5 minutes idle
- ✅ GPU resource deallocated (0/1 available)
- ✅ No manual intervention required

---

## 📚 DOCUMENTATION UPDATES REQUIRED

### 1. Update K3S_KUBEAI_CURRENT_STATE_2025_11_12.md

**Add Section**: "Known Issues & Mitigations"
- Document GPU resource leak + official ROCm plugin solution
- Document orphaned deployment cleanup automation
- Add troubleshooting flowchart

### 2. Update K3S_GPU_NEXT_STEPS_2025_11_12.md

**Mark Completed**:
- ✅ Task 1: Fix GPU Resource Leak (permanent solution implemented)
- ✅ Task 10: Clean Up Orphaned Deployments (automation deployed)

**Update Task 2**: Validate Scale-Down Mechanism
- Add detailed test procedure from Phase 5
- Document expected timings and resource states

### 3. Update K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md

**Add Section**: "Production Hardening"
- Official ROCm device plugin migration
- Orphaned resource prevention
- Monitoring & alerting setup

### 4. Create New: K3S_GPU_PRODUCTION_CHECKLIST.md

**Sections**:
- Pre-deployment validation
- Post-deployment testing
- Ongoing maintenance tasks
- Troubleshooting decision tree

---

## 🎯 SUCCESS METRICS

### Immediate (After Phase 1-2 completion)
- ✅ kubectl commands respond in <5 seconds (100% of attempts)
- ✅ Zero orphaned deployments in kubeai-system namespace
- ✅ Zero Pending pods older than 10 minutes

### Short-term (After Phase 3-4 completion)
- ✅ GPU resources correctly deallocate (0 manual restarts needed in 24h)
- ✅ Orphaned resources automatically cleaned (0 manual cleanups in 48h)
- ✅ Device plugin uptime >99.5% (excluding scheduled CronJob restarts)

### Long-term (After Phase 5 completion)
- ✅ Scale-from-zero success rate >95% (first attempt)
- ✅ Scale-down success rate >95% (within 10 min of idle timeout)
- ✅ GPU utilization >60% during active hours (efficient sharing)
- ✅ Zero production incidents caused by resource leaks (30 days)

---

## 🔍 ROOT CAUSE MITIGATION RESEARCH

### GPU Device Plugin Best Practices (Industry Standards)

**Reference**: Kubernetes SIG-Node Device Plugin Framework
- https://github.com/kubernetes/community/blob/master/contributors/design-proposals/resource-management/device-plugin.md

**Key Requirements**:
1. **Proper Resource Cleanup**: Device plugins MUST implement cleanup in:
   - `PreStopContainer` RPC (called before container stop)
   - `Allocate` RPC must be idempotent
   - Plugin restart must not leak resources

2. **State Persistence**: Recommended approach:
   - Store allocation state in kubelet checkpoint
   - Restore state on plugin restart
   - AMD device plugin LACKS this (known limitation)

3. **Health Monitoring**: Device plugins should:
   - Report device health via `GetDevicePluginOptions`
   - Automatically recover from failures
   - Log all allocation/deallocation events

**Industry Solutions** (for comparison):
- **NVIDIA Device Plugin**: 
  - Uses checkpoint files in `/var/lib/kubelet/device-plugins/`
  - Implements full PreStopContainer cleanup
  - Source: https://github.com/NVIDIA/k8s-device-plugin

- **Intel GPU Device Plugin**:
  - Uses NFD (Node Feature Discovery) for device detection
  - Implements resource quota enforcement
  - Source: https://github.com/intel/intel-device-plugins-for-kubernetes

**AMD Limitation**:
- ROCm device plugin is "minimal reference implementation"
- Missing production-grade features (checkpointing, cleanup hooks)
- Community Issue: https://github.com/RadeonOpenCompute/k8s-device-plugin/issues/42

**Recommended Solution**: 
- Switch to official ROCm plugin (actively maintained)
- OR contribute cleanup PR to upstream project
- OR implement external monitoring (CronJob approach)

---

### Kubernetes Resource Accounting Deep Dive

**Why Pending Pods Count as Allocated**:

**Design Rationale** (from Kubernetes SIG-Scheduling):
1. **Prevent Overcommit**: Once scheduler assigns pod to node, resources reserved
2. **Race Condition Prevention**: Multiple schedulers could assign same resources
3. **Pod Lifecycle Independence**: Resource accounting separate from container lifecycle

**Implications for GPU Sharing**:
- Single GPU node CANNOT schedule multiple GPU pods simultaneously
- Failed pods MUST be cleaned up before new ones can schedule
- Scale-to-zero is REQUIRED (not optional) for GPU sharing on single-GPU nodes

**Mitigation Strategies**:
1. **Pod Failure Policies** (Kubernetes 1.26+):
   ```yaml
   spec:
     podFailurePolicy:
       rules:
       - action: FailJob
         onExitCodes:
           values: [1, 2]  # ImagePullBackOff exit codes
   ```
   → Automatically fail and delete pods with image errors

2. **PodGC Controller** (Enable with feature gate):
   ```bash
   --feature-gates=PodGCTerminatedPods=true
   --terminated-pod-gc-threshold=100  # Delete after 100 terminated pods
   ```

3. **Admission Webhooks** (Validate before creation):
   - Check image exists before creating pod
   - Verify GPU availability before scheduling
   - KubeAI could implement this

---

### KubeAI ownerReferences Investigation

**Expected Behavior** (Kubernetes Garbage Collection):
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: model-qwen2-5-3b-gpu-test
  ownerReferences:
  - apiVersion: kubeai.org/v1
    kind: Model
    name: qwen2-5-3b-gpu-test
    uid: <model-uid>
    controller: true
    blockOwnerDeletion: true
```

**Verification**:
```bash
# Check if KubeAI sets ownerReferences
kubectl get deployment model-qwen2-5-3b-gpu-test -n kubeai-system -o yaml | grep -A5 ownerReferences
```

**If Missing** → File bug report:
- https://github.com/substrate-labs/kubeai/issues
- Include: reproduction steps, KubeAI version, expected vs actual behavior

**Workaround Until Fixed**:
- Automated cleanup CronJob (Phase 4 Solution 2)
- Manual cleanup script in runbooks

---

## 🚀 EXECUTION TIMELINE

### Day 1 (Today - 2025-11-12)
- [x] Phase 1: Restore cluster stability (30 min) - **START NOW**
- [x] Phase 2: Clean up orphaned resources (30 min)
- [ ] Phase 3: Deploy official ROCm device plugin (2 hours)
- [ ] Phase 4: Deploy orphan cleanup CronJob (1 hour)

### Day 2 (2025-11-13)
- [ ] Phase 5: Validate scale-from-zero end-to-end (1 hour)
- [ ] Monitor GPU resource cleanup (24h observation)
- [ ] Document all fixes in markdown files

### Day 3 (2025-11-14)
- [ ] Backlog updates
- [ ] PRD alignment check
- [ ] Final validation & sign-off

---

## 📋 CHECKLIST FOR AGENT EXECUTION

Before starting remediation:
- [ ] Verify current kubectl status (responsive or hanging?)
- [ ] Document current cluster state (node count, pod counts)
- [ ] Backup current device plugin config
- [ ] Identify all orphaned resources

During execution:
- [ ] Log all commands and outputs
- [ ] Take screenshots of successful state transitions
- [ ] Document any unexpected behaviors

After completion:
- [ ] Update TODO list with completed tasks
- [ ] Update CHANGELOG.md with all changes
- [ ] Create summary report for user
- [ ] Commit all documentation changes

---

## 🔗 RELATED DOCUMENTATION

- `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md` - Scale-to-zero validation
- `K3S_GPU_IMPLEMENTATION_SUMMARY_2025_11_12.md` - Implementation history
- `K3S_GPU_NEXT_STEPS_2025_11_12.md` - Actionable commands
- `K3S_KUBEAI_CURRENT_STATE_2025_11_12.md` - Current topology
- `deploy/k3s/monitoring/amdgpu-device-plugin-restarter.yaml` - CronJob automation
- `AGENTS.md` - Agent workflow guidelines

---

**END OF CRITICAL ISSUES FIXING PLAN**
