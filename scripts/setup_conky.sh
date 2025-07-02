#!/usr/bin/env bash
# -----------------------------------------------------------------------------
# setup_conky.sh - install and launch the Conky resource monitor
# Copies the repo configuration to ~/.config/conky and starts Conky.
# -----------------------------------------------------------------------------
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(cd "$script_dir/.." && pwd)"
config_src="${CONFIG_SRC:-$root_dir/infra/conky}"
start_conky=1

usage() {
  echo "Usage: $0 [--install-only]"
}

for arg in "$@"; do
  case "$arg" in
    --install-only) start_conky=0 ;;
    -h|--help) usage; exit 0 ;;
    *) usage; exit 1 ;;
  esac
done

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }

if ! command -v conky >/dev/null; then
  if command -v apt-get >/dev/null; then
    log "Installing conky-all with Lua support"
    sudo apt-get update -y
    sudo apt-get install -y conky-all lua5.3 libcairo2-dev libimlib2-dev nfs-common lm-sensors
    if ! command -v sensors >/dev/null; then
      sudo sensors-detect --auto || warn "sensors-detect failed"
    fi
  else
    warn "conky not found and automatic install not supported"
    exit 1
  fi
fi

mkdir -p "$HOME/.config/conky"
cp -f "$config_src"/* "$HOME/.config/conky/"
chmod 644 "$HOME/.config/conky"/*

log "Starting Conky"
if [ "$start_conky" -eq 1 ]; then
  (conky -c "$HOME/.config/conky/conky.conf" &)
else
  log "Installation complete. Start Conky manually with: conky -c $HOME/.config/conky/conky.conf"
fi

