#!/usr/bin/env bash
# Compatibility shim exposing require_sudo via the shared library
set -euo pipefail

# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

require_sudo() {
  flux_require_sudo "$@"
}
