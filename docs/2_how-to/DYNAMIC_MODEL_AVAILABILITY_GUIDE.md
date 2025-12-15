# Dynamic Model Availability Guide
**For OpenWebUI, n8n, and ComfyUI in Fluxibri**

## Executive Summary

None of the UIs (OpenWebUI, n8n, ComfyUI) have **built-in automatic model hiding** based on Kubernetes replica availability. This guide provides workarounds and monitoring tools for each system.

---

## System Overview

### OpenWebUI (LLM Chat Interface)
- **Status**: ❌ No built-in availability detection
- **Behavior**: Shows all models from KubeAI API, fails on selection if unavailable
- **Solution**: Manual model filter + health check script

### n8n (Workflow Automation)
- **Status**: ⚠️ Partial - requires custom workflow
- **Behavior**: Workflows fail if calling unavailable models
- **Solution**: Import provided workflow template for monitoring

### ComfyUI (Image Generation)
- **Status**: ✅ Automatic filesystem-based detection
- **Behavior**: Only shows models present in persistent volumes
- **Solution**: Works automatically when GPU node is available

---

## Quick Start: Health Checks

### 1. Check KubeAI LLM Models
```bash
./scripts/check-model-availability.sh
```

**Output:**
- ✓ **ACTIVE**: Ready to serve immediately
- ⏸️ **SCALED TO ZERO**: Will auto-start on request (15-60s delay)
- ✗ **UNAVAILABLE**: Node offline or resource constraints

### 2. Check ComfyUI Status
```bash
./scripts/check-comfyui-availability.sh
```

**Output:**
- Pod status and node assignment
- GPU availability
- Available Stable Diffusion models
- Persistent volume status

---

## Solution 1: OpenWebUI Manual Filter

### Current Issue
```bash
# KubeAI returns ALL configured models
curl http://kubeai/openai/v1/models
# Returns: qwen2-5-14b-instruct (even if 0/0 replicas ready)
```

OpenWebUI displays all models, including unavailable ones.

### Temporary Fix

**Edit OpenWebUI environment variables:**

```yaml
# deploy/k3s/kubeai-values-open-webui-enhanced.yaml
- name: DEFAULT_MODELS
  value: "deepseek-coder-6-7b,qwen2-5-7b,qwen2-5-14b-instruct"
  # Only list models that can start (have working nodes)
```

**Apply changes:**
```bash
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml

kubectl rollout restart statefulset/open-webui -n kubeai-system
```

### Dynamic Detection (Future)

**Option A:** Poll health check script from frontend
```javascript
// In OpenWebUI custom JS (if supported)
fetch('/api/model-availability')
  .then(res => res.json())
  .then(data => filterModels(data.available_models));
```

**Option B:** Feature request to KubeAI
- GitHub: https://github.com/kubeai-project/kubeai/issues
- Request: Filter `/v1/models` endpoint by `status.replicas.ready > 0`

---

## Solution 2: n8n Workflow Monitoring

### Import Workflow Template

1. **Access n8n**: https://n8n.fluxibri.lan

2. **Import workflow:**
   ```bash
   # Copy workflow JSON
   cat workflows/n8n-kubeai-model-monitor.json
   ```

   - n8n UI → Workflows → Import from File
   - Select `n8n-kubeai-model-monitor.json`

3. **Setup Kubernetes API Access:**

   n8n needs permission to read Model CRDs:

   ```bash
   # Create ServiceAccount and permissions
   kubectl create serviceaccount n8n -n kubeai-system

   kubectl create clusterrole n8n-model-reader \
     --verb=get,list \
     --resource=models.kubeai.org

   kubectl create clusterrolebinding n8n-model-reader \
     --clusterrole=n8n-model-reader \
     --serviceaccount=kubeai-system:n8n

   # Get token for n8n
   kubectl create token n8n -n kubeai-system --duration=8760h
   ```

4. **Configure HTTP Header Auth in n8n:**
   - Credentials → Add Credential → HTTP Header Auth
   - Name: `k8s-api-token`
   - Header Name: `Authorization`
   - Header Value: `Bearer <token-from-above>`

5. **Activate workflow:**
   - Open imported workflow
   - Click "Test Workflow"
   - Verify output shows model availability
   - Activate (toggle in top-right)

### Workflow Features

- ✅ Polls KubeAI every 5 minutes
- ✅ Checks Kubernetes Model CRD replica status
- ✅ Stores results in global variable `kubeai_model_availability`
- ✅ Sends alerts when models become unavailable (optional)

### Use in Other Workflows

```javascript
// Access available models from any n8n workflow
const availability = $globalVars.kubeai_model_availability;

if (availability.unavailable > 0) {
  // Route to fallback model
  return { model: availability.available_models[0] };
}

// Or check specific model
if (availability.available_models.includes('qwen2-5-14b-instruct')) {
  return { model: 'qwen2-5-14b-instruct' };
} else {
  return { model: 'qwen2-5-7b' }; // Fallback
}
```

