#!/usr/bin/env bash
# Build llama.cpp examples only
set -euo pipefail
cd "$(dirname "$0")/.."
arch=$(go env GOARCH)
cmake -S third_party/llama.cpp \
  -B third_party/llama.cpp/build/$arch \
  -DLLAMA_BUILD_EXAMPLES=ON \
  -DLLAMA_BUILD_TESTS=OFF
cmake --build third_party/llama.cpp/build/$arch --config Release --parallel $(nproc)
