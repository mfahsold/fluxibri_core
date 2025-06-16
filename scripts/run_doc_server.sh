#!/usr/bin/env bash
# Run the local documentation server after generating docs_index.json.
# Usage: ./scripts/run_doc_server.sh [mkdocs|hugo] [extra args...]
set -euo pipefail

MODE=${1:-mkdocs}
shift || true

cd "$(dirname "$0")/.."

# Ensure Go is available and matches the required major version.
source scripts/check_go_version.sh

# Refresh docs_index.json
echo "🔍 Generating docs_index.json"
GOTOOLCHAIN=local go run ./cmd/gen_doc_index

case "$MODE" in
  mkdocs)
    # Install MkDocs via pipx when missing. The Material theme is
    # injected into the same environment and does not need a separate
    # check since `mkdocs` will fail to start otherwise.
    if ! command -v mkdocs >/dev/null; then
      echo "ℹ️ mkdocs not found. Running setup_mkdocs.sh..." >&2
      scripts/setup_mkdocs.sh
    fi

    exec mkdocs serve "$@"
    ;;
  hugo)
    if ! command -v hugo >/dev/null; then
      echo "❌ hugo not found. Install the Hugo binary." >&2
      exit 1
    fi
    exec hugo server --source docs-hugo "$@"
    ;;
  *)
    echo "Usage: $0 [mkdocs|hugo] [extra args...]" >&2
    exit 1
    ;;
 esac
