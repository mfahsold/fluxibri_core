#!/usr/bin/env bash
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
  cat <<'EOF'
Render and apply the NFS-backed shared model PV/PVC.

Usage:
  cd deploy/k3s/core/storage/shared-models-cache
  cp config.env.example config.env
  $EDITOR config.env
  ./apply.sh

Notes:
- This intentionally keeps private LAN IPs out of git. Values live in config.env.
- Requires: kubectl, envsubst
EOF
  exit 0
fi

if [[ ! -f ${here}/config.env ]]; then
  echo "error: missing ${here}/config.env (copy from config.env.example)" >&2
  exit 2
fi

if ! command -v kubectl >/dev/null 2>&1; then
  echo "error: kubectl not found" >&2
  exit 1
fi
if ! command -v envsubst >/dev/null 2>&1; then
  echo "error: envsubst not found (install gettext-base)" >&2
  echo "hint: sudo apt install -y gettext-base" >&2
  exit 1
fi

# shellcheck disable=SC1091
source "${here}/config.env"

: "${NFS_SERVER:?set NFS_SERVER in config.env}"
: "${NFS_PATH:?set NFS_PATH in config.env}"
: "${NAMESPACE:=llama-box-system}"
: "${PV_NAME:=nfs-models-pv}"
: "${PVC_NAME:=shared-models-cache}"
: "${CAPACITY:=500Gi}"
: "${NFS_VERS:=4.1}"

export NFS_SERVER NFS_PATH NAMESPACE PV_NAME PVC_NAME CAPACITY NFS_VERS

envsubst < "${here}/nfs-models.yaml.tpl" | kubectl apply -f -
