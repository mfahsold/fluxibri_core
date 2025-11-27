---
title: "K3s GPU Scale-to-Zero - Next Steps Quick Reference"
summary: Actionable commands for completing GPU worker implementation
updated: 2025-11-12
---

# K3s GPU Scale-to-Zero - Next Steps

**Current Status**: Scale-from-zero VALIDATED ✅ - Full inference blocked by GPU resource leak 🐛

## Immediate Actions (Fix GPU Resource Leak)

### Option A: Automated Device Plugin Restart (QUICK FIX)

**Create CronJob to restart device plugin every 6 hours**:

```bash
cat > /tmp/amdgpu-device-plugin-restarter.yaml << 'EOF'
apiVersion: batch/v1
kind: CronJob
metadata:
  name: amdgpu-device-plugin-restarter
  namespace: kube-system
spec:
  schedule: "0 */6 * * *"  # Every 6 hours
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: amdgpu-restarter
          restartPolicy: OnFailure
          containers:
          - name: restart
            image: bitnami/kubectl:1.28
            command:
            - /bin/sh
            - -c
            - |
              echo "Restarting AMD GPU device plugin to fix resource leak..."
              kubectl delete pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin
              echo "Device plugin restarted successfully"
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: amdgpu-restarter
  namespace: kube-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: amdgpu-restarter
  namespace: kube-system
rules:
- apiGroups: [""]
  resources: ["pods"]
  verbs: ["get", "list", "delete"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: amdgpu-restarter
  namespace: kube-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: amdgpu-restarter
subjects:
- kind: ServiceAccount
  name: amdgpu-restarter
  namespace: kube-system
EOF

kubectl apply -f /tmp/amdgpu-device-plugin-restarter.yaml

# Verify CronJob created
kubectl get cronjob -n kube-system
```

**Manual Restart When Needed**:
```bash
# When you see "Insufficient amd.com/gpu" errors
kubectl delete pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin

# Wait for new pod
kubectl wait --for=condition=Ready pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin --timeout=60s
```

### Option B: Switch to ROCm k8s-device-plugin (BETTER LONG-TERM)

**More actively maintained, better resource cleanup**:

```bash
# 1. Remove current AMD device plugin
kubectl delete daemonset amdgpu-device-plugin-daemonset -n kube-system

# 2. Install ROCm device plugin
kubectl apply -f https://raw.githubusercontent.com/RadeonOpenCompute/k8s-device-plugin/master/k8s-ds-amdgpu-dp.yaml

# 3. Verify new plugin running
kubectl get pods -n kube-system | grep amdgpu

# 4. Check GPU resources advertised
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu
```

---

## Validate Scale-Down (5 Minutes)

**Wait for automatic scale-down after idle period**:

```bash
# 1. Check current state
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.spec.replicas}'
# Expected: 1 (if request was sent recently)

# 2. Wait scaleDownDelaySeconds (300s = 5 minutes)
echo "Waiting 5 minutes for scale-down..."
sleep 300

# 3. Verify scaled to 0
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.spec.replicas}'
# Expected: 0 ✅

# 4. Verify no pods
kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Expected: (no pods) ✅

# 5. Verify GPU freed
kubectl describe node codeai-fluxibriserver | grep "amd.com/gpu"
# Expected: amd.com/gpu  0  1 (or 1 if resource leak persists)
```

---

## Convert ComfyUI to Scale-to-Zero

### Option 1: KubeAI Model CRD (RECOMMENDED)

**Check current ComfyUI deployment**:
```bash
kubectl get deployment comfyui -n kubeai-system -o yaml > /tmp/comfyui-deployment-backup.yaml
```

**Create KubeAI Model for ComfyUI**:
```bash
cat > deploy/k3s/models/comfyui-scale-to-zero.yaml << 'EOF'
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: comfyui
  namespace: kubeai-system
  labels:
    app: comfyui
    gpu-optimized: "true"
spec:
  # ComfyUI doesn't use standard inference engine
  # Use custom deployment via podTemplate override
  features: [ImageGeneration]
  url: ""  # ComfyUI uses pre-loaded models
  engine: Custom
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 0              # Scale-to-zero
  maxReplicas: 1              # Single GPU
  targetRequests: 5           # Scale up at 5 concurrent requests
  scaleDownDelaySeconds: 900  # 15 min (ComfyUI has slow startup)
  
  # Override pod template to use existing ComfyUI image
  podTemplate:
    spec:
      containers:
      - name: comfyui
        image: comfyui:latest  # Replace with actual image
        ports:
        - containerPort: 8188
          name: http
        volumeMounts:
        - name: comfyui-data
          mountPath: /data
      volumes:
      - name: comfyui-data
        persistentVolumeClaim:
          claimName: comfyui-pvc
EOF

# Apply (NOTE: This replaces the existing deployment!)
kubectl apply -f deploy/k3s/models/comfyui-scale-to-zero.yaml

# Delete old deployment
kubectl delete deployment comfyui -n kubeai-system
```

