#!/usr/bin/env bash
# Simple smoke test sequence for local development
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"

source scripts/check_go_version.sh

VERBOSE=0
ATTACH=0
for arg in "$@"; do
  case $arg in
    --attach|-a)
      ATTACH=1 ;;
    --verbose|-v)
      VERBOSE=1 ;;
  esac
done

[[ $VERBOSE -eq 1 ]] && set -x

export SMOKE_SKIP_EMB_SEED=1
export SMALL_MODEL_PATH=${SMALL_MODEL_PATH:-/dev/null}
export MICRO_MODEL_PATH=${MICRO_MODEL_PATH:-dummy}
export NO_DOTENV=1

if (( ATTACH == 0 )); then
  flux_run_step "Starting devstack (background)" go run ./cmd/devstack &
  PID=$!
  trap 'kill $PID 2>/dev/null || true' EXIT
else
  PID=0
fi

# readiness: poll gRPC health if grpcurl exists, fallback to port check
ORCH_ADDR=${ORCH_ADDR:-127.0.0.1:9000}
deadline=$(( $(date +%s) + 20 ))
while true; do
  if command -v grpcurl >/dev/null 2>&1; then
    if grpcurl -plaintext "$ORCH_ADDR" grpc.health.v1.Health/Check >/dev/null 2>&1; then
      break
    fi
  else
    if (echo >/dev/tcp/${ORCH_ADDR/:/\/} 2>/dev/null); then
      break
    fi
  fi
  if (( $(date +%s) >= deadline )); then
    flux_log_warn "orchestrator not ready within timeout; continuing"
    break
  fi
  sleep 0.5
done

# verify initial index unless explicitly skipped by caller (quickstart harness)
if [[ "${SMOKE_SKIP_EMB_SEED:-}" != "1" ]]; then
  scripts/check_rs_index.sh
fi

# Check gRPC health
if command -v grpcurl >/dev/null; then
  grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
fi

# Quick prompt test
GOTOOLCHAIN=local go run ./cmd/fluxibri prompt "Hello"

if (( ATTACH == 0 )) && (( PID > 0 )); then
  kill $PID 2>/dev/null || true
  wait $PID 2>/dev/null || true
fi
