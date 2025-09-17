#!/usr/bin/env bash
# Mount model cache from a network share.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

log_file=${LOG_FILE:-logs/mount_cache.log}
flux_ensure_dir "$(dirname "$log_file")"

CACHE_DIR="${MODEL_CACHE:-/mnt/fluxibri-models}"
if [[ -z ${MODEL_CACHE_SERVER:-} ]]; then
  flux_log_warn "MODEL_CACHE_SERVER unset; skipping mount"
  exit 0
fi

make_dir() {
  if mkdir -p "$CACHE_DIR" 2>/dev/null; then
    return 0
  fi
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    flux_log_info "requesting sudo to create $CACHE_DIR" | tee -a "$log_file"
    sudo mkdir -p "$CACHE_DIR"
  else
    flux_log_error "Failed to create $CACHE_DIR" | tee -a "$log_file"
    exit 1
  fi
}

make_dir

if mountpoint -q "$CACHE_DIR"; then
  flux_log_info "$CACHE_DIR already mounted" | tee -a "$log_file"
  exit 0
fi

flux_log_info "Mounting model cache from $MODEL_CACHE_SERVER to $CACHE_DIR" | tee -a "$log_file"

if ! mount "$MODEL_CACHE_SERVER" "$CACHE_DIR" 2>/dev/null; then
  if [[ $(id -u) -ne 0 ]] && command -v sudo >/dev/null; then
    flux_log_info "requesting sudo to mount $MODEL_CACHE_SERVER" | tee -a "$log_file"
    if ! sudo mount "$MODEL_CACHE_SERVER" "$CACHE_DIR"; then
      flux_log_error "Failed to mount $MODEL_CACHE_SERVER" | tee -a "$log_file"
      exit 1
    fi
  else
    flux_log_error "Failed to mount $MODEL_CACHE_SERVER" | tee -a "$log_file"
    exit 1
  fi
fi

if mountpoint -q "$CACHE_DIR"; then
  flux_log_success "Model cache available at $CACHE_DIR" | tee -a "$log_file"
else
  flux_log_error "Model cache mount failed" | tee -a "$log_file"
  exit 1
fi
