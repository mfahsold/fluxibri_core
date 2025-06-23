#!/usr/bin/env bash
# Helper to ensure Go is installed and at least the recommended version.
# Usage: source scripts/check_go_version.sh
set -euo pipefail
REQUIRED_GO=${REQUIRED_GO:-$(awk '/^go /{print $2}' go.mod)}
if ! command -v go >/dev/null; then
  echo "❌ 'go' not found. Install Go or run scripts/install_go_local.sh" >&2
  exit 1
fi
GO_VERSION=$(GOTOOLCHAIN=auto go version | awk '{print $3}' | sed 's/go//')
if [[ $(printf '%s\n%s' "$GO_VERSION" "$REQUIRED_GO" | sort -V | head -n1) != "$REQUIRED_GO" ]]; then
  echo "⚠️  Go ${REQUIRED_GO}+ recommended, found ${GO_VERSION}" >&2
fi
