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
  GOTOOLCHAIN=local go run ./cmd/gen_doc_index
  bash scripts/dev_startup.sh &
  PID=$!
  trap 'kill $PID' EXIT
  for _ in {1..5}; do
    if [ -f docs_index.json ]; then
      break
    fi
    sleep 1
  done
  test -f docs_index.json
else
  PID=0
fi

# wait briefly when attaching to give the server time to start
if (( ATTACH == 1 )); then
  sleep 5
fi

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
