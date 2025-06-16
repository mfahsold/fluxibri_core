#!/usr/bin/env bash
# Simple smoke test sequence for local development
set -euo pipefail
cd "$(dirname "$0")/.."

source scripts/check_go_version.sh

GOTOOLCHAIN=local go run ./cmd/gen_doc_index

# start dev stack in background
bash scripts/dev_startup.sh --skip-tests &
PID=$!
trap 'kill $PID' EXIT

# wait for docs_index.json to appear
for _ in {1..5}; do
  if [ -f docs_index.json ]; then
    break
  fi
  sleep 1
done
test -f docs_index.json

sleep 5

# Check gRPC health
if command -v grpcurl >/dev/null; then
  grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
fi

# Quick prompt test
GOTOOLCHAIN=local go run ./cmd/fluxibri prompt "Hello"

kill $PID
wait $PID 2>/dev/null || true
