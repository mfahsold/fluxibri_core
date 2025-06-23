#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  mount_model_cache.sh - mount model cache from a network share
#  Set MODEL_CACHE_SERVER to the NFS or SMB path and MODEL_CACHE to the
#  local directory. The script mounts the remote share during setup so
#  multiple nodes can reuse the same weights.
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${MODEL_CACHE:-$HOME/Fluxibri_local}"
if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  exit 0
fi

mkdir -p "$CACHE_DIR"
echo "ℹ️  Mounting model cache from $MODEL_CACHE_SERVER to $CACHE_DIR"
# mount remote share (e.g. NFS or SMB)
mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"

