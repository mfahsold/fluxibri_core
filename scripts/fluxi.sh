#!/usr/bin/env bash
# fluxi.sh - wrapper to build/start or stop the Fluxibri stack
# Usage: scripts/fluxi.sh up|down [args]
# Verbose output is enabled by default so each command flutters across
# the terminal. Use -v or --verbose when calling `down` or `deinstall`
# to keep that chatter for cleanup steps.
# Extra arguments after `up` flutter over to
# scripts/run_everything.sh. Unknown flags are no longer ignored
# so a mistyped option ends the flight early.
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
       $(basename "$0") build [-v|--verbose] [extra args]
       $(basename "$0") down [-v|--verbose] [extra args]
       $(basename "$0") deinstall [-v|--verbose]
       $(basename "$0") env-info

Options after 'down' may include:
  --prune-builder    Drop BuildKit cache layers
  --prune-volumes    Remove orphaned Docker volumes
  --reset-repo       Run reset_repo_keep_models.sh to revert tracked files
  --force-reset      Skip confirmation when resetting the repo

up      Start the dev stack without building images.
build   Build images then run 'fluxi up'.
down    Stop services and clean up containers.
deinstall  Remove caches and reset Docker completely.
env-info  Print basic environment details.

Verbose output is enabled by default. The -v flag simply keeps verbose output
for cleanup commands. Flags after 'up' and 'down' are validated. Unknown
options abort the command with a short usage hint.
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
  up|build|down|deinstall|env-info)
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
restrict=0
[[ $orig_cmd == up || $orig_cmd == build || $orig_cmd == down ]] && restrict=1
while [[ $# -gt 0 ]]; do
  case $1 in
    -v|--verbose)
      VERBOSE=1 ;;
    --webui)
      if [[ $orig_cmd != up && $orig_cmd != build ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      args+=("--webui") ;;
    --prune-builder|--prune-volumes|--reset-daemon|--skip-prune|-f|--force)
      if [[ $orig_cmd != down && $orig_cmd != deinstall ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      args+=("$1") ;;
    --profile)
      if [[ $orig_cmd != down && $orig_cmd != deinstall ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      if [[ $# -lt 2 ]]; then
        echo "--profile requires an argument" >&2
        exit 1
      fi
      args+=("--profile" "$2")
      shift ;;
    --reset-repo)
      if [[ $orig_cmd != down && $orig_cmd != deinstall ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      RESET_REPO=1 ;;
    --*)
      if [[ $restrict -eq 1 ]]; then
        echo "Unknown option: $1" >&2
        usage >&2
        exit 1
      fi
      args+=("$1") ;;
    *)
      args+=("$1") ;;
  esac
  shift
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
    bash scripts/run_everything.sh -v "${args[@]}"
  else
    bash scripts/run_everything.sh "${args[@]}"
  fi
  exit 0
fi

if [[ $cmd == build ]]; then
  if (( VERBOSE )); then
    bash scripts/build_everything.sh -v
  else
    bash scripts/build_everything.sh
  fi
  exec "$0" up ${VERBOSE:+-v} "${args[@]}"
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
