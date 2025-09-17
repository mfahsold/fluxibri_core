#!/usr/bin/env bash
# Wait until the Docker daemon becomes responsive.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

flux_require_command docker

TIMEOUT="${1:-30}"

for _ in $(seq "$TIMEOUT"); do
    if docker version >/dev/null 2>&1; then
        exit 0
    fi
    sleep 1
done

flux_die "docker not responding after $TIMEOUT seconds"
