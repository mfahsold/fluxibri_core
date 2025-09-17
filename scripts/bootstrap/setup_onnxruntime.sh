#!/usr/bin/env bash
# Ensure libonnxruntime.so is available
set -euo pipefail
FORCE=0
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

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
    flux_log_info "DBG $*"
  fi
}

log(){ flux_log_info "$@"; }
warn(){ flux_log_warn "$@"; }
err(){ flux_log_error "$@"; }


# check if library already present
# check if library already present
if ldconfig -p 2>/dev/null | grep -q libonnxruntime; then
  if (( FORCE == 0 )); then
    flux_log_success "onnxruntime already installed"
    exit 0
  fi
fi

install_via_apt(){
  if ! command -v apt-get >/dev/null; then
    return 1
  fi
  flux_require_sudo

  flux_log_warn "Installing onnxruntime via apt-get"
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


if install_via_apt; then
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
