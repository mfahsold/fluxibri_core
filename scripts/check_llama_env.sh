#!/usr/bin/env bash
# Verify llama.cpp build and CGO flags before running Go commands.
set -euo pipefail
if ! command -v nm >/dev/null; then
  echo "✗ 'nm' not found. Install binutils or add it to PATH." >&2
  exit 1
fi
ARCH="$(go env GOARCH)"
LIB="third_party/llama.cpp/build/${ARCH}/libllama.a"
if [[ ! -f "$LIB" ]]; then
  flags="--arch ${ARCH}"
  echo "✗ ${LIB} missing. Run scripts/setup_llama_cpp.sh ${flags}" >&2
  exit 1
fi
if ! nm -g "$LIB" 2>/dev/null | grep -E -q "[TW] .*ggml_backend_cpu_repack_buffer_type"; then
  echo "✗ ${LIB} missing ggml_backend_cpu_repack_buffer_type. Run scripts/setup_llama_cpp.sh --force" >&2
  exit 1
fi
if ! nm -g "$LIB" 2>/dev/null | grep -E -q "[TW] .*quantize_row_q4_0"; then
  echo "✗ ${LIB} built without k-quants. Run scripts/setup_llama_cpp.sh --force" >&2
  exit 1
fi
if [[ ${CGO_LDFLAGS:-} != *"${LIB%/*}"* ]] || [[ ${CGO_LDFLAGS:-} != *"-llama"* ]]; then
  echo "✗ CGO_LDFLAGS not set for llama.cpp. Run 'go run ./cmd/llama_flags > local_env/llama_env.sh && source local_env/llama_env.sh'" >&2
  exit 1
fi
