#!/usr/bin/env bash
# Run extended smoke/integration tests. Default unit tests exclude these cases
# to keep the feedback loop fast.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")"/.. && pwd)"
cd "$ROOT"

printf '▶ running smoke tag tests\n'
go test -tags smoke ./...

printf '\n▶ running memvid integration tests\n'
go test -tags memvid_integration ./pkg/memvid
