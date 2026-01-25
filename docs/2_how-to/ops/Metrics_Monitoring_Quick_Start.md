---
title: "Metrics & Monitoring Quick Start"
summary: "Fast path to Prometheus, Grafana, and Kepler metrics in Fluxibri"
updated: 2026-01-09
---

# Metrics & Monitoring Quick Start

Get the core monitoring stack online quickly.

- Prometheus Operator stack: See [DX Quick Reference](../dev/DX_Quick_Reference.md)
- Kepler energy metrics: See [Kepler Guide](Kepler_Energy_Monitoring_Guide.md)
- Grafana dashboards: See [Monitoring dashboards](../../deploy/k3s/core/monitoring/grafana-dashboards/)

## Commands

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --create-namespace \
  --set prometheus.prometheusSpec.retention=30d \
  --set prometheus.prometheusSpec.storageSpec.volumeClaimTemplate.spec.resources.requests.storage=50Gi

kubectl apply -f deploy/k3s/core/monitoring/kepler-servicemonitor.yaml
```

Back to [How-To Guides](../README.md)
