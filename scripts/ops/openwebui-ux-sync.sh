#!/usr/bin/env bash
set -euo pipefail

# Open WebUI UX drift detector + sync helper.
# Best-practice intent:
# - detect repo-vs-cluster UX version drift quickly
# - apply canonical kustomize path when drift exists
# - verify rollout status after sync

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "${SCRIPT_DIR}/../.." && pwd)"

MODE="check"
NAMESPACE="default"
DEPLOYMENT="open-webui"
KUSTOMIZE_DIR="${ROOT_DIR}/deploy/k3s/apps/open-webui"
LOCAL_JS="${ROOT_DIR}/deploy/k3s/apps/open-webui/open-webui-custom.js"
TIMEOUT="240s"

usage() {
  cat <<'EOF'
Usage:
  scripts/ops/openwebui-ux-sync.sh [--check|--sync] [options]

Options:
  --check                 Compare local UX version with cluster (default)
  --sync                  Apply kustomize + verify rollout when drift exists
  --namespace <ns>        Kubernetes namespace (default: default)
  --deployment <name>     Deployment name (default: open-webui)
  --kustomize-dir <path>  Kustomize directory (default: deploy/k3s/apps/open-webui)
  --local-js <path>       Local custom JS file path
  --timeout <duration>    Rollout timeout (default: 240s)
  -h, --help              Show help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --check)
      MODE="check"
      shift
      ;;
    --sync)
      MODE="sync"
      shift
      ;;
    --namespace)
      NAMESPACE="$2"
      shift 2
      ;;
    --deployment)
      DEPLOYMENT="$2"
      shift 2
      ;;
    --kustomize-dir)
      KUSTOMIZE_DIR="$2"
      shift 2
      ;;
    --local-js)
      LOCAL_JS="$2"
      shift 2
      ;;
    --timeout)
      TIMEOUT="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage
      exit 2
      ;;
  esac
done

if [[ ! -f "$LOCAL_JS" ]]; then
  echo "Local UX file not found: $LOCAL_JS" >&2
  exit 2
fi

extract_version_from_text() {
  local text="$1"
  local version
  version="$(printf '%s\n' "$text" | sed -n "s/.*UX_VERSION = '\([^']\+\)'.*/\1/p" | head -n1)"
  printf '%s' "$version"
}

LOCAL_TEXT="$(cat "$LOCAL_JS")"
LOCAL_VERSION="$(extract_version_from_text "$LOCAL_TEXT")"
if [[ -z "$LOCAL_VERSION" ]]; then
  echo "Could not parse local UX version from: $LOCAL_JS" >&2
  exit 2
fi

CM_NAME="$(kubectl get deployment "$DEPLOYMENT" -n "$NAMESPACE" -o jsonpath='{.spec.template.spec.volumes[?(@.name=="custom-ux")].configMap.name}' 2>/dev/null || true)"
if [[ -z "$CM_NAME" ]]; then
  CM_NAME="open-webui-custom-ux"
fi

CLUSTER_TEXT="$(kubectl get configmap "$CM_NAME" -n "$NAMESPACE" -o go-template='{{ index .data "open-webui-custom.js" }}' 2>/dev/null || true)"
if [[ -z "$CLUSTER_TEXT" ]]; then
  echo "Could not read cluster UX script from ConfigMap: ${NAMESPACE}/${CM_NAME}" >&2
  exit 3
fi

CLUSTER_VERSION="$(extract_version_from_text "$CLUSTER_TEXT")"
if [[ -z "$CLUSTER_VERSION" ]]; then
  echo "Could not parse cluster UX version from ConfigMap: ${NAMESPACE}/${CM_NAME}" >&2
  exit 3
fi

echo "OpenWebUI UX version check"
echo "- local:   $LOCAL_VERSION"
echo "- cluster: $CLUSTER_VERSION"
echo "- cm:      ${NAMESPACE}/${CM_NAME}"

if [[ "$LOCAL_VERSION" == "$CLUSTER_VERSION" ]]; then
  echo "Status: in-sync"
  exit 0
fi

echo "Status: drift-detected"

if [[ "$MODE" == "check" ]]; then
  exit 1
fi

echo "Applying canonical kustomization: $KUSTOMIZE_DIR"
kubectl apply -k "$KUSTOMIZE_DIR"

# With hashed configMapGenerator names, a changed UX payload mutates the
# Deployment template and should trigger rollout automatically.
echo "Waiting for rollout: deployment/${DEPLOYMENT}"
kubectl rollout status deployment/"$DEPLOYMENT" -n "$NAMESPACE" --timeout="$TIMEOUT"

NEW_CM_NAME="$(kubectl get deployment "$DEPLOYMENT" -n "$NAMESPACE" -o jsonpath='{.spec.template.spec.volumes[?(@.name=="custom-ux")].configMap.name}' 2>/dev/null || true)"
if [[ -z "$NEW_CM_NAME" ]]; then
  NEW_CM_NAME="$CM_NAME"
fi
NEW_CLUSTER_TEXT="$(kubectl get configmap "$NEW_CM_NAME" -n "$NAMESPACE" -o go-template='{{ index .data "open-webui-custom.js" }}' 2>/dev/null || true)"
NEW_CLUSTER_VERSION="$(extract_version_from_text "$NEW_CLUSTER_TEXT")"

echo "Post-sync"
echo "- cluster: ${NEW_CLUSTER_VERSION:-unknown}"
echo "- cm:      ${NAMESPACE}/${NEW_CM_NAME}"

if [[ "$LOCAL_VERSION" != "$NEW_CLUSTER_VERSION" ]]; then
  echo "Sync completed but version mismatch remains." >&2
  exit 4
fi

echo "Status: synced"
