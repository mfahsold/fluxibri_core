#!/usr/bin/env bash
# fluxi.sh - wrapper to build/start or stop the Fluxibri stack
# Usage: scripts/fluxi.sh up|down [-v] [extra args]
# Pass -v or --verbose to print each executed command. Extra arguments
# are forwarded to scripts/run_everything.sh and ultimately
# dev_startup.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  cat <<EOF
Usage: $(basename "$0") up [-v|--verbose] [extra args]
       $(basename "$0") down

up      Build container images and start the stack.
down    Stop services and clean up containers.

The -v flag is forwarded to run_everything.sh to enable verbose output.
Any additional arguments after 'up' are passed directly to run_everything.sh.
EOF
}

cmd=${1:-}
if [[ -z $cmd ]]; then
  usage >&2
  exit 1
fi

case $cmd in
  -h|--help)
    usage
    exit 0
    ;;
  up|down)
    shift
    ;;
  *)
    usage >&2
    exit 1
    ;;
esac

if [[ $cmd == up ]]; then
  trap '$0 down' ERR
  bash scripts/run_everything.sh --build "$@"
  exit 0
fi

# down
if ! command -v go >/dev/null 2>&1; then
  echo "go not found" >&2
  exit 1
fi
GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --prune-volumes --prune-builder
bash scripts/reset_repo_keep_models.sh
rm -rf registry-data redis_data logs
