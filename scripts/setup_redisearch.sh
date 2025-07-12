#!/usr/bin/env bash
# Download redisearch.so for dev-up
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$script_dir/sudo_prompt.sh"

log(){ echo "▶ $*"; }
warn(){ echo "⚠️ $*" >&2; }
err(){ echo "✗ $*" >&2; }

verify_module() {
    local sum
    if [[ -n $EXPECT_SHA ]]; then
        sum=$(sha256sum "$MOD_DIR/redisearch.so" | awk '{print $1}')
        if [[ $sum != "$EXPECT_SHA" ]]; then
            err "checksum mismatch: $sum"
            return 1
        fi
        log "redisearch.so verified"
    fi
}

VERBOSE=0 FORCE=0
EXPECT_SHA=${REDISEARCH_SHA256:-}
for arg in "$@"; do
  case $arg in
    --verbose|-v) VERBOSE=1 ;;
    --force|-f) FORCE=1 ;;

    --help|-h)
      echo "Usage: $(basename "$0") [--verbose] [--force]"; exit 0 ;;
    *)
      err "unknown option $arg"; exit 1 ;;
  esac
done
(( VERBOSE )) && set -x

# remove left-over packages from previous runs
rm -f redis-redisearch_*.deb redis-stack-server_*.deb 2>/dev/null || true

# shellcheck disable=SC2154
trap 'rc=$?; if (( rc != 0 )); then
  echo "✗ setup_redisearch.sh failed (exit $rc)" >&2
  (( VERBOSE )) || echo "   Re-run with --verbose for debug output" >&2
fi
exit $rc' ERR

cd "$(dirname "$0")/.."
MOD_DIR="${REDIS_MODULES_DIR:-modules}"
mkdir -p "$MOD_DIR"
if [[ -f "$MOD_DIR/redisearch.so" ]]; then
  if (( FORCE == 0 )); then
    log "redisearch.so already present in $MOD_DIR"
    verify_module || exit 1
    exit 0
  fi
  rm -f "$MOD_DIR/redisearch.so"
fi

command -v dpkg-deb >/dev/null || { err "dpkg-deb missing"; exit 1; }

apt_cmd="apt-get"
apt_available=0
if command -v "$apt_cmd" &>/dev/null; then
  require_sudo
  sudo "$apt_cmd" update -y || warn "apt-get update failed"
  # download packages into a temporary directory to avoid leftovers on failure
  try_download() {
    local pkg=$1 tmpd
    tmpd=$(mktemp -d)
    if (cd "$tmpd" && "$apt_cmd" download "$pkg" >/dev/null 2>&1); then
      deb=$(find "$tmpd" -name '*.deb' -print -quit)
      if [[ -n $deb ]]; then
        mv "$deb" .
        deb=$(basename "$deb")
        rm -rf "$tmpd"
        return 0
      fi
    fi
    rm -rf "$tmpd"
    return 1
  }
  if try_download redis-redisearch; then
    apt_available=1
  elif try_download redis-stack-server; then
    apt_available=1
  else
    warn "apt download failed"
  fi
else
  warn "apt-get not found"
fi


if (( apt_available )); then
  extract_and_copy() {
    local deb=$1
    local tmpd
    tmpd=$(mktemp -d)
    dpkg-deb -x "$deb" "$tmpd"
    local so
    so=$(find "$tmpd" -name redisearch.so -print -quit)
    if [[ -z $so ]]; then
      err "redisearch.so not found in $deb"
      return 1
    fi
    cp "$so" "$MOD_DIR/"
    rm "$deb"
    rm -rf "$tmpd"
  }

  extract_and_copy "$deb"
  verify_module || exit 1
  log "redisearch.so copied to $MOD_DIR"
  exit 0
fi

# Docker fallback when apt packages are unavailable
if command -v docker &>/dev/null; then
  log "Fetching redisearch.so from redis/redis-stack-server Docker image"
  cid=$(docker create redis/redis-stack-server:latest)
  docker cp "$cid:/opt/redis-stack/lib/redis/modules/redisearch.so" "$MOD_DIR/" &&
    verify_module &&
    log "redisearch.so copied to $MOD_DIR" &&
    docker rm "$cid" >/dev/null
  exit 0
fi

err "Failed to obtain redisearch.so via apt or docker. Please install manually."
exit 1
