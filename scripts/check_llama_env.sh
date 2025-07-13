#!/usr/bin/env bash
# Shell wrapper around the Go implementation.
set -euo pipefail
cd "$(dirname "$0")/.."

bin="./check_llama_env"
if [[ ! -x $bin ]]; then
  echo "✗ $bin not found. Build it with 'go build -o check_llama_env ./cmd/check_llama_env'" >&2
  exit 1
fi

if "$bin" "$@"; then
  exit 0
fi

if [[ ${1:-} == "--check" ]]; then
  exit 1
fi

echo "▶ check failed – rebuilding llama.cpp" >&2
scripts/setup_llama_cpp.sh --force

"$bin" "$@"
exit $?
