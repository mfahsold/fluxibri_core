---
title: "Multi-Arch Exo Deployment Checklist"
summary: "Pre-deployment verification steps when build completes"
updated: 2026-01-06
---

# Multi-Architecture Exo Deployment Checklist

## Pre-Build Status ✓
- [x] Dockerfile.exo-multiarch created and optimized
- [x] Docker buildx distributed builders configured (7 nodes)
- [x] Registry (192.168.1.12:5000) ready and accessible
- [x] Build command: `docker buildx build --platform linux/amd64,linux/arm64`
- [x] Deployment script prepared: `scripts/deploy-multiarch-exo.sh`

## Build Completion Steps (When log shows "pushing manifest")

### 1. Verify Build Success ✓ When Done
```bash
# Check for success messages in build log
tail -20 /tmp/exo-multiarch-build.log | grep -i "pushed\|successfully\|digest"

# Expected output:
# #15 pushing manifest sha256:...-amd64
# #16 pushing manifest sha256:...-arm64
# sha256:FULL_DIGEST_HERE
```

### 2. Verify Multi-Arch Manifest in Registry
```bash
# Check if both platforms exist
curl -s https://192.168.1.12:5000/v2/exo/manifests/multiarch | jq '.manifests[] | .platform.architecture'

# Expected output:
# "amd64"
# "arm64"

# Alternative (HTTP if HTTPS fails):
curl -s http://192.168.1.12:5000/v2/exo/manifests/multiarch | jq .
```

### 3. Verify Image Tags
```bash
# Check that both multiarch and latest tags exist
curl -s https://192.168.1.12:5000/v2/exo/tags/list | jq '.tags'

# Expected output includes: ["multiarch", "latest", "arm64", ...]
```

## Deployment Steps

### 4. Update Exo DaemonSet (Enable Both Architectures)

**Option A: Use automation script** (Recommended)
```bash
bash scripts/deploy-multiarch-exo.sh
```

**Option B: Manual deployment**
```bash
# Update nodeAffinity to include both amd64 and arm64
kubectl patch daemonset exo-node -n kubeai-system --type='json' -p='[
  {
    "op": "replace",
    "path": "/spec/template/spec/affinity/nodeAffinity/requiredDuringSchedulingIgnoredDuringExecution/nodeSelectorTerms/0/matchExpressions/0/values",
    "value": ["amd64", "arm64"]
  }
]'

# Update image reference to multiarch
kubectl set image daemonset/exo-node -n kubeai-system exo=192.168.1.12:5000/exo:multiarch --record
```

### 5. Monitor Pod Rollout
```bash
# Watch pods transition to Running
kubectl get pods -n kubeai-system -l app=exo -w

# Expected progression:
# 1. 4 pods running (ARM64 nodes)
# 2. 3 new pods appear (AMD64 nodes) with "Pulling" status
# 3. 3 new pods transition to "Running"
# 4. Final: 7/7 Running
```

### 6. Verify Pod Distribution (Each Node Gets One)
```bash
# List all Exo pods with node assignments
kubectl get pods -n kubeai-system -l app=exo -o wide

# Expected output (7 pods, one per node):
# NAME                          READY   NODE                   IP
# exo-node-xxxxx                1/1     codeai-snapdragon      192.168.1.237
# exo-node-yyyyy                1/1     codeaijetson-desktop   192.168.1.15
# exo-node-zzzzz                1/1     raspillm8850           192.168.1.12
# exo-node-aaaaa                1/1     pi-worker-1            192.168.1.17
# exo-node-bbbbb                1/1     codeai-esprimo-q958    192.168.1.157
# exo-node-ccccc                1/1     codeai-fluxibriserver  192.168.1.16
# exo-node-ddddd                1/1     codeai-worker-amd64    192.168.1.37

# Verify 7 unique nodes
kubectl get pods -n kubeai-system -l app=exo -o wide --no-headers | awk '{print $NF}' | sort -u | wc -l
# Should output: 7
```

## Validation Steps

### 7. Test Service Connectivity
```bash
# Get service IP
EXNO_IP=$(kubectl get svc -n kubeai-system exo-api -o jsonpath='{.spec.clusterIP}')
echo "Service IP: $EXNO_IP"

# Test endpoint reachability
kubectl run -it --rm debug-pod --image=curlimages/curl --restart=Never -- \
  curl -s http://exo-api.kubeai-system:80/v1/models | head -c 500
```

### 8. Test Inference on Each Architecture

**On ARM64 node (Snapdragon - requires OpenCL or CPU):**
```bash
# Forward from an ARM64 pod
POD_ARM64=$(kubectl get pods -n kubeai-system -l app=exo -o jsonpath='{.items[?(@.spec.nodeName=="codeai-snapdragon")].metadata.name}')

kubectl exec -it -n kubeai-system $POD_ARM64 -- \
  curl -X POST http://localhost:8000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "phi-2",
      "messages": [{"role": "user", "content": "Test from ARM64"}]
    }' | jq .usage
```

**On AMD64 node (esprimo-q958):**
```bash
# Forward from an AMD64 pod
POD_AMD64=$(kubectl get pods -n kubeai-system -l app=exo -o jsonpath='{.items[?(@.spec.nodeName=="codeai-esprimo-q958")].metadata.name}')

kubectl exec -it -n kubeai-system $POD_AMD64 -- \
  curl -X POST http://localhost:8000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "phi-2",
      "messages": [{"role": "user", "content": "Test from AMD64"}]
    }' | jq .usage
```

