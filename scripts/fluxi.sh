#!/usr/bin/env bash
# fluxi.sh - wrapper to build/start or stop the Fluxibri stack
# Usage: scripts/fluxi.sh up|down [args]
# Verbose output is enabled by default so each command flutters across
# the terminal. Use -v or --verbose when calling `down` or `deinstall`
# to keep that chatter for cleanup steps.
# Extra arguments after `up` are forwarded to
# scripts/run_everything.sh and ultimately dev_startup.sh.
# Options after `down` are passed to cleanup_env.
set -euo pipefail
cd "$(dirname "$0")/.."

# central log file for all helper scripts
LOG_FILE=${LOG_FILE:-logs/fluxi.log}
mkdir -p "$(dirname "$LOG_FILE")"
# capture the full execution from the first flutter to service startup
exec > >(tee -a "$LOG_FILE") 2>&1

usage() {
  cat <<EOF
Usage: $(basename "$0") up [-v|--verbose] [extra args]
       $(basename "$0") down [-v|--verbose] [extra args]
       $(basename "$0") deinstall [-v|--verbose]
       $(basename "$0") env-info

Options after 'down' may include:
  --prune-builder    Drop BuildKit cache layers
  --prune-volumes    Remove orphaned Docker volumes
  --reset-repo       Run reset_repo_keep_models.sh to revert tracked files
  --force-reset      Skip confirmation when resetting the repo

up      Build container images and start the stack.
down    Stop services and clean up containers.
deinstall  Remove caches and reset Docker completely.
env-info  Print basic environment details.

Verbose output is enabled by default. The -v flag simply keeps verbose output
for cleanup commands. Any additional arguments after 'up' are passed directly to
run_everything.sh. Options after 'down' are forwarded to cleanup_env.
EOF
}

cmd=${1:-}
orig_cmd=$cmd
if [[ -z $cmd ]]; then
  usage >&2
  exit 1
fi

case $cmd in
  -h|--help)
    usage
    exit 0
    ;;
  up|down|deinstall|env-info)
    shift
    ;;
  *)
    usage >&2
    exit 1
    ;;
esac

VERBOSE=1
args=()
RESET_REPO=0
FORCE_RESET=0
for arg in "$@"; do
  case $arg in
    -v|--verbose)
      VERBOSE=1 ;;
    --webui)
      # forward the web UI flag so the hummingbird can spread its wings
      args+=("--webui") ;;
    --reset-repo)
      RESET_REPO=1 ;;
    --force-reset)
      FORCE_RESET=1 ;;
    *)
      args+=("$arg") ;;
  esac
done
[[ $VERBOSE -eq 1 ]] && set -x

if [[ $cmd == env-info ]]; then
  bash scripts/collect_env_info.sh
  exit 0
fi

if [[ $cmd == up ]]; then
  if (( VERBOSE )); then
    trap '$0 down -v' ERR INT
  else
    trap '$0 down' ERR INT
  fi
  if (( VERBOSE )); then
    bash scripts/run_everything.sh --build -v "${args[@]}"
  else
    bash scripts/run_everything.sh --build "${args[@]}"
  fi
  exit 0
fi

if [[ $cmd == deinstall ]]; then
  args+=(--prune-volumes --prune-builder --reset-daemon)
  cmd=down
fi

# down
if ! command -v go >/dev/null 2>&1; then
  echo "go not found" >&2
  exit 1
fi
if (( VERBOSE )); then
  VERBOSE=1 GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --skip-prune --verbose "${args[@]}"
else
  GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --skip-prune "${args[@]}"
fi
if (( RESET_REPO == 1 )); then
  reset_args=()
  (( FORCE_RESET )) && reset_args+=(--force)
  if (( VERBOSE )); then
    VERBOSE=1 bash scripts/reset_repo_keep_models.sh "${reset_args[@]}"
  else
    bash scripts/reset_repo_keep_models.sh "${reset_args[@]}"
  fi
fi
rm -rf registry-data redis_data
if [[ $orig_cmd == deinstall ]]; then
  rm -rf logs
fi
if [[ $orig_cmd == deinstall ]]; then
  rm -rf "${CACHE_DIR:-.buildx-cache}"
fi
