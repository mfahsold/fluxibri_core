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

pipx install "huggingface_hub[cli]"
pipx ensurepath --force >/dev/null
huggingface-cli --version
echo "Run 'huggingface-cli login' and export HF_TOKEN for private repos."
