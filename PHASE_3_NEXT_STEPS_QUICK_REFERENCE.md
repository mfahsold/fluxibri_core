---
title: "Phase 3 Next Steps - Quick Reference"
summary: Quick command reference for completing Phase 3 follow-up tasks
updated: 2025-11-13
---

# Phase 3 Next Steps - Quick Reference

## Current Status

✅ **Phase 3 Core Validation: COMPLETED**
- HTTP autoscaling (0→1): Working, 66s cold start
- KEDA metrics collection: Operational
- Scale-down (1→0): Working, ~308s idle timeout
- Dual Ingress architecture: Stable (NGINX + Traefik coexist)

## Quick Commands

### Check KEDA Status

```bash
# HTTPScaledObject status
kubectl get httpscaledobject -n kubeai-system comfyui-http-scaler

# ScaledObject metrics
kubectl get scaledobject -n kubeai-system comfyui-http-scaler -o json | jq '.status'

# KEDA Interceptor logs (last 50 lines)
kubectl logs -n keda $(kubectl get pods -n keda -l app.kubernetes.io/name=keda-add-ons-http-interceptor -o name | head -1) --tail=50
```

### Test Autoscaling

```bash
# Test scale-up (0→1)
curl http://192.168.1.13/ -H "Host: comfyui.fluxibri.lan"

# Monitor deployment replicas
watch kubectl get deployment -n kubeai-system comfyui

# Check pod status
kubectl get pods -n kubeai-system -l app=comfyui -w
```

### Check Ingress Configuration

```bash
# List all Ingress resources
kubectl get ingress -A

# Verify NGINX Ingress Controller
kubectl get pods -n ingress-nginx
kubectl get svc -n ingress-nginx nginx-ingress-ingress-nginx-controller

# Check Traefik status (existing services)
kubectl get svc -n kube-system traefik
```

## Pending Tasks (Priority Order)

### 1. Operational Runbook

**Goal**: Document troubleshooting procedures and common failure scenarios.

**Create**: `docs/technical/guides/KEDA_Operational_Runbook.md`

**Sections to cover**:
- Common failure scenarios (pod crash loops, interceptor unavailable, scale-up failures)
- Debugging commands (logs, status checks, metrics queries)
- Rollback procedures (reverting to Traefik direct routing)
- Incident response playbook (triage steps, escalation path)

### 2. Prometheus + Grafana Integration

**Goal**: Export KEDA metrics and visualize autoscaling events.

**Steps**:
```bash
# Install kube-prometheus-stack (if not already)
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --create-namespace

# Verify KEDA metrics endpoint
kubectl get servicemonitor -n keda

# Access Grafana dashboard
kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80
# Visit: http://localhost:3000 (admin/prom-operator)
```

**Metrics to track**:
- `keda_scaler_active` - Scaler activity status
- `keda_scaler_errors_total` - Scaling errors
- `keda_scaled_object_errors` - ScaledObject errors
- HTTP request rate/concurrency (from Interceptor)

**Dashboard creation**:
- Import KEDA official dashboard: https://grafana.com/grafana/dashboards/
- Custom dashboard: Autoscaling timeline, latency heatmap, pod count graph

### 3. Cost Optimization Analysis

**Goal**: Measure actual cost savings and tune scaledownPeriod.

**Data to collect**:
```bash
# Export ScaledObject metrics history
kubectl get scaledobject -n kubeai-system comfyui-http-scaler -o json > /tmp/scaledobject_snapshot.json

# Query KEDA metrics over time (requires Prometheus)
# Example PromQL:
# - keda_scaler_active{scaledObject="comfyui-http-scaler"}
# - rate(keda_scaler_errors_total[5m])
```

**Analysis**:
1. Calculate idle periods (when replicas=0)
2. Measure active periods (when replicas>0)
3. Compare: 24/7 running vs autoscaled (idle % savings)
4. Tune scaledownPeriod based on traffic patterns

**Tuning recommendations**:
- Traffic pattern: Bursty → scaledownPeriod=300s (5min)
- Traffic pattern: Steady → scaledownPeriod=60s (1min)
- Traffic pattern: Rare batch jobs → scaledownPeriod=900s (15min)

### 4. n8n Smart Router Finalization

**Goal**: Validate n8n workflow integration with KubeAI models.

