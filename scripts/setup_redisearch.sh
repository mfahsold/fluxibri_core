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
if ! command -v $apt_cmd &>/dev/null; then
  echo "❌ apt-get not found. Install redisearch manually and copy redisearch.so to $MOD_DIR." >&2
  exit 1
fi
sudo $apt_cmd update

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
  echo "❌ Failed to download redis-redisearch or redis-stack-server. Install the module manually." >&2
  exit 1
fi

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
