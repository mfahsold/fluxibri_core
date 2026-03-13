#!/usr/bin/env bash
# Deprecated compatibility wrapper.
# Canonical path: scripts/ops/harmonize-claude.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TARGET_SCRIPT="$SCRIPT_DIR/harmonize-claude.sh"

echo "[deprecated] scripts/ops/cluster-harmonize.sh is deprecated."
echo "[deprecated] Delegating to scripts/ops/harmonize-claude.sh ..."

exec "$TARGET_SCRIPT" "$@"
