#!/usr/bin/env bash
# Wait until the Docker daemon becomes responsive.
set -euo pipefail
TIMEOUT="${1:-30}"

for _ in $(seq "$TIMEOUT"); do
    if docker version >/dev/null 2>&1; then
        exit 0
    fi
    sleep 1
done

echo "docker not responding after $TIMEOUT seconds" >&2
exit 1

