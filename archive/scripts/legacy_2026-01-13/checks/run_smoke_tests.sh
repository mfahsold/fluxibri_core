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
# Silence verbose gRPC client logs during smoke harness to keep output expectations stable
export GRPC_LOGGING=0

# Prefer local redis-server over Docker to make the smoke harness runnable
# on hosts without a Docker daemon.
if command -v redis-server >/dev/null 2>&1; then
  export REDIS_SERVER_BIN="$(command -v redis-server)"
fi

if (( ATTACH == 0 )); then
  flux_run_step "Starting devstack (background)" go run ./cmd/devstack &
  PID=$!
  trap 'kill $PID 2>/dev/null || true' EXIT
else
  PID=0
fi

# readiness: poll gRPC health if grpcurl exists, fallback to port check.
# Be TLS-aware: when GRPC_CERT_FILE/GRPC_KEY_FILE are set, prefer TLS probe.
ORCH_ADDR=${ORCH_ADDR:-127.0.0.1:9000}
TLS_ENABLED=0
[[ -n "${GRPC_CERT_FILE:-}" && -n "${GRPC_KEY_FILE:-}" ]] && TLS_ENABLED=1
deadline=$(( $(date +%s) + 20 ))
while true; do
  if command -v grpcurl >/dev/null 2>&1; then
    if (( TLS_ENABLED )); then
      # Try with CA when available; fall back to insecure verify for readiness only
      if [[ -n "${GRPC_CA_FILE:-}" ]]; then
        grpcurl -cacert "${GRPC_CA_FILE}" "$ORCH_ADDR" grpc.health.v1.Health/Check >/dev/null 2>&1 && break
      else
        grpcurl -insecure "$ORCH_ADDR" grpc.health.v1.Health/Check >/dev/null 2>&1 && break
      fi
    else
      grpcurl -plaintext "$ORCH_ADDR" grpc.health.v1.Health/Check >/dev/null 2>&1 && break
    fi
  else
    # Plain TCP check as a last resort
    (echo >/dev/tcp/${ORCH_ADDR/:/\/} 2>/dev/null) && break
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

# Check gRPC health (optional)
if command -v grpcurl >/dev/null 2>&1; then
  if (( TLS_ENABLED )); then
    if [[ -n "${GRPC_CA_FILE:-}" ]]; then
      grpcurl -cacert "${GRPC_CA_FILE}" "$ORCH_ADDR" grpc.health.v1.Health/Check || true
    else
      grpcurl -insecure "$ORCH_ADDR" grpc.health.v1.Health/Check || true
    fi
  else
    grpcurl -plaintext "$ORCH_ADDR" grpc.health.v1.Health/Check || true
  fi
fi

# Quick prompt test: when TLS is enabled, use the TLS doctor for a live probe
# instead of the plaintext-only 'prompt' command.
if (( TLS_ENABLED )); then
  ./fluxibri tls doctor --check --addr "$ORCH_ADDR" || true
else
  GOTOOLCHAIN=local go run ./cmd/fluxibri prompt "Hello"
fi

if (( ATTACH == 0 )) && (( PID > 0 )); then
  kill $PID 2>/dev/null || true
  wait $PID 2>/dev/null || true
fi
