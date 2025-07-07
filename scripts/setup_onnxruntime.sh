#!/usr/bin/env bash
# Ensure libonnxruntime.so is available
set -euo pipefail
FORCE=0
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"

usage(){
  cat <<EOF
Usage: $(basename "$0") [--force]

Ensures libonnxruntime.so is installed. Reuses any existing library unless
--force is provided.
EOF
}
shopt -s inherit_errexit 2>/dev/null || true

while [[ $# -gt 0 ]]; do
  case $1 in
    --force|-f) FORCE=1 ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      echo "Unknown option $1" >&2; usage; exit 1 ;;
  esac
  shift
done

# respect global debug flag so 'fluxi -v' enables verbose install logs
DEBUG=${ONNX_DEBUG:-${FLUXIBRI_DEBUG:-0}}
debug(){
  if [[ $DEBUG == 1 ]]; then
    echo "DBG $*" >&2
  fi
}

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "❌ $*" >&2; }


# check if library already present
# check if library already present
if ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
  if (( FORCE == 0 )); then
    log "onnxruntime already installed"
    exit 0
  fi
fi

install_via_apt(){
  if ! command -v apt-get >/dev/null; then
    return 1
  fi
  require_sudo

  warn "Installing onnxruntime via apt-get"
  sudo apt-get update -y

  local packages=()
  for pkg in onnxruntime onnxruntime-dev libonnxruntime-dev libonnxruntime1; do
    if apt-cache show "$pkg" >/dev/null 2>&1; then
      packages+=("$pkg")
    fi
  done

  if [ "${#packages[@]}" -eq 0 ]; then
    return 1
  fi

  if sudo apt-get install -y "${packages[@]}"; then
    debug "installed packages: ${packages[*]}"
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
      debug "python capi path: $libdir"
      dest=/usr/local/lib
      if ! test -w "$dest"; then
        dest="$HOME/.local/lib"
        mkdir -p "$dest"
        warn "No write access to /usr/local/lib; using $dest"
      fi
      for f in libonnxruntime.so libonnxruntime.so.* libonnxruntime_providers_shared.so; do
        for p in "$libdir"/$f; do
          [ -e "$p" ] || continue
          ln -sf "$p" "$dest/$(basename "$p")" || true
        done
      done
      # Ensure the generic libonnxruntime.so symlink exists for the dynamic loader
      for p in "$dest"/libonnxruntime.so.*; do
        [ -e "$p" ] || continue
        ln -sf "$(basename "$p")" "$dest/libonnxruntime.so"
        ln -sf "$(basename "$p")" "$dest/onnxruntime.so"
        break
      done
      debug "symlinks in $dest:" && ls -l "$dest"/libonnxruntime* "$dest"/onnxruntime.so >&2 || true
      if [ "$dest" = "/usr/local/lib" ]; then
        ldconfig
      else
        export LD_LIBRARY_PATH="$dest:${LD_LIBRARY_PATH:-}"
        warn "Set LD_LIBRARY_PATH to include $dest"
      fi
      debug "LD_LIBRARY_PATH=${LD_LIBRARY_PATH:-}"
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

if ! ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
  if [ -f /usr/local/lib/libonnxruntime.so ] || [ -f "$HOME/.local/lib/libonnxruntime.so" ]; then
    warn "onnxruntime installed in user directory"
  else
    err "onnxruntime library not found after installation"
    debug "searched paths via ldconfig -p" && ldconfig -p | grep onnxruntime >&2 || true
    exit 1
  fi
fi

log "onnxruntime installed"
