---
title: "Kepler Energy Monitoring Guide"
summary: "Enable and validate energy metrics per pod and node"
updated: 2026-01-09
---

# Kepler Energy Monitoring Guide

Kepler provides per-pod and node energy metrics.

## Install

```bash
kubectl apply -f https://github.com/sustainable-computing-io/kepler/releases/latest/download/kepler.yaml
# Or via Helm:
helm repo add kepler https://sustainable-computing-io.github.io/kepler-helm-chart
helm install kepler kepler/kepler --namespace kepler-system --create-namespace
```

## Validate

```bash
kubectl get pods -n kepler-system
kubectl logs -n kepler-system daemonset/kepler
```

## Dashboards

- Grafana dashboard: ID 18714 (Kepler Exporter)
- See [Monitoring Quick Start](Metrics_Monitoring_Quick_Start.md)

Back to [How-To Guides](../README.md)
