#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=$(cd "${SCRIPT_DIR}/../.." && pwd)
MANIFEST="${REPO_ROOT}/deploy/k3s/exo/exo.yaml"

if [[ ! -f "$MANIFEST" ]]; then
  echo "Missing Exo manifest: ${MANIFEST}" >&2
  exit 1
fi

echo "▶ kubectl apply -f ${MANIFEST#${REPO_ROOT}/}"
kubectl apply -f "$MANIFEST"

echo "▶ Waiting for DaemonSet rollout (exo-node)..."
kubectl -n kubeai-system rollout status daemonset/exo-node --timeout=300s

echo "▶ Exo service:"
kubectl -n kubeai-system get svc exo-api
