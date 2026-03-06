#!/usr/bin/env bash
# check_prereqs.sh - verify current Fluxibri local dev prerequisites
set -euo pipefail

if [[ ":${SKIP_CHECK_PREREQS:-}:" == ":1:" ]]; then
    exit 0
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

STRICT=${PREREQS_STRICT:-0}

require_cmd() {
    local cmd="$1"
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "❌ $cmd not found" >&2
        exit 1
    fi
}

echo "▶ Checking Fluxibri prerequisites..."

# Core requirements for quickstart/local rollout
require_cmd bash
require_cmd make
require_cmd go
require_cmd docker

if ! docker info >/dev/null 2>&1; then
    echo "❌ Docker daemon not reachable" >&2
    exit 1
fi

# Optional strict checks for CI/advanced hosts
if [[ "$STRICT" -eq 1 ]]; then
    require_cmd git
    require_cmd curl
    require_cmd jq
    require_cmd ffmpeg
fi

echo "✓ go: $(go version)"
echo "✓ docker: $(docker --version)"
echo "✓ make: $(make --version | head -n1)"
echo "✓ Prerequisite check passed"

exit 0
