#!/usr/bin/env bash
# Build llama.cpp library for Fluxibri
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ARCH=$(uname -m | grep -q x86_64 && echo amd64 || echo arm64)

while [[ $# -gt 0 ]]; do
  case $1 in
    --arch) ARCH=$2; shift;;
    --export) EXPORT=1;;
    --verbose) set -x;;
  esac
  shift
done

DIR="$ROOT/third_party/llama.cpp"
BUILD="$DIR/build"

if [[ ! -d $DIR ]]; then
  git clone --depth=1 https://github.com/ggerganov/llama.cpp.git "$DIR"
fi

cmake -S "$DIR" -B "$BUILD" -DLLAMA_BUILD_TESTS=OFF
cmake --build "$BUILD" --config Release

if [[ ${EXPORT:-0} -eq 1 ]]; then
  echo "export CGO_CFLAGS=-I${DIR}"
  echo "export CGO_CXXFLAGS=$CGO_CFLAGS"
  echo "export CGO_LDFLAGS=-L${BUILD} -lllama"
fi