---

## Solution 3: ComfyUI Auto-Detection

### How It Works

ComfyUI automatically detects models by scanning filesystem on startup:

```
/workspace/ComfyUI/models/
├── checkpoints/        # Stable Diffusion models
├── loras/              # LoRA adapters
├── vae/                # VAE models
├── controlnet/         # ControlNet models
└── embeddings/         # Textual inversion
```

**No configuration needed** - if model file exists, ComfyUI shows it in UI.

### Current Status

```bash
# Check if ComfyUI is running
./scripts/check-comfyui-availability.sh
```

**Expected Output:**
```
✅ ComfyUI Status: RUNNING
  Node: codeai-fluxibriserver (GPU node)
  Models: 0 checkpoints found
```

### Download Models

**Method 1: ComfyUI Manager (Recommended)**

1. Access ComfyUI: https://comfyui.fluxibri.lan
2. Click "Manager" button (bottom-right)
3. "Install Models" → Search for "SDXL Turbo"
4. Click "Install" → Wait for download
5. Refresh page → Model appears in dropdown

**Method 2: Manual Download**

```bash
# Get ComfyUI pod name
COMFYUI_POD=$(kubectl get pod -n kubeai-system -l app=comfyui -o jsonpath='{.items[0].metadata.name}')

# Download SDXL-Turbo
kubectl exec -n kubeai-system ${COMFYUI_POD} -- \
  wget -P /workspace/ComfyUI/models/checkpoints \
  https://huggingface.co/stabilityai/sdxl-turbo/resolve/main/sd_xl_turbo_1.0_fp16.safetensors

# Verify
kubectl exec -n kubeai-system ${COMFYUI_POD} -- \
  ls -lh /workspace/ComfyUI/models/checkpoints
```

### Integration with OpenWebUI

OpenWebUI can use ComfyUI for image generation:

```yaml
# In kubeai-values-open-webui-enhanced.yaml
- name: ENABLE_IMAGE_GENERATION
  value: "true"  # Enable when ComfyUI has models
- name: IMAGE_GENERATION_ENGINE
  value: "comfyui"
- name: COMFYUI_BASE_URL
  value: "http://comfyui.kubeai-system.svc.cluster.local:8188"
```

**Test in OpenWebUI:**
```
User: Generate an image of a cat riding a bicycle
OpenWebUI → ComfyUI → SDXL-Turbo → Returns image
```

---

## Cluster Resilience Testing

### Scenario 1: GPU Node Offline (Big Worker)

**Symptoms:**
- ComfyUI pod: Pending (waiting for GPU node)
- GPU-requiring models: Unavailable
- CPU models: Still work

**Test:**
```bash
# Check node status
kubectl get nodes
# codeai-fluxibriserver: NotReady

# Run health checks
./scripts/check-model-availability.sh
./scripts/check-comfyui-availability.sh

# Expected: ComfyUI unavailable, some LLMs still work
```

**Impact:**
- ✗ ComfyUI: Unavailable
- ✗ Models with GPU node affinity: Pending
- ✓ CPU models (scale-from-zero): Still work
- ✓ Models on other nodes: Still work

### Scenario 2: Scale-from-Zero Behavior

**Test auto-start:**

```bash
# Terminal 1: Watch pods
watch -n 2 'kubectl get pods -n kubeai-system -o wide | grep model'

# Terminal 2: Monitor KubeAI logs
kubectl logs -n kubeai-system deployment/kubeai -f | grep -i "scaling\|replica"

# OpenWebUI: Select scaled-to-zero model
# → Send message
# → Watch Terminal 1 for pod starting (15-60s delay)
```

**Expected Timeline:**
1. t=0s: User selects `qwen2-5-7b` in OpenWebUI
2. t=2s: KubeAI receives request, starts pod
3. t=15-60s: Model pod ready, serves request
4. t=60s+: Response streams to user

### Scenario 3: Node Recovery

**When big worker returns online:**

```bash
# 1. Verify node is Ready
kubectl get nodes
# codeai-fluxibriserver: Ready ✓

# 2. Check model availability
./scripts/check-model-availability.sh
# Models transition: UNAVAILABLE → SCALED TO ZERO

# 3. Check ComfyUI
./scripts/check-comfyui-availability.sh
# ComfyUI: RUNNING ✓

# 4. Update OpenWebUI model list (if you filtered it)
# Uncomment GPU models in DEFAULT_MODELS
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml
```

---

## Monitoring & Alerts

### Continuous Monitoring

**Option 1: Cron Job**
```bash
# Add to crontab
*/5 * * * * /home/codeai/fluxibri_core/scripts/check-model-availability.sh >> /var/log/model-availability.log
```

