#!/usr/bin/env bash
# Ensure k3s local-path storage directories exist on a worker node.
# Usage: ./scripts/k3s/prepare_local_path_storage.sh [<base-dir>] [<pvc-dir>]
# - base-dir defaults to /var/lib/rancher/k3s/storage
# - pvc-dir (optional) creates a specific PVC path beneath the base directory
set -euo pipefail

BASE_DIR="${1:-/var/lib/rancher/k3s/storage}"
PVC_DIR="${2:-}" # optional

sudo mkdir -p "$BASE_DIR"
# k3s local-path provisioner expects 0755 on each path component
sudo chmod 755 "$(dirname "$BASE_DIR")"
sudo chmod 755 "$BASE_DIR"

if [[ -n "$PVC_DIR" ]]; then
  FULL_PATH="$BASE_DIR/$PVC_DIR"
  sudo mkdir -p "$FULL_PATH"
  sudo chmod 777 "$FULL_PATH"
  echo "Ensured PVC directory: $FULL_PATH"
else
  echo "Ensured base directory: $BASE_DIR"
fi
