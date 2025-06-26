#!/usr/bin/env bash
# Ensure libonnxruntime.so is available
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "❌ $*" >&2; }


# check if library already present
# check if library already present
if ldconfig -p 2>/dev/null | grep -q libonnxruntime || ls "$HOME"/.local/lib/libonnxruntime.so* >/dev/null 2>&1; then
  log "onnxruntime already installed"
  export LD_LIBRARY_PATH="$HOME/.local/lib:${LD_LIBRARY_PATH-}"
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
    pip install --user --break-system-packages onnxruntime
    if command -v python3 >/dev/null; then
      libdir=$(python3 - <<'EOF'
import onnxruntime, pathlib
print(pathlib.Path(onnxruntime.__file__).parent / 'capi')
EOF
)
      mkdir -p "$HOME/.local/lib"
      for f in libonnxruntime.so libonnxruntime.so.* libonnxruntime_providers_shared.so; do
        for p in "$libdir"/$f; do
          [ -e "$p" ] || continue
          dest="/usr/local/lib/$(basename "$p")"
          if ln -sf "$p" "$dest" 2>/dev/null; then
            :
          elif sudo -n ln -sf "$p" "$dest" 2>/dev/null; then
            :
          else
            ln -sf "$p" "$HOME/.local/lib/$(basename "$p")"
            export LD_LIBRARY_PATH="$HOME/.local/lib:${LD_LIBRARY_PATH-}"
          fi
        done
      done
      sudo ldconfig 2>/dev/null || true
    fi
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

if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime && ! ls "$HOME"/.local/lib/libonnxruntime.so* >/dev/null 2>&1; then
  err "onnxruntime library not found after installation"
  exit 1
fi

log "onnxruntime installed"
