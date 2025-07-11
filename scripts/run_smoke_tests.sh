#!/usr/bin/env bash
# Simple smoke test sequence for local development
set -euo pipefail
cd "$(dirname "$0")/.."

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

if (( ATTACH == 0 )); then
  go run ./cmd/devstack &
  PID=$!
  trap 'kill $PID' EXIT
else
  PID=0
fi

# wait briefly for startup when attaching or running in background
if (( ATTACH == 1 )); then
  sleep 5
else
  sleep 3
fi

# verify redisearch module and initial index
scripts/check_redisearch.sh
scripts/check_rs_index.sh

# Check gRPC health
if command -v grpcurl >/dev/null; then
  grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
fi

# Quick prompt test
GOTOOLCHAIN=local go run ./cmd/fluxibri prompt "Hello"

if (( ATTACH == 0 )); then
  kill $PID
  wait $PID 2>/dev/null || true
fi
