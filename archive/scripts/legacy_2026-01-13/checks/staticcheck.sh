#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_require_command staticcheck
if [[ "$1" == "--exclude" ]]; then
    exclude=$2
    shift 2
    exec staticcheck -checks=inherit,-$exclude "$@"
else
    exec staticcheck "$@"
fi
