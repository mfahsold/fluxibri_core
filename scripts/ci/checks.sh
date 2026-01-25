#!/usr/bin/env bash
set -euo pipefail

# Small consolidation for CI checks (KISS): exposes subcommands
# Usage: scripts/ci/checks.sh buildx
#        scripts/ci/checks.sh registry [--wait N --timeout S]

CMD=${1:-}
shift || true
case "$CMD" in
  buildx)
    echo "[checks] running buildx self-check"
    docker buildx version || { echo "docker buildx not available"; exit 2; }
    echo "available builders:"
    docker buildx ls || true
    echo "inspect default builder:"
    docker buildx inspect --bootstrap || true
    ;;
  registry)
    # Delegate to registry-healthcheck with passed args
    echo "[checks] running registry-healthcheck $@"
    bash "$(cd "$(dirname "$0")/../" && pwd)/registry-healthcheck.sh" "$@"
    ;;
  *)
    echo "Usage: $0 {buildx|registry} [args]" >&2
    exit 2
    ;;
esac
