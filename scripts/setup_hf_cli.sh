#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_hf_cli.sh – ensure huggingface-cli is available via pipx
# -----------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "❌ $*" >&2; }

if command -v huggingface-cli >/dev/null; then
  log "huggingface-cli already installed"
  exit 0
fi

if ! command -v pipx >/dev/null; then
  if command -v apt-get >/dev/null; then
    warn "pipx missing – installing via apt-get"
    if sudo -n true 2>/dev/null; then
      sudo apt-get update -y && sudo apt-get install -y pipx python3-venv
    else
      err "pipx missing and no passwordless sudo available"
      exit 1
    fi
  else
    err "pipx not found. Install it manually (pipx python3-venv)"
    exit 1
  fi
fi

if ! pipx list --include-injected 2>/dev/null | grep -q "huggingface_hub"; then
  log "Installing huggingface-cli via pipx"
  pipx install "huggingface_hub[cli]"
else
  log "huggingface-cli already present in pipx"
fi

pipx ensurepath --force >/dev/null
huggingface-cli --version
log "Run 'huggingface-cli login' and export HF_TOKEN for private repos"
