#!/usr/bin/env bash
# Rebuilds llama.cpp with examples, skipping tests.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(dirname "$script_dir")"
cd "$root_dir/third_party/llama.cpp"

rm -rf build/amd64
cmake -B build/amd64 -S . \
  -DLLAMA_BUILD_EXAMPLES=ON \
  -DLLAMA_BUILD_TESTS=OFF

cmake --build build/amd64 --target llama-cli -- -j"$(nproc)"
echo "✅  llama-cli ready → build/amd64/bin/llama-cli"
