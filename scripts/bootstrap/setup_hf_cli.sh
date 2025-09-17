#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_hf_cli.sh – ensure huggingface-cli is available without Python helpers
# -----------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_silence_mise

if command -v huggingface-cli >/dev/null; then
  flux_log_success "huggingface-cli already installed"
  exit 0
fi

if command -v apt-get >/dev/null; then
  flux_log_warn "Installing huggingface-cli via apt-get"
  flux_require_sudo
  sudo apt-get update -y && sudo apt-get install -y huggingface-hub
else
  flux_die "apt-get not found. Please install huggingface-cli manually"
  exit 1
fi

huggingface-cli version
flux_log_info "Run 'huggingface-cli login' and export HF_TOKEN for private repos"