**Option 2: n8n Workflow**
- Runs every 5 minutes automatically
- Stores results in global variable
- Can send alerts (ntfy, Slack, email)

**Option 3: Prometheus Alerts** (Advanced)
```yaml
# Example PrometheusRule
- alert: ModelUnavailable
  expr: kube_statefulset_status_replicas_ready{namespace="kubeai-system", statefulset=~"model-.*"} == 0
  for: 5m
  annotations:
    summary: "Model {{ $labels.statefulset }} has no ready replicas"
```

### Real-time Dashboard

**Grafana Dashboard** (if Prometheus deployed):
1. Import dashboard: https://grafana.com/grafana/dashboards/kubeai-models
2. Add panels:
   - Model replica count
   - Request latency (TTFT)
   - Cache hit rate
   - Node availability

---

## Summary: What Works Where

| Feature                 | OpenWebUI        | n8n         | ComfyUI |
| ----------------------- | ---------------- | ----------- | ------- |
| **Automatic Detection** | ❌                | ❌           | ✅       |
| **Manual Filter**       | ✅                | N/A         | N/A     |
| **Workflow Monitoring** | ⚠️                | ✅           | N/A     |
| **Scale-from-Zero**     | ✅                | ✅           | ❌       |
| **GPU Dependency**      | Some models      | Some models | Yes     |
| **Works Offline**       | Yes (CPU models) | Yes (API)   | No      |

---

## Recommendations by Priority

### Immediate (Now)
1. ✅ Use health check scripts
2. ✅ Import n8n monitoring workflow
3. ✅ Download ComfyUI models (SDXL-Turbo)
4. Update OpenWebUI `DEFAULT_MODELS` (exclude unavailable)

### Short-term (This Week)
1. Set up automated monitoring (cron or n8n)
2. Test scale-from-zero behavior
3. Configure OpenWebUI image generation
4. Document model selection strategy for users

### Long-term (This Month)
1. Open KubeAI feature request (filter by replica status)
2. Implement Prometheus alerts
3. Create Grafana dashboard
4. Build custom OpenWebUI middleware (if needed)

---

## Troubleshooting

### OpenWebUI shows unavailable model
**Symptom:** Model appears in dropdown but fails when selected

**Solution:**
```bash
# Check model status
kubectl get model <model-name> -n kubeai-system -o jsonpath='{.status.replicas}'

# If ready=0, model is unavailable
# Remove from DEFAULT_MODELS or wait for node to come online
```

### n8n workflow fails with "403 Forbidden"
**Symptom:** "Get Model CRD Status" node returns 403

**Solution:**
```bash
# Grant permissions
kubectl create clusterrolebinding n8n-model-reader \
  --clusterrole=n8n-model-reader \
  --serviceaccount=kubeai-system:n8n

# Regenerate token
kubectl create token n8n -n kubeai-system --duration=8760h

# Update credential in n8n UI
```

### ComfyUI stuck in Pending
**Symptom:** Pod never starts, status remains Pending

**Solution:**
```bash
# Check node availability
kubectl get nodes | grep fluxibriserver

# If NotReady: Wait for BIOS update / hardware maintenance
# If node-selector mismatch:
kubectl label node codeai-fluxibriserver gpu-type=amd-rdna3
```

### Models auto-start is too slow
**Symptom:** 60+ seconds for first token

**Solution:**
```yaml
# Increase minReplicas (keeps models always-on)
apiVersion: kubeai.org/v1
kind: Model
spec:
  minReplicas: 1  # Was 0 (scale-from-zero)
  # Trade-off: Faster response vs higher resource usage
```

---

## Files Created

| File                                                | Purpose                                   |
| --------------------------------------------------- | ----------------------------------------- |
| `scripts/check-model-availability.sh`               | Health check for KubeAI LLM models        |
| `scripts/check-comfyui-availability.sh`             | Health check for ComfyUI image generation |
| `workflows/n8n-kubeai-model-monitor.json`           | n8n workflow template for monitoring      |
| `docs/testing/CLUSTER_RESILIENCE_TESTING.md`        | Comprehensive testing guide               |
| `docs/2_how-to/DYNAMIC_MODEL_AVAILABILITY_GUIDE.md` | This guide                                |

---

## References

- **OpenWebUI Models Docs**: https://docs.openwebui.com/features/workspace/models/
- **KubeAI GitHub**: https://github.com/kubeai-project/kubeai
- **n8n AI Workflows**: https://n8n.io/workflows?categories=AI
- **ComfyUI Model Management**: https://docs.comfy.org/
- **Fluxibri Architecture**: `docs/architecture/FLUXIBRI_ARCHITECTURE.md`

---

**Last Updated**: 2025-11-12
**Tested with**: KubeAI v0.22.1, OpenWebUI latest, n8n latest, ComfyUI ROCm