**Steps**:
```bash
# 1. Re-import workflow in n8n UI
# Visit: http://192.168.1.13:5678
# Import: /home/codeai/fluxibri_core/infra/n8n/workflows/smart-llm-router.json v1.0.2

# 2. Test workflow
./scripts/test_n8n_workflow_quick.sh all

# 3. Benchmark performance
./scripts/benchmark_n8n_router.sh

# 4. Verify KubeAI model integration
curl -X POST http://192.168.1.13:5678/webhook/test-llm-router \
  -H "Content-Type: application/json" \
  -d '{"query": "test prompt", "tier": "small"}'
```

### 5. Additional GPU Workloads

**Goal**: Apply KEDA autoscaling to other GPU workloads.

**Candidate workloads**:
- Stable Diffusion (text-to-image)
- Real-ESRGAN (image upscaling)
- Whisper (speech-to-text)
- CodeLlama (code generation)

**Example: Stable Diffusion HTTPScaledObject**:
```yaml
apiVersion: http.keda.sh/v1alpha1
kind: HTTPScaledObject
metadata:
  name: stable-diffusion-http-scaler
  namespace: kubeai-system
spec:
  hosts:
    - stable-diffusion.fluxibri.lan
  targetWorkload:
    apiVersion: apps/v1
    kind: Deployment
    name: stable-diffusion
  replicas:
    min: 0
    max: 2  # Allow multi-replica scaling
  scaledownPeriod: 180  # 3 minutes (faster scale-down for image gen)
  scalingMetric:
    requestRate:
      targetValue: 5  # Scale up when >5 concurrent requests
      granularity: 1s
```

**Testing variations**:
- scaledownPeriod: 60s, 180s, 300s, 900s
- maxReplicas: 1, 2, 3
- targetValue (request rate): 1, 5, 10

## Monitoring Commands

### KEDA Component Health

```bash
# KEDA Operator logs
kubectl logs -n keda -l app=keda-operator --tail=50

# KEDA Metrics Server logs
kubectl logs -n keda -l app=keda-operator-metrics-apiserver --tail=50

# KEDA Admission Webhooks logs
kubectl logs -n keda -l app=keda-admission-webhooks --tail=50
```

### HTTPScaledObject Debugging

```bash
# Get HTTPScaledObject YAML
kubectl get httpscaledobject -n kubeai-system comfyui-http-scaler -o yaml

# Describe for events
kubectl describe httpscaledobject -n kubeai-system comfyui-http-scaler

# Check if ScaledObject was created
kubectl get scaledobject -n kubeai-system

# View ScaledObject spec
kubectl get scaledobject -n kubeai-system comfyui-http-scaler -o yaml
```

### NGINX Ingress Debugging

```bash
# NGINX Ingress Controller logs
kubectl logs -n ingress-nginx -l app.kubernetes.io/name=ingress-nginx-controller --tail=100

# Check Ingress backend configuration
kubectl describe ingress -n kubeai-system comfyui

# Verify ExternalName service resolution
kubectl run -it --rm debug --image=busybox --restart=Never -- \
  nslookup keda-add-ons-http-interceptor-proxy.keda.svc.cluster.local
```

## References

- **Phase 3 Validation Report**: `PHASE_3_KEDA_VALIDATION_REPORT.md`
- **KEDA Migration Guide**: `docs/technical/guides/KEDA_HTTP_Addon_Migration_NGINX.md`
- **Dual Ingress Guide**: `docs/technical/guides/NGINX_Traefik_Coexistence_Guide.md`
- **KEDA Official Docs**: https://keda.sh/docs/2.18/scalers/http-add-on/
- **NGINX Ingress Docs**: https://kubernetes.github.io/ingress-nginx/

## Key Files Modified

```
deploy/k3s/comfyui-keda-deployment.yaml  # Updated Ingress, added ExternalName service
docs/technical/guides/KEDA_HTTP_Addon_Migration_NGINX.md  # NEW
docs/technical/guides/NGINX_Traefik_Coexistence_Guide.md  # NEW
PHASE_3_KEDA_VALIDATION_REPORT.md  # NEW
CHANGELOG.md  # Updated with Phase 3 entry
```

## Success Criteria

- [ ] Operational runbook created and reviewed
- [ ] Prometheus metrics exported and Grafana dashboard created
- [ ] Cost analysis completed with tuning recommendations
- [ ] n8n Smart Router tested and benchmarked
- [ ] At least 1 additional GPU workload using KEDA autoscaling
- [ ] Production monitoring and alerting configured
- [ ] Phase 4 planning initiated (advanced autoscaling, multi-zone HA)

---

**Last Updated**: 2025-11-13  
**Status**: Phase 3 Core ✅ COMPLETED, Follow-up tasks ⏳ PENDING
