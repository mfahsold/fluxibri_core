#!/usr/bin/env bash
# ------------------------------------------------------------------------------
# sync_model_cache.sh - periodically sync MODEL_CACHE to a backup location
# and verify downloaded models.
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${MODEL_CACHE:-$HOME/Fluxibri_local}"
BACKUP_DIR="${LOCAL_BACKUP:-$HOME/Fluxibri_backup}"

mkdir -p "$CACHE_DIR" "$BACKUP_DIR"

rsync -a "$CACHE_DIR/" "$BACKUP_DIR/"

if command -v go >/dev/null; then
  go run ./cmd/verify_models --no-dotenv --check-architecture || true
fi
