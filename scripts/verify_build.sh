#!/usr/bin/env bash
# Quickly rebuild the dev stack and run Go tests
set -euo pipefail
cd "$(dirname "$0")/.."

bin=${FLUXIBRI_BIN:-fluxibri}
if ! command -v "$bin" >/dev/null; then
  bin="./fluxibri"
fi

"$bin" devstack --build

go test ./... | tee verify.log
grep -q "FAIL" verify.log && exit 1
