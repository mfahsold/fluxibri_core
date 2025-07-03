#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  raspi_sync.sh - sync model cache from a Raspberry Pi share and verify weights
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${MODEL_CACHE:-/mnt/fluxibri-models}"
BACKUP_DIR="${LOCAL_BACKUP:-$HOME/Fluxibri_backup}"

if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  echo "MODEL_CACHE_SERVER not set" >&2
  exit 1
fi

mkdir -p "$CACHE_DIR" "$BACKUP_DIR"

# Mount the share if not already mounted
if ! mountpoint -q "$CACHE_DIR"; then
  echo "ℹ️  Mounting $MODEL_CACHE_SERVER into $CACHE_DIR"
  sudo mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"
fi

# Sync to local backup
rsync -a --delete "$CACHE_DIR/" "$BACKUP_DIR/"


# Verify model checksums
if command -v go >/dev/null; then
  go run ./cmd/verify_models --no-dotenv
else
  echo "go command not found, skipping model verification" >&2
fi
