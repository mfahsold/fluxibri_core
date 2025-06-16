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
    if ! command -v mkdocs >/dev/null; then
      echo "❌ mkdocs not found. Install 'mkdocs' via pip." >&2
      exit 1
    fi
    python3 - <<'EOF'
import pkgutil, sys
if pkgutil.find_loader('mkdocs_material') is None:
    sys.exit(1)
EOF
    if [ $? -ne 0 ]; then
      echo "❌ mkdocs-material not found. Install it via 'pip install mkdocs-material'." >&2
      exit 1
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
