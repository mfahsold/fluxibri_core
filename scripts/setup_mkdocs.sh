#!/usr/bin/env bash
# Install MkDocs and the Material theme via pipx.
# Usage: ./scripts/setup_mkdocs.sh
set -euo pipefail

if command -v mkdocs >/dev/null; then
  echo "mkdocs already installed"
  exit 0
fi

if ! command -v pipx >/dev/null; then
  if command -v apt-get >/dev/null; then
    echo "Installing pipx via apt" >&2
    sudo apt-get update -y
    sudo apt-get install -y pipx python3-venv
  else
    echo "pipx not found. Install it via 'sudo apt install pipx python3-venv'" >&2
    exit 1
  fi
fi

pipx install mkdocs-material
pipx ensurepath --force >/dev/null
mkdocs --version
