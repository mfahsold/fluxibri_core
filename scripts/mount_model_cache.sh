#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  mount_model_cache.sh - placeholder for model cache mounts
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${MODEL_CACHE:-models}"
if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  exit 0
fi

mkdir -p "$CACHE_DIR"
echo "ℹ️  Mounting model cache from $MODEL_CACHE_SERVER to $CACHE_DIR"
# TODO: mount remote share here (e.g. NFS or SMB)
# mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"

