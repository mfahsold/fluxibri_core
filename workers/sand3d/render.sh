#!/bin/sh
set -eu
exec python3 -Es "$(dirname "$0")/render_local.py" "$@"
