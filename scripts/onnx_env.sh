#!/usr/bin/env bash
# Print LD_LIBRARY_PATH for onnxruntime
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
GOTOOLCHAIN=auto go run ./cmd/loadenv >/dev/null
cat local_env/onnx_env.sh
