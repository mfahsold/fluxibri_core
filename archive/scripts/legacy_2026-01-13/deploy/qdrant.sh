#!/usr/bin/env bash
set -euo pipefail

# Deploy or upgrade Qdrant via the upstream Helm chart with Fluxibri defaults.
# Usage: scripts/deploy/qdrant.sh [values-file]
# Example: scripts/deploy/qdrant.sh deploy/k3s/qdrant/values.dev.yaml

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")"/.. && pwd)"
VALUES_FILE=${1:-"${ROOT_DIR}/deploy/k3s/qdrant/values.template.yaml"}

if [[ ! -f "${VALUES_FILE}" ]]; then
  echo "[qdrant] values file not found: ${VALUES_FILE}" >&2
  exit 1
fi

RELEASE_NAME=${QDRANT_RELEASE_NAME:-qdrant}
NAMESPACE=${QDRANT_NAMESPACE:-fluxibri-data}

helm repo add qdrant https://qdrant.github.io/qdrant-helm >/dev/null
helm repo update >/dev/null

cat <<'EOT'
[qdrant] Applying Helm release
 - release : ${RELEASE_NAME}
 - namespace: ${NAMESPACE}
 - values  : ${VALUES_FILE}
EOT

helm upgrade --install "${RELEASE_NAME}" qdrant/qdrant \
  --namespace "${NAMESPACE}" \
  --create-namespace \
  -f "${VALUES_FILE}" "$@"

echo "[qdrant] Release ${RELEASE_NAME} applied. Remember to run \"kubectl rollout status statefulset/${RELEASE_NAME}\"."