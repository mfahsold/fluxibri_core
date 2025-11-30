#!/usr/bin/env bash
# check_prereqs.sh - verify llama.cpp archives and Redis Stack health
# Prints basic tool versions so issues are easier to spot.
set -euo pipefail
if [[ ":${SKIP_CHECK_PREREQS:-}:" == ":1:" ]]; then
	exit 0
fi
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/../lib/redis.sh"
GO_BIN=${GO_BINARY:-go}
cd "$(flux_repo_root)"
env_file="config/env/llama_env.sh"
if [ -f "$env_file" ]; then
	# shellcheck disable=SC1090
	source "$env_file"
fi

# parse optional --arch flag and verbosity
ARCH=$(flux_detect_arch)
VERBOSE=1
while [[ $# -gt 0 ]]; do
        case $1 in
        --arch)
                ARCH=${2:-$ARCH}
                shift
                ;;
        --verbose|-v)
                VERBOSE=1
                ;;
        --quiet|-q)
                VERBOSE=0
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
	"$GO_BIN" build -o "$bin" ./cmd/tools/check_prereqs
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
name=$(redis_container_name)
if ! docker ps --filter "name=$name" --format '{{.Names}}' | grep -q "$name"; then
if systemctl is-active --quiet redis-stack-server ||
                [[ $(systemctl is-active redis-stack-server 2>/dev/null) == "active" ]] ||
                pgrep -f redis-stack-server >/dev/null 2>&1 ||
                systemctl is-active --quiet redis-server ||
                [[ $(systemctl is-active redis-server 2>/dev/null) == "active" ]] ||
                pgrep -f redis-server >/dev/null 2>&1; then
                echo "ℹ️ redis process detected" >&2
                exit 0
fi
        echo "❌ $name container not running" >&2
        if [[ $VERBOSE -eq 1 ]]; then
                docker inspect "$name" >&2 2>/dev/null || true
                docker logs --tail 20 "$name" >&2 2>/dev/null || true
        fi
        exit 1
fi

status=$(docker inspect -f '{{.State.Health.Status}}' "$name" 2>/dev/null || true)
if [[ -n $status && $status != healthy ]]; then
        echo "❌ $name container unhealthy: $status" >&2
        if [[ $VERBOSE -eq 1 ]]; then
                docker inspect "$name" >&2 2>/dev/null || true
                docker logs --tail 20 "$name" >&2 2>/dev/null || true
        fi
        exit 1
fi

exit 0
