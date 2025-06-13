#!/usr/bin/env bash
# Check connectivity to a Buildx node.
# Usage: ./check_buildx_node.sh <IP>
set -euo pipefail

if [ $# -ne 1 ]; then
    echo "Usage: $0 <IP>" >&2
    exit 1
fi

IP="$1"

if ! ping -c 1 -W 1 "$IP" >/dev/null 2>&1; then
    echo "warning: unable to reach $IP" >&2
    exit 1
fi

docker -H "tcp://$IP:2375" version >/dev/null 2>&1 || {
    echo "warning: docker daemon on $IP unavailable" >&2
    exit 1
}

echo "$IP is ready for Buildx"
