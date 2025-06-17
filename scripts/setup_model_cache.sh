#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_model_cache.sh – mount remote model weights via NFS
# -----------------------------------------------------------------------------
set -euo pipefail

: "${MODEL_CACHE_SERVER:?MODEL_CACHE_SERVER not set}"
: "${MODEL_CACHE_EXPORT:?MODEL_CACHE_EXPORT not set}"
MOUNT_POINT="${MODEL_CACHE:-/mnt/models}"

sudo mkdir -p "$MOUNT_POINT"
if ! mountpoint -q "$MOUNT_POINT"; then
  echo "▶ mounting ${MODEL_CACHE_SERVER}:${MODEL_CACHE_EXPORT} on $MOUNT_POINT"
  sudo mount -t nfs "${MODEL_CACHE_SERVER}:${MODEL_CACHE_EXPORT}" "$MOUNT_POINT"
else
  echo "ℹ️  model cache already mounted at $MOUNT_POINT"
fi
