#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Generate documentation index for retrieval tools
poetry run python scripts/gen_doc_index.py

# Start the local services
exec go run ./cmd/fluxibri dev-up "$@"
