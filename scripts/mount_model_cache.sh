#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  mount_model_cache.sh - mount model cache from a network share
#  Set MODEL_CACHE_SERVER to the NFS or SMB path and MODEL_CACHE to the
#  local directory. The script mounts the remote share during setup so
#  multiple nodes can reuse the same weights.
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${MODEL_CACHE:-/mnt/models}"
if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  exit 0
fi

if ! mkdir -p "$CACHE_DIR" 2>/dev/null; then
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    sudo mkdir -p "$CACHE_DIR"
  else
    echo "❌ Failed to create $CACHE_DIR" >&2
    exit 1
  fi
fi

if mountpoint -q "$CACHE_DIR"; then
  echo "ℹ️  $CACHE_DIR already mounted"
  exit 0
fi

echo "ℹ️  Mounting model cache from $MODEL_CACHE_SERVER to $CACHE_DIR"

# try plain mount first, fall back to sudo when not running as root
if ! mount "$MODEL_CACHE_SERVER" "$CACHE_DIR" 2>/dev/null; then
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    sudo mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"
  else
    echo "❌ Failed to mount $MODEL_CACHE_SERVER" >&2
    exit 1
  fi
fi

