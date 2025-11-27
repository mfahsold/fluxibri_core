# Cluster Resilience Testing Guide

## Overview
This guide covers testing cluster behavior when worker nodes (especially GPU workers) become unavailable, and how to implement dynamic model availability detection in OpenWebUI, n8n, and ComfyUI.

## Current Situation
- **Big Worker**: `codeai-fluxibriserver` (NotReady - BIOS update)
- **Impact**: GPU-dependent models (qwen-14b, qwen2.5-3b) are Pending
- **Issue**: OpenWebUI, n8n, and ComfyUI don't automatically hide unavailable models

## Research Findings

### OpenWebUI
- ✅ Has model caching (5-minute TTL)
- ❌ **No built-in feature to hide unavailable models**
- Behavior: Shows all models from KubeAI API, fails on selection if unavailable

### n8n
- ✅ Can implement dynamic model routing via custom workflows
- ❌ **No automatic model discovery**
- Solution: Create workflow that polls KubeAI Kubernetes API for ready replicas

### ComfyUI
- ✅ Auto-detects models from filesystem
- ❌ **No API-based availability checking**
- Behavior: Won't start if GPU node is unavailable (uses `nodeSelector`)

---

## Solution 1: Manual Health Check Script

**Quick verification of model availability:**

```bash
# Run the health check script
./scripts/check-model-availability.sh
```

This reports:
- Models advertised by KubeAI API
- Models with ready replicas (actual availability)
- Pod status for each model

**Expected Output:**
```
✅ Models with Ready Replicas:
  ✓ model-qwen2-5-0-5b-ollama: 1/1 ready
  ✗ model-qwen-14b-gpu: 0/0 ready (UNAVAILABLE)
```

---

## Solution 2: KubeAI API with Readiness Filter

**Problem:** KubeAI's `/openai/v1/models` endpoint returns ALL configured models, regardless of pod readiness.

**Workaround:** Query Kubernetes Model CRDs directly to check `status.replicas.ready` before routing requests.

### For OpenWebUI

**Recommended:** Use OpenWebUI's environment variable to set a curated model list:

```yaml
# In kubeai-values-open-webui-enhanced.yaml
- name: DEFAULT_MODELS
  value: "qwen2-5-0-5b-ollama,llama3-2-3b"  # Only list models guaranteed to be available

- name: MODEL_FILTER_ENABLED
  value: "true"

- name: MODEL_FILTER_LIST
  value: "qwen2-5-0-5b-ollama,llama3-2-3b,qwen2-5-coder-7b"
```

**Pros:**
- Simple configuration
- Prevents users from selecting unavailable models
- Works immediately

**Cons:**
- Manual curation required
- Doesn't adapt dynamically to node availability

---

## Solution 3: n8n Dynamic Model Health Workflow

**Automate model availability checking using n8n workflow:**

### Workflow Design

1. **Cron Trigger** (every 5 minutes)
2. **HTTP Request Node**: Query KubeAI Model CRDs
   ```
   GET https://kubernetes.default.svc/apis/kubeai.fluxibri.dev/v1alpha1/namespaces/kubeai-system/models
   ```
3. **Function Node**: Filter models with `status.replicas.ready > 0`
4. **Store to Variable**: Save available model list
5. **HTTP Request Node**: Update OpenWebUI model filter (if API available)

### Example n8n Workflow JSON

```json
{
  "name": "Dynamic Model Availability Checker",
  "nodes": [
    {
      "type": "n8n-nodes-base.cron",
      "parameters": {
        "triggerTimes": {
          "minute": "*/5"
        }
      },
      "name": "Every 5 Minutes"
    },
    {
      "type": "n8n-nodes-base.httpRequest",
      "parameters": {
        "url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models",
        "method": "GET"
      },
      "name": "Get All Models"
    },
    {
      "type": "n8n-nodes-base.function",
      "parameters": {
        "functionCode": "// Filter models with ready replicas\nconst models = $input.item.json.data || [];\nconst availableModels = [];\n\nfor (const model of models) {\n  const modelName = model.id;\n  // Check K8s Model CRD for ready replicas\n  // (requires k8s API access)\n  availableModels.push(modelName);\n}\n\nreturn { json: { available_models: availableModels } };"
      },
      "name": "Filter Ready Models"
    }
  ]
}
```

**Note:** Requires n8n to have Kubernetes API access (ServiceAccount with read permissions on Model CRDs).

---

## Solution 4: ComfyUI Node Affinity

**ComfyUI uses `nodeSelector` to require GPU nodes. When GPU node is down, ComfyUI pod remains Pending.**

### Current Configuration

```yaml
nodeSelector:
  gpu-type: amd-rdna3

tolerations:
- key: "amd.com/gpu"
  operator: "Equal"
  value: "present"
  effect: "NoSchedule"
```

### Resilience Strategy

**Option A:** Add CPU fallback (for non-GPU workflows)
```yaml
# Remove nodeSelector, use affinity instead
affinity:
  nodeAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      preference:
        matchExpressions:
        - key: gpu-type
          operator: In
          values: ["amd-rdna3"]
```

**Option B:** Display unavailability in OpenWebUI
```yaml
# In OpenWebUI env vars
- name: ENABLE_IMAGE_GENERATION
  value: "false"  # Disable when ComfyUI pod is not ready
```

---

## Solution 5: Prometheus Alerting (Long-term)

**Monitor model availability with Prometheus alerts:**

### PrometheusRule

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: model-availability-alerts
  namespace: kubeai-system
