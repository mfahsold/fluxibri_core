#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  mount_model_cache.sh - mount model cache from a network share
#  Set MODEL_CACHE_SERVER to the NFS or SMB path and MODEL_CACHE to the
#  local directory. The script mounts the remote share during setup so
#  multiple nodes can reuse the same weights.
# ------------------------------------------------------------------------------

# Structured logging helper
log() { printf '%s|%s\n' "$(date '+%F %T')" "$*"; }

set -euo pipefail

LOG_FILE=${LOG_FILE:-logs/mount_cache.log}
mkdir -p "$(dirname "$LOG_FILE")"

CACHE_DIR="${MODEL_CACHE:-/mnt/fluxibri-models}"
if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  exit 0
fi

if ! mkdir -p "$CACHE_DIR" 2>/dev/null; then
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    log "requesting sudo to create $CACHE_DIR" | tee -a "$LOG_FILE"
    sudo mkdir -p "$CACHE_DIR"
  else
    log "✗ Failed to create $CACHE_DIR" | tee -a "$LOG_FILE" >&2
    exit 1
  fi
fi

if mountpoint -q "$CACHE_DIR"; then
  log "ℹ️  $CACHE_DIR already mounted" | tee -a "$LOG_FILE"
  exit 0
fi

log "ℹ️  Mounting model cache from $MODEL_CACHE_SERVER to $CACHE_DIR" | tee -a "$LOG_FILE"

# try plain mount first, fall back to sudo when not running as root
if ! mount "$MODEL_CACHE_SERVER" "$CACHE_DIR" 2>/dev/null; then
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    log "requesting sudo to mount $MODEL_CACHE_SERVER" | tee -a "$LOG_FILE"
    if ! sudo mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"; then
      log "✗ Failed to mount $MODEL_CACHE_SERVER" | tee -a "$LOG_FILE" >&2
      exit 1
    fi
  else
    log "✗ Failed to mount $MODEL_CACHE_SERVER" | tee -a "$LOG_FILE" >&2
    exit 1
  fi
fi

if mountpoint -q "$CACHE_DIR"; then
  log "✓ Model cache available at $CACHE_DIR" | tee -a "$LOG_FILE"
else
  log "✗ Model cache mount failed" | tee -a "$LOG_FILE" >&2
  exit 1
fi

