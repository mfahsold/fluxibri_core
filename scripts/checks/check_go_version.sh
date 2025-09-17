#!/usr/bin/env bash
# Helper to ensure Go is installed and at least the recommended version.
# Usage: source scripts/check_go_version.sh [--strict]
set -euo pipefail
GO_BIN=${GO_BINARY:-go}

STRICT=0
if [[ ${1:-} == --strict ]]; then
  STRICT=1
fi

REQUIRED_GO=${REQUIRED_GO:-$(awk '/^go /{print $2}' go.mod)}

if ! command -v "$GO_BIN" >/dev/null; then
  echo "✗ '$GO_BIN' not found. Install Go or run scripts/install_go_local.sh" >&2
  exit 1
fi

GO_VERSION=$(GOTOOLCHAIN=auto "$GO_BIN" version | awk '{print $3}' | sed 's/go//')

if [[ $(printf '%s\n%s' "$GO_VERSION" "$REQUIRED_GO" | sort -V | head -n1) != "$REQUIRED_GO" ]]; then
  if (( STRICT )); then
    echo "✗ Go ${REQUIRED_GO}+ required, found ${GO_VERSION}" >&2
    exit 1
  else
    echo "⚠️  Go ${REQUIRED_GO}+ recommended, found ${GO_VERSION}" >&2
  fi
fi
