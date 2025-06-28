#!/usr/bin/env bash
# Install MkDocs and the Material theme via pipx.
# Usage: ./scripts/setup_mkdocs.sh
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"

if ! pipx list --include-injected 2>/dev/null | grep -q "package mkdocs"; then
  if ! command -v pipx >/dev/null; then
    if command -v apt-get >/dev/null; then
      echo "Installing pipx via apt" >&2
      require_sudo
      sudo apt-get update -y
      sudo apt-get install -y pipx python3-venv
    else
      echo "pipx not found. Install it via 'sudo apt install pipx python3-venv'" >&2
      exit 1
    fi
  fi

  pipx install mkdocs
else
  echo "mkdocs already installed via pipx"
fi

if ! pipx list | grep -q "mkdocs-material"; then
  pipx inject mkdocs mkdocs-material
fi
pipx ensurepath --force >/dev/null
mkdocs --version
