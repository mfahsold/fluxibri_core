#!/usr/bin/env bash
# Build llama.cpp under third_party when missing.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if [[ ! -d third_party/llama.cpp ]]; then
  git clone --depth=1 https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
fi

cmake -S third_party/llama.cpp -B third_party/llama.cpp/build -DLLAMA_BUILD_TESTS=OFF
cmake --build third_party/llama.cpp/build --config Release
