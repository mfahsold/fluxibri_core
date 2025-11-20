---
title: "Open WebUI Status Report"
summary: Current status of Open WebUI deployment and model configuration
updated: 2025-01-19
---

# Open WebUI Status Report

## Deployment Status: ✅ OPERATIONAL

**URL:** <https://openwebui.fluxibri.lan>

**Access:** Browser-based interface accessible on LAN

## Component Status

### Core Services

- **Open WebUI Pod:** ✅ Running (open-webui-b87bddb98-gcrvl)
- **Nginx Ingress:** ✅ Active (port 80/443)
- **KubeAI Gateway:** ✅ Running (8 models registered)
- **TLS Certificate:** ✅ fluxibri-wildcard-tls

### Ollama Services (3 Instances)

1. **GPU Shared** (open-webui-ollama): ✅ Running
   - Hardware: AMD RX7900 GPU
   - Loaded: qwen2.5:7b (4.7 GB)
   - Downloading: qwen2.5-coder:14b-instruct (interrupted at 38%)

2. **Pi5 CPU** (qwen25-3b-pi5): ✅ Running
   - Hardware: Raspberry Pi 5
   - Loaded: qwen2.5:3b-instruct-q4_K_M (1.9 GB)

3. **Jetson** (qwen25-15b-jetson): ⚠️ Running (wrong model)
   - Hardware: Jetson Nano
   - Loaded: qwen2.5:3b-instruct (should be 1.5b)

## Model Configuration

### Total Models: 8

| Model | Status | Hardware | Size |
|-------|--------|----------|------|
| qwen2-5-7b | ✅ Loaded | GPU (shared) | 4.7 GB |
| qwen2-5-coder-14b-instruct | ⏳ Downloading | GPU (shared) | 9 GB (38%) |
| qwen2-5-3b-instruct | ✅ Loaded | Pi5 CPU | 1.9 GB |
| qwen2-5-1.5b-instruct | ⚠️ Wrong model | Jetson | - |
| qwen2-5-14b-instruct | ⏸ Not loaded | - | - |
| qwen2-5-coder-7b | ⏸ Not loaded | - | - |
| qwen3-axera-0-6b | ⏸ Scale-to-zero | Axera NPU | - |
| qwen3-axera-1-7b | ⏸ Scale-to-zero | Axera NPU | - |

### Model Configuration Pattern

All models configured with:

- `autoscalingDisabled: true` - No individual pods created
- External Ollama services for inference
- GPU sharing via central open-webui-ollama instance
- `minReplicas: 0` - No permanent pods

## Issues Resolved

### 1. 404 Error ✅ FIXED

**Problem:** Open WebUI not accessible

**Solution:** Deployed manual YAML after Helm failures, created nginx-specific ingress

### 2. DNS Resolution ✅ FIXED

**Problem:** External domain not resolvable inside pods

**Solution:** Changed API URL to internal service name

### 3. Ollama Conflicts ✅ FIXED

**Problem:** Open WebUI trying to access non-existent Ollama

**Solution:** Disabled ENABLE_OLLAMA_API, enabled ENABLE_OPENAI_API

### 4. Authentication Issues ✅ FIXED

**Problem:** Database had auth enabled

**Solution:** Deleted old database, fresh start with ENABLE_SIGNUP

### 5. GPU Scheduling ✅ FIXED

**Problem:** Single GPU, multiple competing models

**Solution:** Configured all GPU models to share open-webui-ollama instance

## Outstanding Issues

### 1. Incomplete Download ⏳

**Issue:** qwen2.5-coder:14b interrupted at 38%

**Impact:** Coding model not available yet

**Fix:**

```bash
kubectl exec -n kubeai-system deploy/open-webui-ollama -- \
  ollama pull qwen2.5-coder:14b-instruct-q4_K_M
```

**Time:** ~40 minutes remaining

### 2. Wrong Jetson Model ⚠️

**Issue:** Jetson has 3b model instead of 1.5b

**Impact:** Wrong model for hardware capability

**Fix:**

```bash
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- \
  ollama rm qwen2.5:3b-instruct-q4_K_M
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- \
  ollama pull qwen2.5:1.5b-instruct-q4_K_M
```

### 3. Untested Models ⏸

**Issue:** 4 models not yet loaded/tested

