#!/usr/bin/env bash
set -euo pipefail

# Delegate to consolidated checks
exec bash "$(cd "$(dirname "$0")/.." && pwd)/ci/checks.sh" buildx "$@"
