# Fluxibri Monitoring Manifests

Idempotent provisioning for Prometheus, Grafana, kube-state-metrics, and node-exporter on K3s.

## Usage

1. Install or upgrade the stack:

  ```bash
  helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
    --namespace monitoring --create-namespace \
    -f deploy/k3s/monitoring/values.yaml
  ```

2. Apply Grafana provisioning assets (datasource + dashboards):

  ```bash
  kubectl apply -k deploy/k3s/monitoring/
  ```

Re-running either command reconciles the existing resources without duplicating dashboards or datasources.

## Overriding Credentials

Set a strong Grafana password during deployment:

```bash
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  --namespace monitoring --create-namespace \
  -f deploy/k3s/monitoring/values.yaml \
  --set grafana.adminPassword="$GRAFANA_PASSWORD"
```

Optionally create a Kubernetes secret and point Grafana at it with `grafana.admin.existingSecret`.

## Expected Layout

- `values.yaml` – Helm defaults for kube-prometheus-stack on K3s.
- `provisioning/datasources/fluxibri-prometheus.yaml` – Grafana datasource definition.
- `kustomization.yaml` – Generates ConfigMaps for the datasource and the Fluxibri dashboard (`docs/monitoring/grafana/fluxibri-kubeai-overview-dashboard.json`).