**Models:**

- qwen2-5-14b-instruct (large general purpose)
- qwen2-5-coder-7b (smaller coding)
- qwen3-axera-0-6b (NPU)
- qwen3-axera-1-7b (NPU)

**Next:** Test via browser interface

## Testing Status

### Browser Testing: 🔄 PENDING

**Recommended Approach:** Test all models through Open WebUI interface

**Steps:**

1. Open <https://openwebui.fluxibri.lan>
2. Create admin account (first user)
3. Select model from dropdown
4. Send test message: "Erkläre in einem Satz, was du bist."
5. Verify response

### CLI Testing: ⚠️ BLOCKED

**Issue:** Interactive terminal commands interrupted repeatedly

**Alternative:** Direct browser testing more reliable

## Configuration Details

### Open WebUI Environment

```yaml
OPENAI_API_BASE_URL: http://kubeai.kubeai-system.svc.cluster.local/openai/v1
OPENAI_API_KEY: sk-dummy
ENABLE_OPENAI_API: true
ENABLE_OLLAMA_API: false
ENABLE_SIGNUP: true
```

### Ingress Configuration

```yaml
ingressClassName: nginx
host: openwebui.fluxibri.lan
tls:
  secretName: fluxibri-wildcard-tls
```

### GPU Sharing Pattern

```yaml
spec:
  engine: OLlama
  url: ollama://open-webui-ollama.kubeai-system.svc.cluster.local:11434/qwen2.5:7b
  resourceProfile: amd-gpu-rx7900:1
  autoscalingDisabled: true
  minReplicas: 0
```

## Next Steps

### Immediate (Priority 1)

1. **Complete qwen2.5-coder:14b download** - Restart interrupted pull (~40 min)
2. **Browser testing** - Test all loaded models via UI
3. **Verify GPU switching** - Confirm Ollama swaps models automatically

### Short-term (Priority 2)

4. **Fix Jetson model** - Replace 3b with correct 1.5b
5. **Load additional models** - qwen2-5-14b-instruct, qwen2-5-coder-7b
6. **Test NPU models** - qwen3-axera variants

### Optional (Priority 3)

7. **Enable web search** - Integrate SearXNG (already deployed)
8. **Document test results** - Update guide with actual test outcomes
9. **Performance monitoring** - Track inference latency, GPU memory usage

## Success Metrics

- ✅ Open WebUI accessible and functional
- ✅ 8 models registered in KubeAI API
- ✅ 3 models loaded and ready (qwen2.5:7b, qwen2.5:3b x2)
- ✅ GPU sharing configured
- ✅ No competing GPU consumers
- ⏳ End-to-end inference testing pending
- ⏳ Model switching validation pending

## Key Files

- **Deployment:** `/home/codeai/fluxibri_core/deploy/k3s/open-webui-deployment.yaml`
- **Ingress:** `/home/codeai/fluxibri_core/deploy/k3s/open-webui-nginx-ingress.yaml`
- **Testing Guide:** `/home/codeai/fluxibri_core/MODEL_TESTING_GUIDE.md`
- **Status Report:** `/home/codeai/fluxibri_core/OPEN_WEBUI_STATUS.md` (this file)

## Documentation References

- KubeAI Models: `kubectl get models -n kubeai-system`
- Ollama Services: `kubectl get deploy,svc -n kubeai-system | grep ollama`
- Pod Status: `kubectl get pods -n kubeai-system`
- Model Testing: See MODEL_TESTING_GUIDE.md

## Troubleshooting

### Check Model Availability

```bash
kubectl exec -n kubeai-system deploy/open-webui -- \
  curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models | \
  jq -r '.data[].id'
```

### Check Loaded Models

```bash
# GPU
kubectl exec -n kubeai-system deploy/open-webui-ollama -- ollama list

# Pi5
kubectl exec -n kubeai-system deploy/qwen25-3b-pi5 -- ollama list

# Jetson
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- ollama list
```

### Restart Services

```bash
# Restart Open WebUI
kubectl rollout restart deployment/open-webui -n kubeai-system

# Restart Ollama (GPU)
kubectl rollout restart deployment/open-webui-ollama -n kubeai-system
```

---

**Report Generated:** 2025-01-19 11:30 CET

**Next Update:** After browser testing completion
