---
title: "Prometheus Stack Deployment Guide (K3s)"
updated: 2026-01-09
---

# Prometheus Stack Deployment Guide (K3s)

**Status**: Infrastructure as Code - Complete ✅
**Version**: 1.0 (2025-11-09)
**Audience**: DevOps engineers, SREs, infrastructure maintainers
**Deployment Target**: K3s clusters (K3s v1.24+)

## Overview

This guide covers deploying a production-ready **Prometheus + Grafana + AlertManager** stack on K3s using Helm and our standardized IaC values file (`deploy/k3s/prometheus-stack-values.yaml`).

**Key Components**:
- **Prometheus**: Metrics collection, aggregation, and long-term storage
- **Grafana**: Interactive dashboards and alert visualization
- **AlertManager**: Alert routing to notification channels (Slack, email, PagerDuty)
- **Node Exporter**: Hardware/OS metrics from K3s nodes
- **Kube State Metrics**: Kubernetes object status (pods, deployments, HPAs, etc.)
- **Prometheus Operator**: CRD-based management of Prometheus, AlertManager, ServiceMonitors

**Infrastructure**: Replaces ad-hoc monitoring setup with declarative, versioned Kubernetes manifests

## Prerequisites

### 1. K3s Cluster Requirements

```bash
# Verify K3s is running
kubectl cluster-info
kubectl get nodes -o wide

# Required: K3s v1.24+ with metrics-server (auto-installed)
kubectl get deployment metrics-server -n kube-system
```

### 2. Helm Installation

```bash
# Install Helm (if not already installed)
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
helm version

# Add Prometheus community Helm repo
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

# Verify chart availability
helm search repo prometheus-community/kube-prometheus-stack
```

### 3. Namespace Creation

```bash
# Create monitoring namespace
kubectl create namespace monitoring

# Label for Grafana sidecar auto-discovery
kubectl label namespace monitoring app=monitoring
```

### 4. Storage Requirements

K3s uses **local-path** provisioner (default). Verify:

```bash
kubectl get storageclasses
# Expected output:
# NAME                   PROVISIONER             RECLAIMPOLICY   VOLUMEBINDINGMODE
# local-path (default)   rancher.io/local-path   Delete          WaitForFirstConsumer
```

## Deployment Steps

### Step 1: Customize Configuration

**Edit environment variables for your cluster**:

```bash
# For K3s on LAN (192.168.1.12):
cat > /tmp/prometheus-env.sh << 'EOF'
export PROMETHEUS_RETENTION=15d           # Keep 15 days of metrics
export PROMETHEUS_SCRAPE_INTERVAL=30s    # Scrape every 30 seconds
export GRAFANA_ADMIN_PASSWORD="change-me" # ⚠️ CHANGE THIS!
export GRAFANA_SERVICE_TYPE=ClusterIP     # NodePort for local access
export GRAFANA_SERVICE_NODEPORT=30090     # Access at http://192.168.1.12:30090
export PROMETHEUS_NODEPORT=30900          # Access at http://192.168.1.12:30900
EOF

source /tmp/prometheus-env.sh
```

**Or use .env.local variables** (if running from fluxibri_core):

```bash
# Source Fluxibri env
export FLUXIBRI_MON_PROM_RETENTION=15d
export FLUXIBRI_MON_PROM_SCRAPE_INTERVAL=30s
export FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD="change-me"
export FLUXIBRI_MON_GRAFANA_SERVICE_TYPE=NodePort
export FLUXIBRI_MON_GRAFANA_SERVICE_NODEPORT=30090
```

### Step 2: Deploy with Helm

**Option A: Using Default Values**

```bash
# Deploy with chart defaults + fluxibri customizations
helm install kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  -n monitoring \
  --create-namespace \
  --wait

# Verify deployment
kubectl rollout status deployment/kube-prometheus-stack-operator -n monitoring --timeout=5m
kubectl get pods -n monitoring
```

**Option B: Override Specific Values**

```bash
# Deploy with custom retention and storage
helm install kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set prometheus.prometheusSpec.retention=30d \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.resources.requests.storage=50Gi \
  -n monitoring \
  --create-namespace \
  --wait
```

**Option C: Upgrade Existing Installation**

```bash
# If already installed, update configuration
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  -n monitoring \
  --wait

# Track status
kubectl rollout status deployment/kube-prometheus-stack-operator -n monitoring
```

### Step 3: Verify Deployment

