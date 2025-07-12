#!/usr/bin/env bash
# Verify llama.cpp build and CGO flags before running Go commands.
set -euo pipefail
ARCH="$(go env GOARCH)"
LIB="third_party/llama.cpp/build/${ARCH}/libllama.a"
if [[ ! -f "$LIB" ]]; then
  echo "❌ ${LIB} missing. Run scripts/setup_llama_cpp.sh --arch ${ARCH}" >&2
  exit 1
fi
if [[ ${CGO_LDFLAGS:-} != *"${LIB%/*}"* ]] || [[ ${CGO_LDFLAGS:-} != *"-llama"* ]]; then
  echo "❌ CGO_LDFLAGS not set for llama.cpp. Run 'source <(scripts/setup_llama_cpp.sh --export)'" >&2
  exit 1
fi
