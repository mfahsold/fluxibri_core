#!/usr/bin/env bash
# Install and configure Conky resource monitor.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

root_dir="$(flux_repo_root)"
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

if ! command -v conky >/dev/null; then
  if command -v apt-get >/dev/null; then
    flux_log_info "Installing conky-all with Lua support"
    flux_require_sudo
    sudo apt-get update -y
    sudo apt-get install -y conky-all lua5.3 libcairo2-dev libimlib2-dev nfs-common lm-sensors
    if ! command -v sensors >/dev/null; then
      sudo sensors-detect --auto || flux_log_warn "sensors-detect failed"
    fi
  else
    flux_die "conky not found and automatic install not supported"
  fi
fi

flux_ensure_dir "$HOME/.config/conky"
cp -f "$config_src"/* "$HOME/.config/conky/"
chmod 644 "$HOME/.config/conky"/*

if (( start_conky )); then
  flux_log_info "Starting Conky"
  (conky -c "$HOME/.config/conky/conky.conf" &)
else
  flux_log_success "Installation complete. Start Conky manually with: conky -c $HOME/.config/conky/conky.conf"
fi
