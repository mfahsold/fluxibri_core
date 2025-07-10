#!/usr/bin/env bash
# Deprecated helper. Use './fluxibri check' instead.
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
echo "⚠️  scripts/check_prerequisites.sh is deprecated. Use './fluxibri check'." >&2
exec "$script_dir/fluxibri" check "$@"
