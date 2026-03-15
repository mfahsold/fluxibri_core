---
title: "Fluxibri Monitoring Manifests"
summary: "IaC-first monitoring: Kustomize + kubectl with Makefile-driven operations."
updated: 2026-03-07
---

# Fluxibri Monitoring Manifests

Idempotent provisioning for Prometheus and Grafana on K3s using existing repo-native components.

## Usage

1. Deploy monitoring via canonical Make target:

  ```bash
  make -C deploy/k3s deploy-monitoring
  ```

This applies `deploy/k3s/core/monitoring/` and then hardens node-exporter probe settings.

2. Verify current node-exporter probe settings:

  ```bash
  make -C deploy/k3s monitoring-node-exporter-harden-check
  ```

## Current Scope

This folder is currently managed via direct manifests in:

- `deploy/k3s/core/monitoring/kustomization.yaml`
- `deploy/k3s/core/monitoring/prometheus-deployment.yaml`
- `deploy/k3s/core/monitoring/grafana.yaml`

## Node-exporter networking

The Prometheus node-exporter DaemonSet operates in cluster networking mode so that every node can host a replica without tying up host ports. This prevents scheduling blockers on mixed ARM64/AMD64 clusters where ports 9100 might already be bound by other workloads.

## Verification playbook

1. Port-forward Grafana and validate the dashboards appear:

```bash
kubectl port-forward svc/monitoring-grafana 3000:80 -n monitoring
```

Navigate to `http://localhost:3000` (admin user + password) and confirm the node/orchestrator/retriever/redis/inference dashboards show recent panels.

2. Audit logs bundle (Loki):
  - Located under `deploy/k3s/core/monitoring/audit/` (own kustomization). Includes datasource `Loki Audit` (UID `loki-audit`), dashboard `Kubernetes Audit Logs`, and PrometheusRule `audit-alerts`.
  - Ensure Loki is running (`loki-audit` svc in kube-system) and promtail is shipping audit logs. Port-forward Grafana and open the dashboard to see events and Forbidden counters.

3. Alerting (audit):
  - Alerts: `AuditForbiddenSpike`, `AuditAnonymousRequests`, `AuditSecretAccessHigh` (see `deploy/k3s/core/monitoring/audit/audit-alerts.yaml`).
  - Alertmanager remains opt-in (`FLUXIBRI_MON_ALERTMANAGER_ENABLED=true` in .env.local) if you want notifications instead of just firing in Prometheus.

2. Check that all node-exporter pods are Running across the cluster:

```bash
kubectl get daemonset monitoring-prometheus-node-exporter -n monitoring -o wide
```

## Traefik ingress (grafana.fluxibri.lan)

Grafana is also reachable through Traefik via `http(s)://grafana.fluxibri.lan` once the `monitoring-grafana` service is running. The ingress resources live in `deploy/k3s/core/monitoring/ingress-grafana.yaml`.

## DRY/KISS Operations

- Use `make -C deploy/k3s deploy-monitoring` for monitoring reconcile.
- Use `make -C deploy/k3s monitoring-node-exporter-harden` for re-applying probe hardening after drift.
- Use `make -C deploy/k3s monitoring-node-exporter-harden-check` for probe value verification.