```bash
# Check all components are running
kubectl get all -n monitoring

# Verify Prometheus is scraping
kubectl logs -n monitoring -l app.kubernetes.io/name=prometheus -f

# Verify Grafana is ready
kubectl get deployment kube-prometheus-stack-grafana -n monitoring

# Check persistent volumes
kubectl get pvc -n monitoring
```

## Access Services

### Prometheus (Metrics UI)

**Port-forward method** (secure, no ingress required):

```bash
# Forward from remote K3s to local machine
kubectl port-forward -n monitoring prometheus-kube-prometheus-prometheus-0 9090:9090

# Access at http://localhost:9090
# (/graph shows scrape targets, /alerts shows firing alerts)
```

**NodePort method** (LAN access):

```bash
# Expose via NodePort (requires values.yaml modification)
kubectl patch svc -n monitoring prometheus-kube-prometheus-prometheus \
  -p '{"spec": {"type": "NodePort", "ports": [{"port": 9090, "nodePort": 30900}]}}'

# Access at http://<COORDINATOR_IP>:30900
# From .env.local: http://192.168.1.12:30900
```

### Grafana (Dashboards)

**Port-forward method**:

```bash
kubectl port-forward -n monitoring svc/kube-prometheus-stack-grafana 3000:80

# Access at http://localhost:3000
# Credentials: admin / Ham2025c0deA1 (from values.yaml)
```

**NodePort method**:

```bash
# Edit service to use NodePort
kubectl patch svc -n monitoring kube-prometheus-stack-grafana \
  -p '{"spec": {"type": "NodePort", "ports": [{"port": 80, "nodePort": 30090}]}}'

# Access at http://<COORDINATOR_IP>:30090
```

**Ingress method** (DNS-based):

```bash
# Enable ingress in values.yaml, then deploy
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set grafana.ingress.enabled=true \
  --set grafana.ingress.hosts[0]=grafana.fluxibri.lan \
  -n monitoring

# Access at http://grafana.fluxibri.lan (requires CoreDNS config)
```

### AlertManager (Alerts)

```bash
# Forward to AlertManager
kubectl port-forward -n monitoring alertmanager-kube-prometheus-alertmanager-0 9093:9093

# Access at http://localhost:9093
```

## Monitoring Configuration

### Adding Custom Service Monitors

Create a **ServiceMonitor** for application metrics (e.g., Exo inference):

> **Note:** The `kubeai-system` namespace is still used for AI workloads (Exo, Open WebUI) though KubeAI itself has been replaced by Exo.

```yaml
# deploy/k3s/vllm-servicemonitor.yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: vllm-monitor
  namespace: kubeai-system
  labels:
    app.kubernetes.io/name: vllm
spec:
  selector:
    matchLabels:
      app: vllm
  endpoints:
  - port: metrics              # Must match service port name
    interval: 30s
    path: /metrics
```

**Apply and verify**:

```bash
kubectl apply -f deploy/k3s/vllm-servicemonitor.yaml

# Prometheus should auto-discover within 30s
kubectl port-forward -n monitoring prometheus-kube-prometheus-prometheus-0 9090:9090
# Check http://localhost:9090/targets -> "kubeai-system/vllm-monitor"
```

### Adding Alert Rules

Create **PrometheusRule** for custom alerts:

```yaml
# deploy/k3s/fluxibri-alerts.yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: fluxibri-alerts
  namespace: monitoring
spec:
  groups:
  - name: fluxibri.rules
    interval: 30s
    rules:
    - alert: HighModelLatency
      expr: |
        histogram_quantile(0.95,
          sum by (model) (rate(vllm_time_to_first_token_seconds_bucket[5m]))
        ) > 5
      for: 5m
      annotations:
        summary: "High latency on model {{ $labels.model }}"
```

## Grafana Dashboard Setup

### Import Pre-built Dashboards

1. **Access Grafana**: http://localhost:3000
2. **Left menu** → "Dashboards" → "+ New" → "Import"
3. **Popular dashboard IDs**:
   - `1860`: Node Exporter Full
   - `3119`: Kubernetes Cluster Monitoring
   - `14891`: Prometheus Overview
   - `3662`: Kubernetes Deployment Statefulset Daemonset Metrics
4. **Select data source**: Prometheus
5. **Import**

### Create Custom Dashboard

**Example: Inference Monitoring Dashboard**

> **Note:** This example shows vLLM metrics format. Exo exposes similar metrics via `/metrics` endpoint.

