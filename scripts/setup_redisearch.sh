#!/usr/bin/env bash
# Download redisearch.so for dev-up
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
VERBOSE=0

trap 'rc=$?; if (( rc != 0 )); then
  echo "🚨 setup_redisearch.sh failed (rc=$rc)" >&2
  if (( VERBOSE == 0 )); then
    echo "ℹ️  Re-run with --verbose for debug output" >&2
  fi
fi' ERR

cd "$(dirname "$0")/.."
MOD_DIR="${REDIS_MODULES_DIR:-modules}"
mkdir -p "$MOD_DIR"
if [[ -f "$MOD_DIR/redisearch.so" ]]; then
  echo "redisearch.so already present in $MOD_DIR"
  exit 0
fi
while [[ $# -gt 0 ]]; do
  case $1 in
    -v|--verbose)
      VERBOSE=1 ;;
    -h|--help)
      echo "Usage: $(basename "$0") [--verbose]"; exit 0 ;;
    *)
      echo "❓ unknown option $1" >&2; exit 1 ;;
  esac
  shift
done
(( VERBOSE )) && set -x

apt_cmd="apt-get"
if ! command -v $apt_cmd &>/dev/null; then
  echo "❌ apt-get not found. Install redisearch manually and copy redisearch.so to $MOD_DIR." >&2
  exit 1
fi
sudo $apt_cmd update

# prefer redis-stack-server for a recent module but fall back to the
# redis-redisearch package available in Ubuntu repositories
if sudo $apt_cmd download redis-stack-server >/dev/null 2>&1; then
  deb=$(ls redis-stack-server_* | head -n1)
elif sudo $apt_cmd download redis-redisearch >/dev/null 2>&1; then
  deb=$(ls redis-redisearch_* | head -n1)
else
  echo "❌ Failed to download redis-stack-server or redis-redisearch. Install the module manually." >&2
  exit 1
fi

tmpd=$(mktemp -d)
dpkg-deb -x "$deb" "$tmpd"
cp "$tmpd"/usr/lib/redis/modules/redisearch.so "$MOD_DIR/"
rm "$deb"
rm -rf "$tmpd"
echo "✓ redisearch.so copied to $MOD_DIR"
