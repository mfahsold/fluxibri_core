#!/usr/bin/env bash
# Install the huggingface CLI in an isolated environment via pipx.
# Usage: ./scripts/setup_hf_cli.sh
set -euo pipefail

if command -v huggingface-cli >/dev/null; then
  echo "huggingface-cli already installed"
  exit 0
fi

if ! command -v pipx >/dev/null; then
  echo "pipx not found. Install it via 'sudo apt install pipx python3-venv'" >&2
  exit 1
fi

# Ensure the user-specific bin directory is in PATH
pipx ensurepath >/dev/null

pipx install "huggingface_hub[cli]"
huggingface-cli version
