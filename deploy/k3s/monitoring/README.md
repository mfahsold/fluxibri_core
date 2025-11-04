# Fluxibri Monitoring Manifests

Idempotent provisioning for Prometheus, Grafana, kube-state-metrics, and node-exporter on K3s.

## Usage

1. Sync the stack (renders Helm values from `.env`/`.env.local`, runs Helm, then applies Grafana assets):

  ```bash
  ./scripts/monitoring_sync.sh
  ```

Re-running the script reconciles existing resources without duplicating dashboards or datasources.

## Overriding Credentials

Set a strong Grafana password by updating `FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD` in `.env.local` before running the sync script. The script will exit if the password is left unset.

To expose Grafana beyond the cluster, set `FLUXIBRI_MON_GRAFANA_SERVICE_TYPE=NodePort` (or `LoadBalancer`) in `.env.local`. You can also control the allocated port via `FLUXIBRI_MON_GRAFANA_SERVICE_NODEPORT` (default: 30080). After re-running the sync script, Grafana is available at `http://<node-ip>:<nodePort>`.

Optionally create a Kubernetes secret and point Grafana at it with `grafana.admin.existingSecret`.

## Expected Layout

- `values.tmpl.yaml` – Template rendered via `envsubst` using `.env` / `.env.local` values.
- `provisioning/datasources/fluxibri-prometheus.yaml` – Grafana datasource definition.
- `kustomization.yaml` – Generates ConfigMaps for the datasource and the Fluxibri dashboard (`docs/monitoring/grafana/fluxibri-kubeai-overview-dashboard.json`).
