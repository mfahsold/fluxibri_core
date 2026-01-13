#!/usr/bin/env bash
# Wrapper for legacy Dockerfile path: scripts/install_onnxruntime.sh
# For maintainers: the canonical script lives at scripts/install/install_onnxruntime.sh
set -euo pipefail
SCRIPT_DIR=$(dirname "$0")
exec "$SCRIPT_DIR"/install/install_onnxruntime.sh "$@"
