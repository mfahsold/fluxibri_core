#!/usr/bin/env bash
# check_prereqs.sh - verify llama.cpp archives and Redis Stack health
set -euo pipefail
cd "$(dirname "$0")/.."

bin="./check_prereqs"
if [[ ! -x $bin ]]; then
  echo "▶ building $bin" >&2
  go build -o check_prereqs ./cmd/check_prereqs
fi

if "$bin" "$@"; then
  exit 0
fi

exit 1
