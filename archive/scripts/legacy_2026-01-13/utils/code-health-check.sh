#!/usr/bin/env bash
# Backwards-compatible wrapper for the consolidated health checker.
set -euo pipefail

exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/health/check-system-health.sh" code "$@"
