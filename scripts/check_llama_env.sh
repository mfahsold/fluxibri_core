#!/usr/bin/env bash
# Shell wrapper around the Go implementation.
set -euo pipefail
cd "$(dirname "$0")/.."

bin="./check_llama_env"
if [[ ! -x $bin ]]; then
  echo "✗ $bin not found. Build it with 'go build -o check_llama_env ./cmd/check_llama_env'" >&2
  exit 1
fi

exec "$bin" "$@"
