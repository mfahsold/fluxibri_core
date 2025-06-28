#!/usr/bin/env bash
# Install hugo via apt or instruct manual installation
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"

if command -v hugo >/dev/null; then
  echo "hugo already installed"
  exit 0
fi

if command -v apt-get >/dev/null; then
  echo "Installing hugo via apt" >&2
  require_sudo
  sudo apt-get update -y
  sudo apt-get install -y hugo
else
  echo "❌ hugo not found and automatic install not supported." >&2
  echo "    Install Hugo manually from https://gohugo.io/" >&2
  exit 1
fi

hugo version
