#!/usr/bin/env bash
# Sync model cache from a Raspberry Pi share and verify weights.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

CACHE_DIR="${MODEL_CACHE:-/mnt/fluxibri-models}"
BACKUP_DIR="${LOCAL_BACKUP:-$HOME/Fluxibri_backup}"

if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  flux_die "MODEL_CACHE_SERVER not set"
fi

flux_ensure_dir "$CACHE_DIR"
flux_ensure_dir "$BACKUP_DIR"

if ! mountpoint -q "$CACHE_DIR"; then
  flux_log_info "Mounting $MODEL_CACHE_SERVER into $CACHE_DIR"
  sudo mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"
fi

rsync -a --delete "$CACHE_DIR/" "$BACKUP_DIR/"

if command -v go >/dev/null; then
  go run ./cmd/tools/verify_models --no-dotenv
else
  flux_log_warn "go command not found, skipping model verification"
fi
