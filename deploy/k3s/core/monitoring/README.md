---
title: "Fluxibri Monitoring Manifests"
summary: "IaC-first monitoring: Helm + kubectl + Kustomize with Sidecar dashboard/datasource sync."
updated: 2025-12-19
---

# Fluxibri Monitoring Manifests

Idempotent provisioning for Prometheus, Grafana, kube-state-metrics, and node-exporter on K3s.

## Usage

1. Sync the stack (renders Helm values from `.env`/`.env.local`, runs Helm, then applies Grafana assets):

  ```bash
  ./scripts/utils/monitoring_sync.sh
  ```

Re-running the script reconciles existing resources without duplicating dashboards or datasources.

## Overriding Credentials

Set a strong Grafana password by updating `FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD` in `.env.local` before running the sync script. The script will exit if the password is left unset.

To expose Grafana beyond the cluster, set `FLUXIBRI_MON_GRAFANA_SERVICE_TYPE=NodePort` (or `LoadBalancer`) in `.env.local`. You can also control the allocated port via `FLUXIBRI_MON_GRAFANA_SERVICE_NODEPORT` (default: 30080). After re-running the sync script, Grafana is available at `http://<node-ip>:<nodePort>`.

Optionally create a Kubernetes secret and point Grafana at it with `grafana.admin.existingSecret`.

## Expected Layout

- `values.tmpl.yaml` – **Single Source of Truth**. Template rendered via `envsubst` using `.env` / `.env.local` values.
- `provisioning/datasources/fluxibri-prometheus.yaml` – Grafana datasource definition (single source of truth for name/UID/URL/default).
- `kustomization.yaml` – Generates ConfigMaps for the datasource and the Fluxibri dashboard (`deploy/k3s/core/monitoring/fluxibri-kubeai-overview-dashboard.json` et al.).

## Grafana Sidecar Workflow (DRY & Clean)

We use the **Grafana Sidecar** pattern to automatically sync dashboards and datasources from Kubernetes ConfigMaps. This replaces the legacy init-container and CronJob approaches.

### How it works
1. **ConfigMaps**: Dashboards and Datasources are defined as ConfigMaps with specific labels:
   - `grafana_dashboard=fluxibri` for dashboards.
   - `grafana_datasource=fluxibri` for datasources.
2. **Sidecars**: The Grafana pod runs two sidecar containers (`grafana-sc-dashboard` and `grafana-sc-datasources`) that watch for these ConfigMaps.
3. **Sync**: When a ConfigMap is created or updated, the sidecar writes the file to the shared volume and triggers a hot reload of Grafana. `REQ_SKIP_INIT=false` is set in `values.tmpl.yaml` so reload happens even if files appear after Grafana starts.

### Adding a new dashboard
1. Drop the JSON file under `deploy/k3s/core/monitoring/`.
2. Add a ConfigMap entry pointing at that file in `kustomization.yaml` with the label `grafana_dashboard: fluxibri`.
3. Run `./scripts/utils/monitoring_sync.sh`.

The sidecar will automatically pick it up.

### Troubleshooting Sidecars

If dashboards or datasources are missing, check the sidecar logs:

```bash
# Check Dashboard Sidecar
kubectl logs -n monitoring -l app.kubernetes.io/name=grafana -c grafana-sc-dashboard

# Check Datasource Sidecar
kubectl logs -n monitoring -l app.kubernetes.io/name=grafana -c grafana-sc-datasources
```

**Note on Ports**: The datasource sidecar listens on port `8081` to avoid conflict with the dashboard sidecar (default `8080`). This is configured in `values.tmpl.yaml`.

## Node-exporter networking

The Prometheus node-exporter DaemonSet operates in cluster networking mode so that every node can host a replica without tying up host ports. This prevents scheduling blockers on mixed ARM64/AMD64 clusters where ports 9100 might already be bound by other workloads.

## Verification playbook

1. Port-forward Grafana and validate the dashboards appear:

```bash
kubectl port-forward svc/monitoring-grafana 3000:80 -n monitoring
```

Navigate to `http://localhost:3000` (admin user + password) and confirm the node/orchestrator/retriever/redis/inference dashboards show recent panels.

2. Audit logs dashboard (Loki):
  - Added datasource `Loki Audit` and dashboard `Kubernetes Audit Logs` (sidecar-sync via ConfigMap). Ensure Loki is running (`loki-audit` svc in kube-system) and promtail is shipping audit logs.
  - Quick check: port-forward Grafana and open the dashboard to see events and Forbidden counters. Datasource UID: `loki-audit`.

3. Alerting (audit):
  - PrometheusRule `audit-alerts` is applied via kustomization (monitoring ns).
  - Alerts: `AuditForbiddenSpike`, `AuditAnonymousRequests`, `AuditSecretAccessHigh`. Tune thresholds in `deploy/k3s/core/monitoring/audit-alerts.yaml`.
  - Alertmanager remains opt-in (`FLUXIBRI_MON_ALERTMANAGER_ENABLED=true` in .env.local) if you want notifications instead of just firing in Prometheus.

2. Check that all node-exporter pods are Running across the cluster:

```bash
kubectl get daemonset monitoring-prometheus-node-exporter -n monitoring -o wide
```

## Traefik ingress (grafana.fluxibri.lan)

Grafana is also reachable through Traefik via `http(s)://grafana.fluxibri.lan` once the `monitoring-grafana` service is running. The ingress resources live in `deploy/k3s/core/monitoring/ingress-grafana.yaml`.

## Prometheus best practices (heterogeneous clusters)

On mixed ARM64/AMD64 K3s clusters, pin the Prometheus server to a stable amd64 node and persist its TSDB:

- Set in `.env.local` (picked up by `scripts/utils/monitoring_sync.sh`):

```
FLUXIBRI_MON_PROM_NODE_HOSTNAME=codeai-fluxibriserver
FLUXIBRI_MON_PROM_STORAGE_CLASS=local-path
FLUXIBRI_MON_PROM_STORAGE_SIZE=20Gi
```

- Reconcile the stack:

```bash
./scripts/utils/monitoring_sync.sh
```

This renders `values.tmpl.yaml` with a Prometheus `nodeSelector` and `storageSpec`, avoiding churn on Pi nodes and preventing data loss on restarts.

## Alerting (opt-in, IaC)
- Alertmanager is defined in `values.tmpl.yaml` but disabled by default (`FLUXIBRI_MON_ALERTMANAGER_ENABLED=false`).
- To enable via IaC: set `FLUXIBRI_MON_ALERTMANAGER_ENABLED=true` (and receivers in `alertmanager.config`) and re-run `./scripts/utils/monitoring_sync.sh`.
