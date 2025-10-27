#!/usr/bin/env bash
# Legacy entry point retained for CLI compatibility.
set -euo pipefail

exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/run_build.sh" quickstart "$@"
