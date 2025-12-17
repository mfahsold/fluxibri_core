#!/usr/bin/env bash
set -euo pipefail

# Prunes optional app manifests so only the core stack remains.
# Optional apps: searxng, depth-anything, immich, portainer, minio, voice, dashboard.

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$ROOT_DIR"

delete_dir_manifests() {
  local dir="$1"
  # Delete only Kubernetes manifests; skip Helm chart metadata and values files.
  find "$dir" -maxdepth 1 -type f -name '*.yaml' \
    ! -name 'Chart.yaml' \
    ! -name 'values.yaml' \
    ! -name 'values-override.yaml' \
    -print0 | xargs -r -0 -n1 kubectl delete --ignore-not-found -f
}

delete_dir_manifests deploy/k3s/apps/searxng/
delete_dir_manifests deploy/k3s/apps/depth-anything/
delete_dir_manifests deploy/k3s/apps/immich/
delete_dir_manifests deploy/k3s/apps/portainer/
delete_dir_manifests deploy/k3s/apps/minio/
delete_dir_manifests deploy/k3s/apps/voice/
delete_dir_manifests deploy/k3s/apps/dashboard/

echo "[prune_optional_apps] Done. Remaining stack should be core (Open WebUI, n8n, Qdrant, shared-storage, ComfyUI if applied)."
