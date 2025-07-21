#!/usr/bin/env bash
# Install MkDocs and the Material theme without Python tooling.
# Usage: ./scripts/setup_mkdocs.sh
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"
# Silence mise warning about idiomatic version files
source "$script_dir/mise_silence.sh"

if ! command -v mkdocs >/dev/null; then
  if command -v apt-get >/dev/null; then
    echo "Installing mkdocs via apt" >&2
    require_sudo
    sudo apt-get update -y
    sudo apt-get install -y mkdocs mkdocs-material
  else
    echo "mkdocs not found and apt-get unavailable" >&2
    exit 1
  fi
else
  echo "mkdocs already installed"
fi

mkdocs --version