```json
{
  "dashboard": {
    "title": "Inference Metrics",
    "panels": [
      {
        "title": "Time-To-First-Token (P95)",
        "targets": [
          {
            "expr": "histogram_quantile(0.95, sum by (model) (rate(vllm_time_to_first_token_seconds_bucket[5m])))"
          }
        ],
        "type": "graph"
      },
      {
        "title": "GPU Memory Usage",
        "targets": [
          {
            "expr": "vllm_gpu_cache_usage_perc"
          }
        ],
        "type": "stat"
      }
    ]
  }
}
```

## Troubleshooting

### Prometheus Not Scraping Targets

```bash
# Check ServiceMonitor was created
kubectl get servicemonitors -n monitoring

# Verify Prometheus sees it
kubectl exec -it prometheus-kube-prometheus-prometheus-0 -n monitoring -- \
  cat /etc/prometheus/prometheus.yml | grep -A5 "kubeai"

# Check Prometheus logs
kubectl logs -n monitoring prometheus-kube-prometheus-prometheus-0
```

### Grafana Login Issues

```bash
# Reset admin password
kubectl exec -it deployment/kube-prometheus-stack-grafana -n monitoring -- \
  grafana-cli admin reset-admin-password newpassword

# Or delete pod to force restart with env password
kubectl delete pod -n monitoring -l app.kubernetes.io/name=grafana
```

### High Disk Usage

```bash
# Check PVC sizes
kubectl get pvc -n monitoring

# Reduce retention
helm upgrade kube-prometheus-stack prometheus-community/kube-prometheus-stack \
  -f deploy/k3s/prometheus-stack-values.yaml \
  --set prometheus.prometheusSpec.retention=7d \
  -n monitoring

# Delete old data
kubectl delete pvc -n monitoring prometheus-kube-prometheus-prometheus-db-prometheus-kube-prometheus-prometheus-0
```

### Pod Crash Loop

```bash
# Check events and logs
kubectl describe pod -n monitoring kube-prometheus-stack-operator-xxx
kubectl logs -n monitoring kube-prometheus-stack-operator-xxx

# Common issues:
# - CRD conflict: kubectl get crd | grep monitoring
# - Memory: Increase prometheus.prometheusSpec.resources.limits.memory
# - Storage: Verify PVC is bound (kubectl get pvc -n monitoring)
```

## Production Checklist

- [ ] **Security**
  - [ ] Change Grafana admin password: `FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD`
  - [ ] Enable TLS for ingress: `FLUXIBRI_MON_OPERATOR_TLS_ENABLED=true`
  - [ ] Configure RBAC: `prometheus.prometheusSpec.serviceAccountName`
  - [ ] Restrict CORS for Grafana

- [ ] **Storage**
  - [ ] Increase retention to 30d: `FLUXIBRI_MON_PROM_RETENTION=30d`
  - [ ] Allocate 50Gi+ storage: `prometheus.prometheusSpec.storageSpec.*`
  - [ ] Enable AlertManager storage: `alertmanager.alertmanagerSpec.storage`

- [ ] **High Availability**
  - [ ] Set replicas: `prometheus.prometheusSpec.replicas=2`
  - [ ] Configure external alerting (Slack, PagerDuty, email)
  - [ ] Set up recording rules for common queries

- [ ] **Monitoring**
  - [ ] Import Grafana dashboards (node, Kubernetes, vLLM)
  - [ ] Configure alert rules for SLOs
  - [ ] Set up AlertManager routing

- [ ] **Backup**
  - [ ] Backup Grafana dashboards: `kubectl exec -it ... grafana-cli admin export-dashboard`
  - [ ] Backup PrometheusRules: `kubectl get prometheusrules -o yaml`
  - [ ] Backup PVC: `velero backup create monitoring-backup`

## References

- **Prometheus Operator**: https://prometheus-operator.dev/
- **Helm Chart**: https://github.com/prometheus-community/helm-charts/tree/main/charts/kube-prometheus-stack
- **Prometheus Config**: https://prometheus.io/docs/prometheus/latest/configuration/configuration/
- **Grafana Dashboards**: https://grafana.com/grafana/dashboards
- **K3s Monitoring**: https://docs.k3s.io/observability/monitoring

## Related Documentation

- Model-specific monitoring docs (TBD)
- `deploy/k3s/prometheus-stack-values.yaml`: Complete IaC configuration
- **Exo Deployment:** See `docs/2_how-to/deploy/Exo_Deployment_Guide.md`

---

**Last Updated**: 2025-11-09
**Maintained By**: Infrastructure Team
**Status**: Production Ready ✅
