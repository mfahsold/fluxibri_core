#!/bin/bash
set -e

# Define remote host (can be overridden)
REMOTE_HOST="${REMOTE_HOST:-codeai@192.168.1.11}"

echo "Deploying dashboard to ${REMOTE_HOST}..."

# Apply the dashboard ConfigMap via SSH
ssh "${REMOTE_HOST}" "sudo k3s kubectl apply -f -" < deploy/k3s/vllm-grafana-dashboard-configmap.yaml

echo "✅ Dashboard applied. It should appear in Grafana under the 'Fluxibri' folder shortly."
