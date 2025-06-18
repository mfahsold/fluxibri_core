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

<<<<<<< HEAD
exec go run ./cmd/internal_doc_server "$@"
=======
case "$MODE" in
  mkdocs)
    # Always prefer the pipx-managed MkDocs environment so the
    # Material theme is available. A system-wide installation can
    # shadow the pipx version which leads to the 'theme not recognised'
    # error reported by some users.
    if ! pipx list --include-injected | grep -q "package mkdocs"; then
      echo "ℹ️ mkdocs not installed via pipx. Running setup_mkdocs.sh..." >&2
      scripts/setup_mkdocs.sh
    else
      # Ensure the Material theme is present even if mkdocs exists.
      if ! pipx list --include-injected | grep -q "mkdocs-material"; then
        echo "ℹ️ injecting mkdocs-material into mkdocs venv" >&2
        pipx inject mkdocs mkdocs-material
      fi
      pipx ensurepath --force >/dev/null
    fi

    exec mkdocs serve "$@"
    ;;
  hugo)
    if ! command -v hugo >/dev/null; then
      echo "ℹ️ hugo not found. Running setup_hugo.sh..." >&2
      scripts/setup_hugo.sh
    fi
    exec hugo server --source docs-hugo "$@"
    ;;
  *)
    echo "Usage: $0 [mkdocs|hugo] [extra args...]" >&2
    exit 1
    ;;
 esac
>>>>>>> 56fcd4a6 (docs: polish hugo palette)
