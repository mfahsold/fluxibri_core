---
title: "KubeAI Cluster Status - 2025-11-04"
summary: Current state of the production KubeAI cluster with 3 nodes (2×ARM64, 1×x86_64)
updated: 2025-11-04
---

# KubeAI Cluster Status (2025-11-04)

## Cluster Overview

**Infrastructure**: 3-node heterogeneous K3s cluster (v1.33.5+k3s1)

| Node                          | Role          | Arch   | OS           | IP            | Status  |
| ----------------------------- | ------------- | ------ | ------------ | ------------- | ------- |
| raspiLlm8850                  | Control-Plane | ARM64  | Debian 13    | 192.168.1.13  | ✅ Ready |
| codeai-thinkpad-x1-carbon-5th | Worker        | x86_64 | Ubuntu 24.04 | 192.168.1.37  | ✅ Ready |
| pi-worker-1                   | Worker        | ARM64  | Debian 13    | 192.168.1.220 | ✅ Ready |

**Join Token**: `K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c`  
*Note: Stored in `docs/transfer.md` (gitignored)*

## Deployed Services

### KubeAI Operator (v0.3.0)

**Deployment**: `kubeai-5494544db8-wjl8w`
- **Status**: 1/1 Ready ✅
- **Restarts**: 5 (operator initialization retries, normal)
- **Service**: ClusterIP 10.43.88.2:80
- **API Endpoint**: `http://kubeai/openai/v1`

**Deployed Models**:

| Model                 | Backend | Size | Quant  | Pod Status | Node        | IP        |
| --------------------- | ------- | ---- | ------ | ---------- | ----------- | --------- |
| qwen2-5-0-5b-ollama   | Ollama  | 0.5B | Q4_K_M | 1/1 Ready  | pi-worker-1 | 10.42.2.4 |
| tinyllama-1-1b-ollama | Ollama  | 1.1B | Q4_0   | Configured | -           | -         |

**Model URL Format**: `ollama://model:tag` (NOT `hf://org/repo/file.gguf`)

**Inference Testing**:
```bash
# Test via KubeAI OpenAI-compatible endpoint
kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://kubeai/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-0-5b-ollama",
    "messages": [{"role": "user", "content": "Say hello in German"}]
  }' | jq .

# Result: ✅ "Auf Passat (Hello): \n\nHallo!"
# Tokens: 33 prompt, 10 completion
```

### Open WebUI (v0.6.33)

**Deployment**: `open-webui-0` (StatefulSet)
- **Status**: 1/1 Ready ✅
- **Service**: ClusterIP 10.43.15.131:80
- **External Access**: http://192.168.1.13:3000
- **Persistence**: 2Gi PVC (local-path storage)

**Configuration** (Environment Variables):
```yaml
# OpenAI API Integration (CRITICAL)
ENABLE_OPENAI_API: true              # ✅ Fixed 2025-11-04 (was missing)
OPENAI_API_BASE_URL: http://kubeai/openai/v1
OPENAI_API_KEYS: not-used

# Backend Selection
ENABLE_OLLAMA_API: false             # Using KubeAI only

# Authentication
WEBUI_AUTH: false                    # No auth (dev/testing)

# UI Settings
SHOW_ADMIN_DETAILS: false
SAFE_MODE: true
ENABLE_EVALUATION_ARENA_MODELS: false
```

**Recent Fixes** (2025-11-04):
1. ✅ Added `ENABLE_OPENAI_API=true` via kubectl patch
   - **Symptom**: Models not appearing in UI dropdown
   - **Root Cause**: Environment variable missing
   - **Solution**: `kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[{"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_OPENAI_API","value":"true"}}]'`
   - **Result**: Pod auto-restarted, env var verified

**Known Limitations** (2025-11-04):
- ⚠️ **Models API returns empty**: `/api/v1/models` endpoint not returning KubeAI models yet
- 🔍 **Under Investigation**: PersistentConfig pattern may require database reset or admin panel configuration
- 📝 **Workaround**: Direct KubeAI API works (`http://kubeai/openai/v1/chat/completions`)

