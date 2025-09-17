#!/usr/bin/env bash
# List Go modules that have newer versions available.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

GO_BIN=${GO_BINARY:-go}

flux_require_command "$GO_BIN" jq

GO_VERSION=$(GOTOOLCHAIN=local "$GO_BIN" version | awk '{print $3}' | sed 's/go//')
case $GO_VERSION in
  1.2[5-9]*|2.*) ;;
  *) flux_die "Go 1.25+ required, found ${GO_VERSION}" ;;
 esac

updates=$(GOTOOLCHAIN=local "$GO_BIN" list -u -m -json all \
  | jq -r 'select(.Update) | "\(.Path) \(.Version) -> \(.Update.Version)"')

if [[ -z "$updates" ]]; then
  flux_log_success "All modules are up to date."
  exit 0
fi

printf '%s\n' "$updates"

if [[ -n "${MODULE_UPDATE_EMAIL:-}" ]]; then
  flux_log_warn "[stub] Would send update summary to $MODULE_UPDATE_EMAIL"
fi
