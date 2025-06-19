#!/usr/bin/env bash
# Run the local documentation server after generating docs_index.json.
# Usage: ./scripts/run_doc_server.sh [extra fasthttp args]
set -euo pipefail

MODE=internal

cd "$(dirname "$0")/.."

# Ensure Go is available and matches the required major version.
source scripts/check_go_version.sh

# Refresh docs_index.json unless skipped via SKIP_DOC_INDEX
if [[ -z "${SKIP_DOC_INDEX:-}" ]]; then
  echo "🔍 Generating docs_index.json"
  # Use a recent Go toolchain even when the system version is older.
  GOTOOLCHAIN=go1.24.1 go run ./cmd/gen_doc_index
else
  echo "ℹ️ SKIP_DOC_INDEX set, reusing existing docs_index.json" >&2
fi

exec go run ./cmd/internal_doc_server "$@"
