#!/usr/bin/env bash
# Download redisearch.so for dev-up
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
VERBOSE=0
for arg in "$@"; do
  case $arg in
    --verbose|-v) VERBOSE=1 ;;

    --help|-h)
      echo "Usage: $(basename "$0") [--verbose]"; exit 0 ;;
    *)
      echo "❓ unknown option $arg" >&2; exit 1 ;;
  esac
done
(( VERBOSE )) && set -x

trap 'rc=$?; if (( rc != 0 )); then
  echo "❌ setup_redisearch.sh failed (exit $rc)" >&2
  (( VERBOSE )) || echo "   Re-run with --verbose for debug output" >&2
fi
exit $rc' ERR

cd "$(dirname "$0")/.."
MOD_DIR="${REDIS_MODULES_DIR:-modules}"
mkdir -p "$MOD_DIR"
if [[ -f "$MOD_DIR/redisearch.so" ]]; then
  echo "redisearch.so already present in $MOD_DIR"
  exit 0
fi

apt_cmd="apt-get"
if command -v $apt_cmd &>/dev/null; then
  if ! sudo $apt_cmd update; then
    echo "⚠️ apt-get update failed. Falling back to docker image" >&2
    apt_available=0
  else
    apt_available=1
  fi
else
  echo "⚠️ apt-get not found. Falling back to docker image" >&2
  apt_available=0
fi

if (( apt_available )); then
  # prefer the Ubuntu package first and fall back to redis-stack-server if available
  try_download() {
    sudo $apt_cmd download "$1" >/dev/null 2>&1 && return 0
    return 1
  }

  if try_download redis-redisearch; then
    deb=$(ls redis-redisearch_* | head -n1)
  elif try_download redis-stack-server; then
    deb=$(ls redis-stack-server_* | head -n1)
  else
    apt_available=0
  fi
fi

if (( apt_available )); then
  extract_and_copy() {
    local deb=$1 tmpd=$(mktemp -d)
    dpkg-deb -x "$deb" "$tmpd"
    local so
    so=$(find "$tmpd" -name redisearch.so -print -quit)
    if [[ -z $so ]]; then
      echo "❌ redisearch.so not found in $deb" >&2
      return 1
    fi
    cp "$so" "$MOD_DIR/"
    rm "$deb"
    rm -rf "$tmpd"
  }

  extract_and_copy "$deb"
  echo "✓ redisearch.so copied to $MOD_DIR"
  exit 0
fi

# Docker fallback when apt packages are unavailable
if command -v docker &>/dev/null; then
  echo "▶ Fetching redisearch.so from redis/redis-stack-server Docker image" >&2
  cid=$(docker create redis/redis-stack-server:latest)
  docker cp "$cid:/opt/redis-stack/lib/redis/modules/redisearch.so" "$MOD_DIR/" &&
    echo "✓ redisearch.so copied to $MOD_DIR" &&
    docker rm "$cid" >/dev/null
  exit 0
fi

echo "❌ Failed to obtain redisearch.so via apt or docker. Please install manually." >&2
exit 1
