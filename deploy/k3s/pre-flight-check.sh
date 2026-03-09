#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CONFIG_FILE="${ROOT}/deploy/k3s/config-global.yaml"
SERVICE="${1:-}"

require_bin() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing required binary: $1" >&2
    exit 1
  }
}

echo "[preflight] checking required binaries"
require_bin kubectl
require_bin make
require_bin rg
require_bin jq
require_bin curl

if ! kubectl kustomize "${ROOT}/deploy/k3s/apps/open-webui" >/dev/null 2>&1; then
  echo "[preflight] warning: kubectl kustomize rendering failed for sample app" >&2
fi

if [[ -f "${CONFIG_FILE}" ]]; then
  echo "[preflight] checking unresolved placeholders in ${CONFIG_FILE}"
  if rg -n '(<YOUR_DOMAIN>|REPLACE_ME|<CLUSTER_IP>|<CONTROL_PLANE_IP>)' "${CONFIG_FILE}" >/dev/null; then
    echo "[preflight] unresolved placeholders found in config-global.yaml" >&2
    rg -n '(<YOUR_DOMAIN>|REPLACE_ME|<CLUSTER_IP>|<CONTROL_PLANE_IP>)' "${CONFIG_FILE}" >&2
    exit 1
  fi
else
  echo "[preflight] missing config file: ${CONFIG_FILE}" >&2
  exit 1
fi

echo "[preflight] checking cluster connectivity"
kubectl cluster-info >/dev/null
kubectl get nodes -o custom-columns=NAME:.metadata.name,ARCH:.status.nodeInfo.architecture,READY:.status.conditions[-1].status

if [[ -x "${ROOT}/scripts/ops/apply_node_labels_from_config.sh" ]]; then
  echo "[preflight] checking node label drift"
  bash "${ROOT}/scripts/ops/apply_node_labels_from_config.sh" --config "${CONFIG_FILE}" --check >/dev/null
fi

if kubectl get ns keda >/dev/null 2>&1; then
  echo "[preflight] checking KEDA control plane presence"
  kubectl -n keda get deploy keda-operator >/dev/null
  kubectl -n keda get deploy keda-operator-metrics-apiserver >/dev/null
  kubectl -n keda get deploy keda-admission-webhooks >/dev/null
fi

if [[ -n "${SERVICE}" ]]; then
  echo "[preflight] checking manifests for service: ${SERVICE}"
  for candidate in \
    "${ROOT}/deploy/k3s/apps/${SERVICE}" \
    "${ROOT}/deploy/k3s/${SERVICE}"; do
    if [[ -f "${candidate}/kustomization.yaml" ]]; then
      kubectl kustomize "${candidate}" >/dev/null
      echo "[preflight] manifest render ok: ${candidate}"
      exit 0
    fi
  done
  echo "[preflight] warning: no kustomization found for service ${SERVICE}" >&2
fi

echo "[preflight] ok"
