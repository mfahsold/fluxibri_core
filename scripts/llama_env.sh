#!/usr/bin/env bash
# Print and export CGO environment variables for llama.cpp
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

source <(scripts/setup_llama_cpp.sh --export)

case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) arch=amd64 ;;
esac

lib="third_party/go-llama.cpp/build/${arch}/libbinding.a"
if [[ ! -f $lib ]]; then
  echo "🔨 building libbinding.a for $arch" >&2
  scripts/setup_llama_cpp.sh --arch "$arch" >&2
fi
libdir=$(realpath "third_party/go-llama.cpp/build/${arch}")
export CGO_LDFLAGS="-L${libdir} -lbinding -pthread -lstdc++"
export CGO_ENABLED=1

echo "export CGO_CFLAGS=\"$CGO_CFLAGS\""
echo "export CGO_CXXFLAGS=\"$CGO_CXXFLAGS\""
echo "export CGO_LDFLAGS=\"$CGO_LDFLAGS\""
