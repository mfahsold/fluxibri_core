#!/usr/bin/env bash
# fluxi.sh - wrapper to build/start or stop the Fluxibri stack
# Usage: scripts/fluxi.sh up|down [args]
# Pass -v or --verbose to print each executed command.
# Extra arguments after `up` are forwarded to
# scripts/run_everything.sh and ultimately dev_startup.sh.
# Options after `down` are passed to cleanup_env.
set -euo pipefail
cd "$(dirname "$0")/.."

cmd=${1:-}
if [[ $cmd != "up" && $cmd != "down" ]]; then
  echo "Usage: $0 up|down [args]" >&2
  exit 1
fi

shift

if [[ $cmd == up ]]; then
  trap '$0 down' ERR
  bash scripts/run_everything.sh --build "$@"
  exit 0
fi

VERBOSE=0
args=()
for arg in "$@"; do
  case $arg in
    -v|--verbose)
      VERBOSE=1 ;;
    *)
      args+=("$arg") ;;
  esac
done
[[ $VERBOSE -eq 1 ]] && set -x

# down
if ! command -v go >/dev/null 2>&1; then
  echo "go not found" >&2
  exit 1
fi
if (( VERBOSE )); then
  VERBOSE=1 GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --prune-volumes --prune-builder "${args[@]}"
else
  GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --prune-volumes --prune-builder "${args[@]}"
fi
if (( VERBOSE )); then
  VERBOSE=1 bash scripts/reset_repo_keep_models.sh
else
  bash scripts/reset_repo_keep_models.sh
fi
rm -rf registry-data redis_data logs
