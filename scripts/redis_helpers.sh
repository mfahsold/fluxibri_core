#!/usr/bin/env bash
# Compatibility shim for legacy scripts sourcing redis helpers
set -euo pipefail

# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/redis.sh"
