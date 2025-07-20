#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_hf_cli.sh – ensure huggingface-cli is available without Python helpers
# -----------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"
# Silence mise warning about idiomatic version files
mise settings add idiomatic_version_file_enable_tools python >/dev/null

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "✗ $*" >&2; }

if command -v huggingface-cli >/dev/null; then
  log "huggingface-cli already installed"
  exit 0
fi

if command -v apt-get >/dev/null; then
  warn "Installing huggingface-cli via apt-get"
  require_sudo
  sudo apt-get update -y && sudo apt-get install -y huggingface-hub
else
  err "apt-get not found. Please install huggingface-cli manually"
  exit 1
fi

huggingface-cli version
log "Run 'huggingface-cli login' and export HF_TOKEN for private repos"
