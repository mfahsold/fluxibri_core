# Infrastructure Quick Reference Card

**Last Updated**: 2025-11-09 | **Status**: ✅ Ready for Production

---

## 🚀 Quick Deploy (5 minutes)

```bash
# 1. Add Prometheus Helm repo
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

# 2. Deploy Prometheus Stack (monitoring)
helm install kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  -n monitoring \
  --create-namespace \
  --wait

# 3. Deploy Ingress (DNS routing)
kubectl apply -f deploy/k3s/ingress-services-consolidated.yaml

# 4. Deploy Models (vLLM)
kubectl apply -f deploy/k3s/kubeai-models-optimized.yaml

# 5. Verify
kubectl get pods -A -l app=prometheus
kubectl get ingress -A
```

---

## 🔍 Access Services (3 ways)

### Option 1: Port-Forward (Secure)
```bash
# Prometheus (metrics UI)
kubectl port-forward -n monitoring prometheus-kube-prometheus-prometheus-0 9090:9090
# → http://localhost:9090

# Grafana (dashboards)
kubectl port-forward -n monitoring svc/kube-prometheus-stack-grafana 3000:80
# → http://localhost:3000 (admin / Ham2025c0deA1)
```

### Option 2: NodePort (LAN Access)
```bash
# Access from any device on 192.168.1.0/24:
# - Grafana: http://192.168.1.13:30090
# - Prometheus: http://192.168.1.13:30900
# (Requires NodePort service type)
```

### Option 3: Ingress (DNS)
```bash
# Access via DNS (.fluxibri.lan):
# - KubeAI: https://kubeai.fluxibri.lan
# - Prometheus: https://prometheus.fluxibri.lan
# - Grafana: https://grafana.fluxibri.lan
# (Requires CoreDNS config + cert-manager)
```

---

## 📊 Key Metrics (copy-paste into Prometheus)

```promql
# P95 First Token Latency (should be < 500ms)
histogram_quantile(0.95, sum by (model) (rate(vllm_time_to_first_token_seconds_bucket[5m])))

# Token Generation Rate (tokens/sec)
sum by (model) (rate(vllm_tokens_generated_total[1m]))

# GPU Memory Usage (should be < 85%)
vllm_gpu_cache_usage_perc

# Cache Hit Rate (should be > 50%)
sum by (model) (rate(vllm_cache_hit_total[5m])) / sum by (model) (rate(vllm_cache_lookup_total[5m]))

# Waiting Requests (should be < 50)
vllm_num_requests_waiting
```

---

## 🔧 Common Tasks

### Deploy New Model
```bash
# Add to kubeai-models-optimized.yaml, then:
kubectl apply -f deploy/k3s/kubeai-models-optimized.yaml

# Monitor startup
kubectl get pods -n kubeai-system -w
```

### Update Grafana Password
```bash
# Edit and apply:
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set grafana.adminPassword="new-password" \
  -n monitoring
```

### Increase Prometheus Storage
```bash
# Change in prometheus-stack-values.yaml, then:
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.resources.requests.storage=50Gi \
  -n monitoring
```

### Scale Model Replicas
```bash
# Edit HPA:
kubectl edit hpa qwen2.5-7b -n kubeai-system
# Change: minReplicas, maxReplicas, targetAverageUtilization

# Or with kubectl patch:
kubectl patch hpa qwen2.5-7b -n kubeai-system -p '{"spec":{"minReplicas":2,"maxReplicas":5}}'
```

### Check Model Health
```bash
# List models
kubectl get models -n kubeai-system

# Describe model
kubectl describe model qwen2.5-7b -n kubeai-system

# Check pod status
kubectl get pods -n kubeai-system -l tier=small
kubectl logs -n kubeai-system -l tier=small --tail=50
```

---

## 🚨 Troubleshooting (5 min fixes)

| Symptom | Diagnosis | Fix |
|---------|-----------|-----|
| Ingress no IP | Traefik not ready | `kubectl get pod -n kube-system -l app=traefik` |
| Prometheus no scrape targets | ServiceMonitor missing | `kubectl get servicemonitors -n monitoring` |
| Grafana datasource red | Prometheus down | `kubectl get svc -n monitoring` \| check port |
| Model pod crash | OOM/resource limits | `kubectl logs <pod> -n kubeai-system` \| increase memory |
| TLS cert pending | cert-manager missing | `kubectl apply -f cert-manager.yaml` |

