#!/usr/bin/env bash
# legacy wrapper forwarding to the Go command
set -euo pipefail
cd "$(dirname "$0")/.."
exec go run ./cmd/fluxibri devstack "$@"
