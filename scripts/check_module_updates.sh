#!/usr/bin/env bash
# List Go modules that have newer versions available. Optionally prints a stub
# message for emailing the results when $MODULE_UPDATE_EMAIL is set. The real
# mail integration is not implemented yet.
# Usage: ./scripts/check_module_updates.sh
set -euo pipefail

cd "$(dirname "$0")/.."

# Verify Go 1.24+ is present because go.work requires it
if ! command -v go >/dev/null; then
  echo "❌ 'go' not found. Install Go 1.24 or newer." >&2
  exit 1
fi
GO_VERSION=$(GOTOOLCHAIN=local go version | awk '{print $3}' | sed 's/go//')
case $GO_VERSION in
  1.2[4-9]*|2.*) ;;
  *)
    echo "❌ Go 1.24+ required, found ${GO_VERSION}" >&2
    exit 1
    ;;
esac

if ! command -v jq >/dev/null; then
  echo "❌ 'jq' not found. Install jq to parse module updates." >&2
  exit 1
fi

UPDATES=$(GOTOOLCHAIN=local go list -u -m -json all | \
  jq -r 'select(.Update) | "\(.Path) \(.Version) -> \(.Update.Version)"')

if [[ -z "$UPDATES" ]]; then
  echo "All modules are up to date."
  exit 0
fi

echo "$UPDATES"

# Stub email notification until a real mail service exists
if [[ -n "${MODULE_UPDATE_EMAIL:-}" ]]; then
  echo "[stub] Would send update summary to $MODULE_UPDATE_EMAIL" >&2
fi