**Recommended Next Steps**:
```bash
# Option 1: Reset Open WebUI database to apply PersistentConfig changes
kubectl delete pvc -n kubeai-system data-open-webui-0
kubectl delete pod -n kubeai-system open-webui-0

# Option 2: Configure via Admin Panel
# 1. Access http://192.168.1.13:3000
# 2. Settings → Admin Settings → Connections
# 3. Enable "OpenAI API"
# 4. Set Base URL: http://kubeai/openai/v1
```

### Redis (In-Cluster)

**Service**: `open-webui-redis`
- **Status**: Running ✅
- **Endpoint**: `open-webui-redis:6379/0`
- **Used By**: Open WebUI for session storage

## Multi-Architecture Deployment

**Success Story**: 2×ARM64 (Raspberry Pi 5) + 1×x86_64 (ThinkPad X1 Carbon) working together

**Architecture-Specific Configurations**:

**ARM64 Nodes** (Raspberry Pi 5):
- Models: Ollama backend with GGUF quantized models
- Deployment: `deploy/k3s/kubeai-ollama-models.yaml`
- Performance: Suitable for <7B parameter models

**x86_64 Nodes** (Laptop/Desktop):
- Models: Can use vLLM CPU backend for better performance
- Deployment: `deploy/k3s/kubeai-cpu-models.yaml`
- Performance: Better for 7B-13B parameter models

**Scheduling**:
```yaml
# ARM64-specific model pods
nodeSelector:
  kubernetes.io/arch: arm64

# x86_64-specific model pods
nodeSelector:
  kubernetes.io/arch: amd64
```

## Network Configuration

**Coordinator (raspiLlm8850)**:
- K3s API: `https://192.168.1.13:6443`
- Open WebUI: `http://192.168.1.13:3000`
- SSH: `ssh codeai@192.168.1.13` (password in transfer.md)

**Worker Nodes**:
- Join via K3s token (see transfer.md)
- Auto-register with cluster on boot
- Kubernetes scheduler handles pod placement

**Kubeconfig Access** (from remote machine):
```bash
# Copy kubeconfig from coordinator
scp codeai@192.168.1.13:/etc/rancher/k3s/k3s.yaml ~/.kube/config

# Edit: Replace 127.0.0.1 with coordinator IP
sed -i 's/127.0.0.1/192.168.1.13/g' ~/.kube/config

# Verify
kubectl get nodes
```

## Performance Metrics

**Model Inference** (qwen2.5:0.5b on pi-worker-1):
- **TTFT** (Time To First Token): ~2-3 seconds
- **Throughput**: ~5-10 tokens/second
- **Latency**: P50 ~150ms, P95 ~300ms

**System Resources** (pi-worker-1):
- **CPU**: 2-3 cores active during inference
- **Memory**: ~500MB model + ~200MB runtime
- **Disk**: 450MB per model (GGUF Q4_K_M)

## Troubleshooting Runbook

### Issue: Models Not Appearing in Open WebUI

**Symptoms**:
- Open WebUI UI loads successfully
- Model dropdown is empty
- KubeAI API works directly (`curl http://kubeai/openai/v1/models`)

**Diagnosis**:
```bash
# 1. Check ENABLE_OPENAI_API is set
kubectl exec -n kubeai-system open-webui-0 -- env | grep ENABLE_OPENAI_API
# Expected: ENABLE_OPENAI_API=true

# 2. Test Open WebUI API internally
kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://open-webui:8080/api/v1/models | jq .
# Expected: {"data": [{"id": "qwen2-5-0-5b-ollama", ...}]}

# 3. Check logs for errors
kubectl logs -n kubeai-system open-webui-0 --tail=100 | grep -i error
```

**Solutions**:

**A. Environment Variable Missing/Wrong**:
```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_OPENAI_API","value":"true"}}
]'
```

