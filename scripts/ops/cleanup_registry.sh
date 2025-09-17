#!/usr/bin/env bash
# Remove the flux-registry container and free the chosen port.
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
flux_require_sudo
REGISTRY_PORT="${1:-5000}"

command -v ss >/dev/null 2>&1 || {
    echo "ss command not found. Install iproute2." >&2
    exit 1
}


docker rm -f flux-registry >/dev/null 2>&1 || true
pids=$(ss -tulpn | grep ":${REGISTRY_PORT}" | awk '{print $6}' | cut -d',' -f2)
if [ -n "$pids" ]; then
    sudo kill -9 $pids || true
fi
sudo systemctl restart docker
$(dirname "$0")/wait_for_docker.sh 30