### Option 2: KEDA ScaledObject (ALTERNATIVE)

**Keep existing deployment, add autoscaling**:
```bash
# Install KEDA operator (if not already)
kubectl apply -f https://github.com/kedacore/keda/releases/download/v2.12.0/keda-2.12.0.yaml

# Create ScaledObject for ComfyUI
cat > deploy/k3s/comfyui-scaledobject.yaml << 'EOF'
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: comfyui-scaler
  namespace: kubeai-system
spec:
  scaleTargetRef:
    name: comfyui
  minReplicaCount: 0              # Scale-to-zero
  maxReplicaCount: 1              # Single GPU
  pollingInterval: 30             # Check every 30s
  cooldownPeriod: 900             # 15 min before scale-down
  triggers:
    - type: prometheus
      metadata:
        serverAddress: http://prometheus:9090
        metricName: comfyui_active_requests
        query: sum(rate(comfyui_http_requests_total{status="processing"}[1m]))
        threshold: '0.1'
EOF

kubectl apply -f deploy/k3s/comfyui-scaledobject.yaml
```

---

## Deploy Additional GPU Models

**qwen2.5-7b-instruct (7B params, ~14GB VRAM)**:
```bash
cat > deploy/k3s/models/qwen2-5-7b-gpu.yaml << 'EOF'
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-gpu
  namespace: kubeai-system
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
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 0
  maxReplicas: 1
  targetRequests: 10
  scaleDownDelaySeconds: 420  # 7 min (medium model, balance responsiveness)
EOF

kubectl apply -f deploy/k3s/models/qwen2-5-7b-gpu.yaml
```

**deepseek-coder-6.7b (Coding model, ~13GB VRAM)**:
```bash
cat > deploy/k3s/models/deepseek-coder-6-7b-gpu.yaml << 'EOF'
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: deepseek-coder-6-7b-gpu
  namespace: kubeai-system
  labels:
    gpu-optimized: "true"
    backend: vllm
    use-case: coding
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
  scaleDownDelaySeconds: 300  # 5 min
EOF

kubectl apply -f deploy/k3s/models/deepseek-coder-6-7b-gpu.yaml
```

**Verify models created**:
```bash
kubectl get models -n kubeai-system | grep gpu
# Expected:
# qwen2-5-3b-gpu-test
# qwen2-5-7b-gpu
# deepseek-coder-6-7b-gpu
# comfyui (if using KubeAI Model)
```

---

## Test Full Inference Pipeline

**After GPU resource leak fixed**:

```bash
# 1. Start port-forward
kubectl port-forward -n kubeai-system svc/kubeai 8000:80 &

# 2. Wait for port-forward
sleep 3

# 3. Send inference request
curl -X POST http://localhost:8000/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-3b-gpu-test",
    "messages": [{"role": "user", "content": "What is 2+2? Reply with only the number."}],
    "max_tokens": 10
  }' | jq .

# Expected (after ~60-120s cold start):
# {
#   "id": "chatcmpl-...",
#   "model": "qwen2-5-3b-gpu-test",
#   "choices": [
#     {
#       "message": {
#         "role": "assistant",
#         "content": "4"
#       }
#     }
#   ]
# }

# 4. Verify pod is Running
kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Expected: model-qwen2-5-3b-gpu-test-xxxxx   1/1   Running

# 5. Check GPU allocation
kubectl describe node codeai-fluxibriserver | grep "amd.com/gpu"
# Expected: amd.com/gpu  1  1 (allocated while serving)

# 6. Wait scaleDownDelaySeconds + 30s
echo "Waiting for scale-down (5.5 min)..."
sleep 330

# 7. Verify scaled to 0
kubectl get model qwen2-5-3b-gpu-test -n kubeai-system -o jsonpath='{.spec.replicas}'
# Expected: 0

kubectl get pods -n kubeai-system | grep qwen2-5-3b-gpu-test
# Expected: (no pods)

# 8. Kill port-forward
pkill -f "kubectl port-forward"
```

---

## Monitoring Setup

**GPU Utilization Dashboard (Prometheus + Grafana)**:

```bash
# 1. Install rocm-smi exporter (if not already)
kubectl apply -f https://raw.githubusercontent.com/RadeonOpenCompute/rocm-smi-exporter/main/deploy/kubernetes/rocm-smi-exporter-daemonset.yaml

# 2. Create ServiceMonitor for Prometheus
cat > deploy/k3s/monitoring/rocm-smi-servicemonitor.yaml << 'EOF'
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: rocm-smi-exporter
  namespace: kube-system
spec:
  selector:
    matchLabels:
      app: rocm-smi-exporter
  endpoints:
  - port: metrics
    interval: 30s
EOF

kubectl apply -f deploy/k3s/monitoring/rocm-smi-servicemonitor.yaml

# 3. Import Grafana dashboard
# Dashboard ID: 12239 (AMD GPU Metrics)
# Or use: deploy/k3s/monitoring/grafana-amd-gpu-dashboard.json
```