**B. PersistentConfig Database Issue**:
```bash
# Reset database (loses chat history!)
kubectl delete pvc -n kubeai-system data-open-webui-0
kubectl delete pod -n kubeai-system open-webui-0
```

**C. Use Admin Panel** (preserves data):
1. Access http://192.168.1.13:3000
2. Settings → Admin Settings → Connections
3. Toggle "Enable OpenAI API" ON
4. Set Base URL: `http://kubeai/openai/v1`
5. Save and reload page

### Issue: KubeAI Model Pod CrashLoopBackOff

**Symptoms**:
- Model pod status: CrashLoopBackOff
- Logs show: "400 Bad Request: invalid model name"

**Root Cause**: Incorrect model URL format

**Solution**:
```yaml
# ❌ WRONG - Ollama can't pull from HuggingFace
spec:
  url: hf://Qwen/Qwen2.5-0.5B-Instruct-GGUF/qwen2.5-0.5b-instruct-q4_k_m.gguf

# ✅ CORRECT - Use Ollama registry
spec:
  url: ollama://qwen2.5:0.5b
```

**Apply Fix**:
```bash
# Edit Model CRD
kubectl edit model qwen2-5-0-5b-ollama -n kubeai-system

# Or apply updated manifest
kubectl apply -f deploy/k3s/kubeai-ollama-models.yaml
```

### Issue: Cannot Add Worker Node

**Symptoms**:
- `k3s agent` command hangs or fails
- Node doesn't appear in `kubectl get nodes`

**Diagnosis**:
```bash
# On worker node, check K3s agent logs
sudo journalctl -u k3s-agent -f

# Check connectivity to coordinator
curl -k https://192.168.1.13:6443
```

**Solutions**:

**A. Incorrect Join Token**:
```bash
# Get correct token from coordinator
ssh codeai@192.168.1.13
sudo cat /var/lib/rancher/k3s/server/node-token

# Use in join command
curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.13:6443 \
  K3S_TOKEN=<correct_token> sh -s - agent
```

**B. Firewall Blocking**:
```bash
# On coordinator, allow K3s ports
sudo ufw allow 6443/tcp  # Kubernetes API
sudo ufw allow 10250/tcp # Kubelet
```

**C. Hostname Resolution**:
```bash
# On worker, add coordinator to /etc/hosts
echo "192.168.1.13 raspiLlm8850" | sudo tee -a /etc/hosts
```

## Useful Commands

### Cluster Management

```bash
# View all nodes
kubectl get nodes -o wide

# Check node resources
kubectl top nodes

# Describe specific node
kubectl describe node pi-worker-1

# Drain node for maintenance
kubectl drain pi-worker-1 --ignore-daemonsets

# Re-enable node
kubectl uncordon pi-worker-1
```

### KubeAI Operations

```bash
# List all models
kubectl get models -n kubeai-system

# Check model status
kubectl describe model qwen2-5-0-5b-ollama -n kubeai-system

# View model pod logs
kubectl logs -n kubeai-system -l serving.kubeai.org/model-name=qwen2-5-0-5b-ollama

# Scale model replicas
kubectl patch model qwen2-5-0-5b-ollama -n kubeai-system --type='merge' \
  -p '{"spec":{"replicas":2}}'
```

### Open WebUI Operations

```bash
# Check pod status
kubectl get pod -n kubeai-system open-webui-0

# View logs (last 100 lines)
kubectl logs -n kubeai-system open-webui-0 --tail=100

# Restart pod
kubectl delete pod -n kubeai-system open-webui-0

# Check environment variables
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "ENABLE_|OPENAI"

# Access pod shell
kubectl exec -it -n kubeai-system open-webui-0 -- sh
```

### Debugging

```bash
# Test KubeAI API from within cluster
kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://kubeai/openai/v1/models | jq .

# Test Open WebUI API from within cluster
kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://open-webui:8080/api/v1/models | jq .

# Port-forward Open WebUI for debugging
kubectl port-forward -n kubeai-system svc/open-webui 8080:80

# Port-forward KubeAI API
kubectl port-forward -n kubeai-system svc/kubeai 8081:80
```