---

## 🔐 Security Defaults (CHANGE THESE!)

```bash
# 1. Grafana password (default: Ham2025c0deA1)
export GRAFANA_PASSWORD="your-secure-password"

# 2. WebUI secret (default: change-this-secret-key-in-production)
export WEBUI_SECRET_KEY=$(openssl rand -base64 32)

# 3. Registry (CRITICAL: must be 192.168.1.13:5000 for multi-node!)
export REGISTRY="192.168.1.13:5000"

# Apply to helm:
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set grafana.adminPassword="$GRAFANA_PASSWORD" \
  -n monitoring
```

---

## 📈 Typical Performance (K3s on RTX 4090)

| Metric | Qwen 7B | Qwen 14B | Command-R 35B |
|--------|---------|----------|---------------|
| TTFT (P95) | 300ms | 500ms | 800ms |
| Throughput | 25 tok/sec | 12 tok/sec | 8 tok/sec |
| Memory (FP8) | 10GB | 18GB | 30GB |
| Cache Hit Rate | 60% | 55% | 50% |

---

## 🎯 SLA Targets (Production)

```yaml
Availability: 99.9% (< 45 min downtime/month)
TTFT P95: < 500ms (Qwen 7B), < 1s (Qwen 14B)
Throughput: > 50 tok/sec (cluster aggregate)
Cache Hit Rate: > 50% (PrefixHash efficiency)
Alert Response: < 5 min (to critical alerts)
```

---

## 📚 Documentation Map

```
Start here → docs/how-to/deploy/INFRASTRUCTURE_INDEX.md

Then read:
├── Prometheus_Stack_Deployment.md (how to deploy)
├── KUBEAI_OPTIMIZATION_FINAL_SUMMARY.md (model tuning)
├── kubeai-models-optimized.yaml (model definitions)
└── ingress-services-consolidated.yaml (DNS routing)

Deep dive:
└── INFRASTRUCTURE_AUDIT_2025_11_09.md (detailed analysis)
```

---

## 🔄 Update Checklist

```bash
# 1. Pull latest IaC
git pull origin main

# 2. Check for changes
git diff deploy/k3s/*.yaml
git diff .env.example

# 3. Update if needed
helm repo update prometheus-community

# 4. Dry-run deployment
helm upgrade --dry-run kube-prometheus-stack \
  prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  -n monitoring

# 5. Apply changes
kubectl apply -f deploy/k3s/*.yaml
helm upgrade kube-prometheus-stack ...

# 6. Verify
kubectl rollout status deployment/... -n monitoring
```

---

## 💡 Pro Tips

1. **Always use port-forward for testing** (safer than exposing services)
2. **Monitor the monitors** (use Prometheus to scrape itself)
3. **Increase retention before data explosion** (15d → 30d is cheap insurance)
4. **Set up AlertManager before going production** (silent failures are bad)
5. **Import Grafana dashboards immediately** (ID 3119 is gold standard)
6. **Use `.nip.io` if DNS fails** (kubeai.192.168.1.13.nip.io works anywhere)
7. **Cache hit rate > 50% means PrefixHash is working** (monitor this closely)
8. **Scale by metrics, not hunches** (HPA watches CPU/memory automatically)

---

## 🆘 Emergency Contacts

- **Cluster down?** → Check: `kubectl get nodes`, `kubectl get pods -A`
- **Metrics missing?** → Check: `kubectl get servicemonitors`, `kubectl logs prometheus`
- **Can't access services?** → Check: `kubectl get ingress`, `kubectl get svc`
- **Models crashing?** → Check: `kubectl logs <pod>`, resource limits

---

## 📋 Deployment Verification (copy-paste)

```bash
#!/bin/bash
echo "=== Cluster Status ==="
kubectl get nodes

echo "=== Monitoring Pods ==="
kubectl get pods -n monitoring

echo "=== KubeAI Models ==="
kubectl get models -n kubeai-system 2>/dev/null || kubectl get pods -n kubeai-system

echo "=== Ingress Rules ==="
kubectl get ingress -A

echo "=== PVC Status ==="
kubectl get pvc -n monitoring

echo "=== Recent Events ==="
kubectl get events -n monitoring --sort-by='.lastTimestamp' | tail -5
```

---

**Version**: 1.0 | **Last Updated**: 2025-11-09 | **Audience**: DevOps, SREs, operations
