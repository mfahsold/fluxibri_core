#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure Go is available
if ! command -v go &>/dev/null; then
  echo "❌ 'go' not found. Install Go or run scripts/install_go_local.sh" >&2
  exit 1
fi

# Ensure Poetry is available
if ! command -v poetry &>/dev/null; then
  echo "❌ 'poetry' not found. Install it before running this script." >&2
  exit 1
fi

# Generate documentation index for retrieval tools
poetry run python scripts/gen_doc_index.py

# Start the local services
exec go run ./cmd/fluxibri dev-up "$@"
