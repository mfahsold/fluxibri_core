#!/usr/bin/env bash
# Deprecated helper that now delegates to the canonical Quickstart/TUI workflow.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}" )" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

printf 'WARNING: scripts/start_local_stack.sh is deprecated. Use `./fluxibri up --non-interactive` instead.\n'

if [ ! -x ./fluxibri ]; then
    printf 'ERROR: ./fluxibri binary not found. Run `./scripts/quickstart.sh --build-only` first.\n'
    exit 1
fi

exec ./fluxibri up --non-interactive "$@"
