#!/usr/bin/env bash
# Backwards-compatible wrapper for consolidated test runner.
set -euo pipefail

exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/test/run_tests.sh" extended-smoke "$@"
