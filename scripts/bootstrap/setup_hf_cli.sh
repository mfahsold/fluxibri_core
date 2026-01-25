#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_hf_cli.sh – ensure a Hugging Face CLI is available (huggingface-cli or hf)
# -----------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_silence_mise

have_cli() {
  command -v huggingface-cli >/dev/null 2>&1 || command -v hf >/dev/null 2>&1
}

if have_cli; then
  if command -v huggingface-cli >/dev/null 2>&1; then
    huggingface-cli --version || true
  else
    hf --version || true
  fi
  flux_log_success "Hugging Face CLI present"
  exit 0
fi

install_via_apt() {
  command -v apt-get >/dev/null 2>&1 || return 1
  flux_require_sudo
  sudo apt-get update -y
  # Prefer python3-huggingface-hub if available; fall back to huggingface-hub when present
  if apt-cache show python3-huggingface-hub >/dev/null 2>&1; then
    flux_log_info "Installing python3-huggingface-hub via apt"
    sudo apt-get install -y python3-huggingface-hub || return 1
  elif apt-cache show huggingface-hub >/dev/null 2>&1; then
    flux_log_info "Installing huggingface-hub via apt"
    sudo apt-get install -y huggingface-hub || return 1
  else
    return 1
  fi
  return 0
}

install_via_dnf() {
  command -v dnf >/dev/null 2>&1 || return 1
  flux_require_sudo || true
  flux_log_info "Installing python3-huggingface-hub via dnf"
  sudo dnf install -y python3-huggingface-hub || return 1
  return 0
}

ensure_pipx() {
  if command -v pipx >/dev/null 2>&1; then
    return 0
  fi
  if command -v apt-get >/dev/null 2>&1; then
    flux_require_sudo
    sudo apt-get update -y || true
    if sudo apt-get install -y pipx; then
      return 0
    fi
  fi
  # Fallback: install pipx via pip
  if command -v python3 >/dev/null 2>&1; then
    python3 -m pip install --user --upgrade pip pipx || return 1
    python3 -m pipx ensurepath || true
    return 0
  fi
  return 1
}

install_via_pipx() {
  ensure_pipx || return 1
  flux_log_info "Installing huggingface_hub via pipx"
  pipx install --global huggingface_hub || pipx install huggingface_hub || return 1
  # Ensure PATH update takes effect for current shell if possible
  if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
    export PATH="$HOME/.local/bin:$PATH"
  fi
  return 0
}

install_via_pip_user() {
  if ! command -v python3 >/dev/null 2>&1; then
    return 1
  fi
  flux_log_info "Installing huggingface_hub via pip (user)"
  python3 -m pip install --user --upgrade huggingface_hub || return 1
  if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
    export PATH="$HOME/.local/bin:$PATH"
  fi
  return 0
}

# Try in order: apt → dnf → pipx → pip --user
if ! install_via_apt; then
  install_via_dnf || install_via_pipx || install_via_pip_user || true
fi

if have_cli; then
  if command -v huggingface-cli >/dev/null 2>&1; then
    huggingface-cli --version || true
  else
    hf --version || true
  fi
  flux_log_success "Hugging Face CLI installed"
  flux_log_info "Run 'huggingface-cli login' (or 'hf auth login') to cache your token"
  exit 0
fi

flux_log_warn "Hugging Face CLI installation skipped or failed; continuing without it. HF_TOKEN in environment is still supported."
exit 0
