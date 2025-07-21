#!/usr/bin/env bash
# check_prereqs.sh - verify llama.cpp archives and Redis Stack health
set -euo pipefail
GO_BIN=${GO_BINARY:-go}
cd "$(dirname "$0")/.."

bin="./check_prereqs"
arch=$($GO_BIN env GOARCH)
expected="${arch}"
case "$arch" in
  amd64) expected="x86-64" ;;
  arm64) expected="aarch64" ;;
esac
if [[ ! -x $bin ]] || ! file "$bin" | grep -q "$expected"; then
  echo "▶ building $bin" >&2
  "$GO_BIN" build -o "$bin" ./cmd/check_prereqs
fi

dir="third_party/llama.cpp/build/$arch"
if [[ ! -f $dir/libllama.a && ! -f $dir/libllama.so && ! -f $dir/libllama_all.a ]]; then
  echo "❌ libllama.{a,so} missing in $dir" >&2
  echo "   Run scripts/setup_llama_cpp.sh --force" >&2
  exit 1
fi

if "$bin" "$@"; then
  exit 0
fi


# verify ffmpeg and docker binaries exist
if ! command -v ffmpeg >/dev/null 2>&1; then
  echo "❌ ffmpeg not found" >&2
  exit 1
fi

DOCKER_BIN="$(command -v docker || command -v docker.io || true)"
if [[ -z $DOCKER_BIN ]]; then
  echo "❌ docker not found" >&2
  exit 1
fi

exit 1