**Key Prometheus Queries**:
```promql
# GPU models at 0 replicas (scale-to-zero state)
count(kube_deployment_spec_replicas{namespace="kubeai-system", deployment=~"model-.*"} == 0)

# Average cold start latency (scale-up time)
histogram_quantile(0.95, 
  rate(kubeai_model_scale_up_duration_seconds_bucket{namespace="kubeai-system"}[5m])
)

# GPU utilization
rocm_smi_utilization_gpu{gpu="0"}

# GPU memory usage
rocm_smi_memory_used_bytes{gpu="0"} / rocm_smi_memory_total_bytes{gpu="0"} * 100

# Active GPU pods
count(kube_pod_container_resource_requests{resource="amd_com_gpu", pod=~"model-.*"})
```

---

## Load Testing

**Test concurrent requests and model switching**:

```bash
# 1. Create k6 test script
cat > /tmp/gpu-load-test.js << 'EOF'
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  scenarios: {
    // Test 1: Scale-up under load
    scale_up: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '30s', target: 10 },  // Ramp up
        { duration: '1m', target: 10 },   // Stay at 10
        { duration: '30s', target: 0 },   // Ramp down
      ],
      gracefulRampDown: '30s',
    },
    // Test 2: Model switching
    model_switching: {
      executor: 'shared-iterations',
      vus: 5,
      iterations: 20,
      startTime: '2m',
    },
  },
};

export default function () {
  const models = ['qwen2-5-3b-gpu-test', 'qwen2-5-7b-gpu', 'deepseek-coder-6-7b-gpu'];
  const model = models[Math.floor(Math.random() * models.length)];
  
  const payload = JSON.stringify({
    model: model,
    messages: [{ role: 'user', content: 'Test' }],
    max_tokens: 10,
  });
  
  const params = {
    headers: { 'Content-Type': 'application/json' },
    timeout: '180s',
  };
  
  const res = http.post('http://localhost:8000/openai/v1/chat/completions', payload, params);
  
  check(res, {
    'status is 200': (r) => r.status === 200,
    'has response': (r) => r.json('choices.0.message.content') !== undefined,
  });
  
  sleep(1);
}
EOF

# 2. Run test
kubectl port-forward -n kubeai-system svc/kubeai 8000:80 &
sleep 3
k6 run /tmp/gpu-load-test.js

# 3. Watch autoscaling
watch kubectl get pods -n kubeai-system
```

---

## Troubleshooting Quick Reference

### Pod Stuck in Pending

```bash
# Check events
kubectl describe pod <pod-name> -n kubeai-system | grep -A 10 "Events:"

# Common causes:
# 1. GPU resource leak → Restart device plugin
kubectl delete pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin

# 2. Wrong namespace → Must be kubeai-system
kubectl get model <model-name> -o jsonpath='{.metadata.namespace}'

# 3. Missing nodeSelector → Check resource profile
kubectl get model <model-name> -o jsonpath='{.spec.resourceProfile}'
```

### Model Not Scaling

```bash
# Check autoscaling disabled
kubectl get model <model-name> -o jsonpath='{.spec.autoscalingDisabled}'
# Expected: false or (empty)

# Check KubeAI controller logs
kubectl logs -n kubeai-system deployment/kubeai --tail=50 | grep -i scale

# Check autoscaler state
kubectl get configmap kubeai-autoscaler-state -n kubeai-system -o yaml
```

### GPU Not Freed After Scale-Down

```bash
# Verify no pods using GPU
kubectl get pods -n kubeai-system -o json | \
  jq '.items[] | select(.spec.nodeName=="codeai-fluxibriserver" and .status.phase=="Running") | {name, gpu: .spec.containers[].resources.requests["amd.com/gpu"]}'

# If empty but node shows allocated → Resource leak
# Restart device plugin
kubectl delete pod -n kube-system -l app.kubernetes.io/name=amdgpu-device-plugin
```

---

## Success Criteria Checklist

- [ ] GPU resource leak mitigated (automated restart OR switched plugin)
- [ ] Scale-down validated (model returns to 0 replicas after idle)
- [ ] ComfyUI converted to scale-to-zero (no permanent GPU allocation)
- [ ] Additional GPU models deployed (qwen2.5-7b, deepseek-coder)
- [ ] Full inference test passed (request → scale-up → serve → scale-down)
- [ ] Monitoring dashboard created (GPU utilization, cold start latency)
- [ ] Load testing completed (concurrent requests, model switching)
- [ ] Documentation updated (runbooks, troubleshooting guides)

---

## References

- **Implementation Plan**: `K3S_KUBEAI_IMPLEMENTATION_PLAN_2025_11_12.md`
- **Scale-to-Zero Success**: `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md`
- **Summary**: `K3S_GPU_IMPLEMENTATION_SUMMARY_2025_11_12.md`
- **KubeAI Docs**: https://www.kubeai.org/how-to/configure-autoscaling/
- **ROCm Device Plugin**: https://github.com/RadeonOpenCompute/k8s-device-plugin