### 9. Verify GPU Acceleration (GPU nodes only)

**Jetson (ARM64 CUDA):**
```bash
POD_JETSON=$(kubectl get pods -n kubeai-system -l app=exo -o jsonpath='{.items[?(@.spec.nodeName=="codeaijetson-desktop")].metadata.name}')
kubectl exec -it -n kubeai-system $POD_JETSON -- \
  python -c "import tinygrad; from tinygrad.device import Device; print(f'GPU Backend: {Device.DEFAULT}')"
# Expected: GPU Backend: CUDA (or simpler message showing CUDA detected)
```

**RPi5 (ARM64 VideoCore - no GPU):**
```bash
POD_PI5=$(kubectl get pods -n kubeai-system -l app=exo -o jsonpath='{.items[?(@.spec.nodeName=="raspillm8850")].metadata.name}')
kubectl exec -it -n kubeai-system $POD_PI5 -- \
  python -c "import tinygrad; from tinygrad.device import Device; print(f'Backend: {Device.DEFAULT}')"
# Expected: Backend: CPU or CLANG (fallback)
```

### 10. Check Cluster Metrics
```bash
# Monitor resource usage across all nodes
kubectl top nodes

# Expected: All 7 nodes listed
# 192.168.1.12, .15, .17, .237 (ARM64)
# 192.168.1.157, .16, .37 (AMD64)

# Check per-pod resource usage
kubectl top pods -n kubeai-system | grep exo | head -7

# Expected: 7 Exo pods with CPU/memory readings
```

## Post-Deployment Checks

### 11. Verify Image Architecture in Running Pods

**Verify actual binary architecture matches node:**
```bash
# Check a running pod's arch
POD=$(kubectl get pods -n kubeai-system -l app=exo -o name | head -1)
kubectl exec -it -n kubeai-system $POD -- file /usr/local/bin/python
# Expected: ELF 64-bit LSB executable (or ARM64 variant)

# Or check via node architecture
kubectl get pods -n kubeai-system -l app=exo -o json | \
  jq '.items[] | "\(.metadata.name): \(.spec.nodeName)" ' | \
  while read pod_node; do
    pod=$(echo $pod_node | cut -d: -f1 | tr -d ' "')
    node=$(echo $pod_node | cut -d: -f2 | tr -d ' "')
    arch=$(kubectl get node $node -o jsonpath='{.status.nodeInfo.architecture}')
    echo "$pod on $node (arch: $arch)"
  done
```

### 12. Performance Baseline Test

**Quick throughput test (5 requests each node):**
```bash
# Test model: phi-2 (smallest, fastest)
for i in {1..5}; do
  time kubectl run -it --rm=true inference-test-$i \
    --image=curlimages/curl \
    --restart=Never -- \
    curl -X POST http://exo-api.kubeai-system/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{
        "model": "phi-2",
        "messages": [{"role":"user","content":"Hi"}],
        "max_tokens": 100
      }' | jq '.usage.completion_tokens'
done
```

## Troubleshooting (If Issues Occur)

### Pods Stuck in ImagePullBackOff
```bash
# Check image pull status
kubectl describe pod <pod-name> -n kubeai-system

# Manually pull image on node
ssh codeai@<node-ip> "sudo crictl pull 192.168.1.12:5000/exo:multiarch"

# Restart pod
kubectl delete pod <pod-name> -n kubeai-system
```

### Pods Error with "exec format error"
```bash
# This means ARM64 image running on AMD64 (or vice versa)
# Verify image is true multi-arch manifest:
curl -s https://192.168.1.12:5000/v2/exo/manifests/multiarch | jq '.manifests[] | .platform'

# If only one platform, rebuild with:
# docker buildx build --platform linux/amd64,linux/arm64 ... --push
```

### Service Not Responding
```bash
# Check service exists
kubectl get svc -n kubeai-system exo-api

# Check endpoints are populated
kubectl get endpoints -n kubeai-system exo-api

# Check for iptables rules
kubectl get networkpolicies -n kubeai-system
```

## Rollback Plan (If Needed)

```bash
# Revert to ARM64-only deployment
kubectl patch daemonset exo-node -n kubeai-system --type='json' -p='[
  {
    "op": "replace",
    "path": "/spec/template/spec/affinity/nodeAffinity/requiredDuringSchedulingIgnoredDuringExecution/nodeSelectorTerms/0/matchExpressions/0/values",
    "value": ["arm64"]
  }
]'

# Revert image to known-good arm64
kubectl set image daemonset/exo-node -n kubeai-system exo=192.168.1.12:5000/exo:arm64

# Wait for rollout
kubectl rollout status daemonset/exo-node -n kubeai-system
```

## Success Criteria ✅

- [ ] Build completes without errors
- [ ] Multiarch manifest exists with both amd64 + arm64 layers
- [ ] 7 pods Running across all nodes
- [ ] Service responds to /v1/models request
- [ ] Each pod can execute inference
- [ ] Metrics show resource usage on all nodes

---

**Build Status:** Running (as of 2026-01-06 21:26 UTC)  
**Expected Completion:** ~21:35-21:40 UTC  
**Next Steps:** Execute this checklist immediately upon build completion
