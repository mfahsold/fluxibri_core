#!/usr/bin/env bash
# install_prerequisites.sh - Install core packages for Fluxibri
# Usage: scripts/install_prerequisites.sh [--yes]
set -euo pipefail

cd "$(dirname "$0")/.."

AUTO_YES=0
if [[ ${1:-} == --yes ]]; then
  AUTO_YES=1
fi

confirm(){
  if (( AUTO_YES )); then
    return 0
  fi
  read -rp "Install required packages using $1? [y/N] " ans
  [[ $ans =~ ^[Yy]$ ]]
}

os=$(uname)

if [[ $os == Darwin* ]]; then
  if ! command -v brew >/dev/null 2>&1; then
    echo "Homebrew not found. Install it from https://brew.sh first." >&2
    exit 1
  fi
  pkgs=(git git-lfs go cmake pkg-config redis curl)
  if confirm "brew"; then
    brew update
    brew install "${pkgs[@]}"
  else
    echo "Installation aborted" >&2
    exit 1
  fi
else
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  source "$script_dir/sudo_prompt.sh"
  require_sudo
  pkgs=(docker.io docker-buildx-plugin docker-compose-plugin docker-compose-v2 \
    build-essential cmake libcurl4-openssl-dev pkg-config golang-go git git-lfs \
    curl gh redis-stack-server netcat-openbsd file gcc-aarch64-linux-gnu)
  if confirm "apt"; then
    apt-get update -y
    DEBIAN_FRONTEND=noninteractive apt-get install -y "${pkgs[@]}"
  else
    echo "Installation aborted" >&2
    exit 1
  fi
fi
