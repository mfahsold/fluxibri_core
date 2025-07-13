#!/usr/bin/env bash
# Verify llama.cpp build and CGO flags before running Go commands.
set -euo pipefail
ARCH="$(go env GOARCH)"
LIB="third_party/llama.cpp/build/${ARCH}/libllama.a"
if [[ ! -f "$LIB" ]]; then
  flags="--arch ${ARCH}"
  [[ ${LLAMA_LTO:-0} == 1 ]] && flags="--lto ${flags}"
  echo "✗ ${LIB} missing. Run scripts/setup_llama_cpp.sh ${flags}" >&2
  exit 1
fi
if [[ ${CGO_LDFLAGS:-} != *"${LIB%/*}"* ]] || [[ ${CGO_LDFLAGS:-} != *"-llama"* ]]; then
  echo "✗ CGO_LDFLAGS not set for llama.cpp. Run 'go run ./cmd/llama_flags > local_env/llama_env.sh && source local_env/llama_env.sh'" >&2
  exit 1
fi
