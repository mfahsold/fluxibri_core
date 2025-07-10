#!/usr/bin/env bash
# Deprecated helper. Use './fluxibri install' instead.
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
echo "⚠️  scripts/install_prerequisites.sh is deprecated. Use './fluxibri install'." >&2
exec "$script_dir/fluxibri" install "$@"