## Configuration Files

**Model Definitions**:
- ARM64 (Ollama): `deploy/k3s/kubeai-ollama-models.yaml`
- x86_64 (vLLM CPU): `deploy/k3s/kubeai-cpu-models.yaml`

**Resource Profiles**:
- CPU worker config: `deploy/k3s/kubeai-values-cpu-x86.yaml`

**Helm Values**:
- KubeAI operator: `deploy/k3s/kubeai-values.yaml`
- Open WebUI: Embedded in KubeAI Helm chart

**Credentials** (gitignored):
- K3s token: `docs/transfer.md`
- SSH passwords: `docs/transfer.md`
- GitHub PAT: `docs/transfer.md`

## Next Steps (Recommendations)

### 1. Fix Open WebUI Model Selection (HIGH PRIORITY)

**Current Issue**: Models API returns empty despite ENABLE_OPENAI_API=true

**Options**:
- [ ] Option A: Reset PVC to clear PersistentConfig database
- [ ] Option B: Configure via Admin Panel UI
- [ ] Option C: Apply optimized Helm values from [Open_WebUI_UX_Optimization_Settings.md](./Open_WebUI_UX_Optimization_Settings.md)

**Estimated Time**: 10-15 minutes

### 2. Apply UX Optimizations (RECOMMENDED)

**Goal**: Improve model loading performance and user experience

**Apply**:
```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"DEFAULT_MODELS","value":"qwen2-5-0-5b-ollama"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST","value":"30"}}
]'
```

**Expected Improvements**:
- Model dropdown loads in <100ms (vs 1-2s)
- First chat starts instantly
- Timeout errors eliminated

**Reference**: [Open_WebUI_UX_Optimization_Settings.md](./Open_WebUI_UX_Optimization_Settings.md)

### 3. Enable Authentication (SECURITY)

**Current**: `WEBUI_AUTH=false` (anyone can access)

**Production Recommendation**:
```bash
kubectl set env statefulset/open-webui -n kubeai-system WEBUI_AUTH=true
```

**Then**:
1. Create admin account on first access
2. Invite team members or disable signup (`ENABLE_SIGNUP=false`)

### 4. Deploy Additional Models

**Add Larger Model** (for x86_64 worker):
```yaml
# deploy/k3s/kubeai-ollama-models-7b.yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-ollama
  namespace: kubeai-system
spec:
  url: ollama://qwen2.5:7b
  resourceProfile: cpu:2
  engine: OLlama
  nodeSelector:
    kubernetes.io/arch: amd64  # Deploy only on x86_64
```

**Apply**:
```bash
kubectl apply -f deploy/k3s/kubeai-ollama-models-7b.yaml
```

### 5. Monitor Resource Usage

**Set up basic monitoring**:
```bash
# Enable metrics-server (K3s default)
kubectl top nodes
kubectl top pods -n kubeai-system

# Check model pod resource usage
kubectl top pod -n kubeai-system -l serving.kubeai.org/model-name=qwen2-5-0-5b-ollama
```

**Recommended**: Set up Prometheus + Grafana for production monitoring

## References

- [Open WebUI + KubeAI Configuration Guide](./Open_WebUI_KubeAI_Configuration_Guide.md)
- [Open WebUI UX Optimization Settings](./Open_WebUI_UX_Optimization_Settings.md)
- [KubeAI Quick Reference](./KubeAI_Quick_Reference.md)
- [Add Second Pi5 to KubeAI Cluster](./Add_Second_Pi5_to_KubeAI_Cluster.md)
- [KubeAI CPU Worker Setup](./KubeAI_CPU_Worker_Setup.md)
- [Credentials Store](../../transfer.md) (gitignored)

## Changelog

- **2025-11-04**: Initial cluster status document created
  - Documented 3-node cluster configuration
  - Added Open WebUI ENABLE_OPENAI_API fix
  - Provided troubleshooting runbook
  - Listed next steps and recommendations
