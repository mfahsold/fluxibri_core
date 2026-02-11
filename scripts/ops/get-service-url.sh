#!/usr/bin/env bash
# get-service-url.sh — Discover the reachable URL for a Kubernetes service.
# Usage: ./scripts/ops/get-service-url.sh <service> <namespace>
set -euo pipefail

SERVICE="${1:?Usage: $0 <service> <namespace>}"
NAMESPACE="${2:?Usage: $0 <service> <namespace>}"

# Try NodePort first
NODE_PORT=$(kubectl get svc -n "$NAMESPACE" "$SERVICE" \
  -o jsonpath='{.spec.ports[0].nodePort}' 2>/dev/null || true)

if [ -n "$NODE_PORT" ]; then
  NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
  echo "http://${NODE_IP}:${NODE_PORT}"
  exit 0
fi

# Fall back to ClusterIP
CLUSTER_IP=$(kubectl get svc -n "$NAMESPACE" "$SERVICE" \
  -o jsonpath='{.spec.clusterIP}' 2>/dev/null || true)
PORT=$(kubectl get svc -n "$NAMESPACE" "$SERVICE" \
  -o jsonpath='{.spec.ports[0].port}' 2>/dev/null || true)

if [ -n "$CLUSTER_IP" ] && [ "$CLUSTER_IP" != "None" ]; then
  echo "http://${CLUSTER_IP}:${PORT}"
  exit 0
fi

echo "Error: service ${SERVICE} not found in namespace ${NAMESPACE}" >&2
exit 1