spec:
  groups:
  - name: model_availability
    interval: 60s
    rules:
    - alert: ModelUnavailable
      expr: |
        kube_statefulset_status_replicas_ready{namespace="kubeai-system", statefulset=~"model-.*"} == 0
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Model {{ $labels.statefulset }} has no ready replicas"
        description: "Model {{ $labels.statefulset }} has been unavailable for 5+ minutes. Users may experience failures."

    - alert: WorkerNodeDown
      expr: |
        kube_node_status_condition{condition="Ready",status="true"} == 0
      for: 2m
      labels:
        severity: critical
      annotations:
        summary: "Worker node {{ $labels.node }} is NotReady"
        description: "Node {{ $labels.node }} is down. Models scheduled on this node are unavailable."
```

**Integration with OpenWebUI:**
- Alerts trigger webhook to n8n workflow
- n8n workflow updates OpenWebUI model filter
- Models automatically hide/show based on availability

---

## Testing Cluster Resilience

### Test Scenario 1: Big Worker Down (Current State)

**Steps:**
1. Verify big worker status:
   ```bash
   kubectl get nodes
   # Expected: codeai-fluxibriserver NotReady
   ```

2. Check model pod distribution:
   ```bash
   kubectl get pods -n kubeai-system -o wide | grep model-
   ```

3. Run health check:
   ```bash
   ./scripts/check-model-availability.sh
   ```

4. **Expected Results:**
   - ✅ Models on control-plane/pi-worker-1: Running
   - ❌ Models requiring GPU: Pending
   - ❌ OpenWebUI still shows all models (including unavailable)

### Test Scenario 2: Simulate Model Selection Failure

**Steps:**
1. Access OpenWebUI: https://openwebui.fluxibri.lan
2. Select `qwen2-5-14b-instruct` (unavailable model)
3. Send a test message

**Expected Behavior:**
- ❌ Request fails with "Model not found" or timeout
- User sees error message in chat
- No graceful degradation

**Desired Behavior:**
- Model is hidden from dropdown (not yet implemented)
- Or: Grayed out with tooltip "Unavailable: GPU worker offline"

### Test Scenario 3: Automatic Failover

**Current State:** No automatic failover implemented.

**Recommended Implementation:**
1. Configure model tier fallbacks in KubeAI
2. If `qwen-14b` unavailable → auto-route to `qwen-7b`
3. Display warning to user: "Using smaller model due to capacity"

**Configuration:**
```yaml
# In KubeAI Model CRD (future enhancement)
apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: ModelRoutingPolicy
metadata:
  name: quality-degradation-policy
spec:
  tiers:
    big:
      primary: qwen2.5-14b
      fallback: qwen2.5-7b
    small:
      primary: qwen2.5-7b
      fallback: qwen2.5-3b
```

---

## Immediate Actions

### 1. Run Health Check Now
```bash
./scripts/check-model-availability.sh
```

### 2. Update OpenWebUI Model List (Temporary Fix)
```bash
# Edit kubeai-values-open-webui-enhanced.yaml
# Update DEFAULT_MODELS to only include available models

# Apply changes
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml

# Restart OpenWebUI to pick up changes
kubectl rollout restart statefulset/open-webui -n kubeai-system
```

### 3. Monitor Model Availability
```bash
# Watch model pod status in real-time
watch -n 5 'kubectl get pods -n kubeai-system | grep model-'

# Check KubeAI Model CRD status
kubectl get models -n kubeai-system -o custom-columns=\
NAME:.metadata.name,\
READY:.status.replicas.ready,\
ALL:.status.replicas.all
```

---

## Long-term Recommendations

### Priority 1: KubeAI Feature Request
**Open GitHub issue:** Request `/openai/v1/models` endpoint filter by ready replicas
- URL: https://github.com/kubeai-project/kubeai/issues
- Title: "Feature: Filter /v1/models by replica readiness"
- Impact: All users would benefit from availability-aware model lists

### Priority 2: OpenWebUI Plugin/Middleware
**Develop custom middleware:**
- Intercept `/api/models` requests
- Query K8s API for Model CRD status
- Return filtered list with availability metadata

### Priority 3: Automated n8n Workflow
**Deploy production-ready workflow:**
- Continuous model health monitoring
- Automatic notification when models go offline
- Integration with OpenWebUI admin API (when available)

---

## Summary

| Solution | Complexity | Dynamic | Implementation Time |
|----------|-----------|---------|---------------------|
| Health Check Script | Low | Manual | 5 min (Done) |
| Manual Model Filter | Low | Static | 10 min |
| n8n Workflow | Medium | Semi-Dynamic | 1-2 hours |
| Prometheus Alerts | High | Automatic | 3-4 hours |
| KubeAI Feature | N/A | Automatic | Upstream dependency |

**Recommended Immediate Action:**
1. ✅ Use health check script (already created)
2. Update OpenWebUI `DEFAULT_MODELS` to exclude GPU-dependent models temporarily
3. Monitor cluster with `watch kubectl get nodes,pods -n kubeai-system`

**When big worker returns:**
1. Run health check to verify models are ready
2. Update `DEFAULT_MODELS` to include GPU models again
3. Test model selection in OpenWebUI

---

## References

- OpenWebUI Model Management: https://docs.openwebui.com/features/workspace/models/
- KubeAI GitHub: https://github.com/kubeai-project/kubeai
- n8n Dynamic Model Router: https://n8n.io/workflows/4237
- ComfyUI Model Loading: https://docs.comfy.org/troubleshooting/model-issues
