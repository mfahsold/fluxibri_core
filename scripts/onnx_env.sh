#!/usr/bin/env bash
# Print LD_LIBRARY_PATH for onnxruntime
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

scripts/setup_onnxruntime.sh >/dev/null || true

libdir=""
if [[ -f /usr/local/lib/libonnxruntime.so ]]; then
  libdir=/usr/local/lib
elif [[ -f "$HOME/.local/lib/libonnxruntime.so" ]]; then
  libdir="$HOME/.local/lib"
else
  libdir=$(python3 - <<'PY'
import onnxruntime, pathlib
print(pathlib.Path(onnxruntime.__file__).parent / 'capi')
PY
  )
fi

export LD_LIBRARY_PATH="$libdir:${LD_LIBRARY_PATH:-}"

echo "export LD_LIBRARY_PATH=\"$LD_LIBRARY_PATH\""
