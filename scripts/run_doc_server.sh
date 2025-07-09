#!/usr/bin/env bash
# Run the local documentation server.
# Usage: ./scripts/run_doc_server.sh [mkdocs|hugo] [extra args...]
# Example: use "-a localhost:8001" after "mkdocs" when port 8000 is busy
set -euo pipefail

MODE=${1:-mkdocs}
shift || true

cd "$(dirname "$0")/.."

# Ensure Go is available and matches the required major version.
source scripts/check_go_version.sh

# Determine the required Go toolchain version from go.mod
GO_REQUIRED=$(awk '/^go /{print $2}' go.mod)
: "${GOTOOLCHAIN:=go${GO_REQUIRED}}"


case "$MODE" in
  mkdocs)
    if ! command -v mkdocs >/dev/null; then
      echo "ℹ️ mkdocs not found. Running setup_mkdocs.sh..." >&2
      scripts/setup_mkdocs.sh
    fi
    exec mkdocs serve "$@"
    ;;
  hugo)
    if ! command -v hugo >/dev/null; then
      echo "ℹ️ hugo not found. Running setup_hugo.sh..." >&2
      scripts/setup_hugo.sh
    fi
    exec hugo server --source fluxdocs "$@"
    ;;
  *)
    echo "Usage: $0 [mkdocs|hugo] [extra args...]" >&2
    exit 1
    ;;
esac
