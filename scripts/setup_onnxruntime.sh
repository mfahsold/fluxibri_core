#!/usr/bin/env bash
# Ensure libonnxruntime.so is available
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "❌ $*" >&2; }

# check if library already present
if ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
  log "onnxruntime already installed"
  exit 0
fi

install_via_apt(){
  if ! command -v apt-get >/dev/null; then
    return 1
  fi
  if sudo -n true 2>/dev/null; then
    warn "Installing onnxruntime via apt-get"
    sudo apt-get update -y && sudo apt-get install -y onnxruntime onnxruntime-dev
    return 0
  fi
  return 1
}

install_via_pip(){
  if command -v pip >/dev/null; then
    warn "Installing onnxruntime via pip (wheel contains libonnxruntime.so)"
<<<<<<< codex/fix-missing-onnxruntime.so-library
    pip install --user --break-system-packages onnxruntime
=======
    pip install --user onnxruntime
>>>>>>> main
    return 0
  fi
  return 1
}

if install_via_apt; then
  :
elif install_via_pip; then
  :
else
  err "Failed to install onnxruntime automatically. Please install it manually."
  exit 1
fi

if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
  err "onnxruntime library not found after installation"
  exit 1
fi

log "onnxruntime installed"
