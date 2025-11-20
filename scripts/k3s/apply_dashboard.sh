#!/bin/bash
set -e

# Apply the dashboard ConfigMap
kubectl apply -f deploy/k3s/vllm-grafana-dashboard-configmap.yaml

echo "✅ Dashboard applied. It should appear in Grafana under the 'Fluxibri' folder shortly."
