#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT_DIR"

CHART_VERSION="${KUBEAI_CHART_VERSION:-0.23.1}"
VALUES_FILE="deploy/k3s/kubeai/helm/values-fluxibri.yaml"
HELM_RELEASE="kubeai"
HELM_NAMESPACE="kubeai-system"

if [[ ! -f "$VALUES_FILE" ]]; then
  echo "[deploy_kubeai] Missing values file: $VALUES_FILE" >&2
  exit 1
fi

helm repo add kubeai https://www.kubeai.org --force-update
helm repo update

HELM_ARGS=()
if [[ -n "${HF_TOKEN:-}" ]]; then
  HELM_ARGS+=(--set "secrets.huggingface.token=${HF_TOKEN}")
fi

helm upgrade --install "$HELM_RELEASE" kubeai/kubeai \
  --namespace "$HELM_NAMESPACE" \
  --create-namespace \
  --version "$CHART_VERSION" \
  -f "$VALUES_FILE" \
  --wait \
  "${HELM_ARGS[@]}"

apply_if_present() {
  local file="$1"
  if [[ -f "$file" ]]; then
    kubectl apply -f "$file"
  fi
}

apply_if_present "deploy/k3s/kubeai/kubeai-system-network-policy.yaml"
apply_if_present "deploy/k3s/kubeai/kubeai-prometheus-rules.yaml"
apply_if_present "deploy/k3s/kubeai/ingress-kubeai.yaml"

echo "[deploy_kubeai] KubeAI upgraded to chart ${CHART_VERSION}. Apply models separately as needed."
