#!/usr/bin/env bash
# check_prereqs.sh - verify llama.cpp archives and Redis Stack health
# Prints basic tool versions so issues are easier to spot.
set -euo pipefail
GO_BIN=${GO_BINARY:-go}
cd "$(dirname "$0")/.."
env_file="local_env/llama_env.sh"
if [ -f "$env_file" ]; then
  # shellcheck disable=SC1090
  source "$env_file"
fi

# parse optional --arch flag
ARCH=$(go env GOARCH)
while [[ $# -gt 0 ]]; do
  case $1 in
    --arch)
      ARCH=${2:-$ARCH}
      shift
      ;;
    *)
      break
      ;;
  esac
  shift
done

bin="./check_prereqs"
expected="$ARCH"
case "$ARCH" in
  amd64) expected="x86-64" ;;
  arm64) expected="aarch64" ;;
esac
if [[ ! -x $bin ]] || ! file "$bin" | grep -q "$expected"; then
  echo "▶ building $bin" >&2
  "$GO_BIN" build -o "$bin" ./cmd/check_prereqs
fi

dir="third_party/llama.cpp/build/$ARCH"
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

# verify compiler toolchain
if ! command -v gcc >/dev/null 2>&1; then
  echo "❌ gcc not found" >&2
  exit 1
fi
if ! command -v pkg-config >/dev/null 2>&1; then
  echo "❌ pkg-config not found" >&2
  exit 1
fi
if ! pkg-config --exists llama; then
  echo "❌ llama.pc missing" >&2
  exit 1
fi

# check cross compiler when building for a different architecture
host=$(uname -m)
if [[ $ARCH == arm64 && $host == x86_64 ]]; then
  if ! command -v aarch64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "❌ aarch64-linux-gnu-gcc required for --arch arm64 on amd64" >&2
    exit 1
  fi
elif [[ $ARCH == amd64 && $host != x86_64 ]]; then
  if ! command -v x86_64-linux-gnu-gcc >/dev/null 2>&1; then
    echo "❌ x86_64-linux-gnu-gcc required for --arch amd64 on arm64" >&2
    exit 1
  fi
fi

# ensure redis container is running
REDIS_CONTAINER_NAME=${REDIS_CONTAINER_NAME:-redis-stack}
if ! docker ps --filter "name=$REDIS_CONTAINER_NAME" --format '{{.Names}}' | grep -q "$REDIS_CONTAINER_NAME"; then
  if pgrep -f redis-server >/dev/null 2>&1; then
    echo "ℹ️ redis-server process detected" >&2
    exit 0
  fi
  echo "❌ $REDIS_CONTAINER_NAME container not running" >&2
  exit 1
fi

exit 1
