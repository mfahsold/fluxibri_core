#!/usr/bin/env bash
# Helper to ensure Go is installed and at least the recommended version.
# Usage: source scripts/check_go_version.sh
set -euo pipefail
REQUIRED_GO=${REQUIRED_GO:-1.24}
if ! command -v go >/dev/null; then
  echo "❌ 'go' not found. Install Go or run scripts/install_go_local.sh" >&2
  exit 1
fi
GO_VERSION=$(GOTOOLCHAIN=local go version | awk '{print $3}' | sed 's/go//')
if [[ ${GO_VERSION%.*} != ${REQUIRED_GO}* ]]; then
  echo "⚠️  Go ${REQUIRED_GO}+ recommended, found ${GO_VERSION}" >&2
fi
