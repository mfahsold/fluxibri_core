#!/usr/bin/env bash
# Redis-related helpers for Fluxibri scripts

if [[ -n "${__FLUX_REDIS_LIB_SOURCED:-}" ]]; then
  return 0
fi
__FLUX_REDIS_LIB_SOURCED=1

# Ensure common helpers are available
# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/common.sh"

flux_redis_container_name() {
  printf '%s' "${REDIS_CONTAINER_NAME:-redis}"
}

redis_container_name() {
  flux_redis_container_name "$@"
}

flux_redis_resolve_conf() {
  local candidate="$1"
  local path
  path=$(flux_abs_path "$candidate")
  case "$path" in
    /*|./*) ;;
    *) path="$(pwd)/$candidate" ;;
  esac
  if [[ ! -e "$path" ]]; then
    flux_die "redis.conf not found: $path"
  fi
  if [[ -d "$path" ]]; then
    flux_die "redis.conf path is a directory: $path"
  fi
  printf '%s' "$path"
}

flux_redis_ping() {
  local host="${1:-127.0.0.1}"
  local port="${2:-${REDIS_PORT:-6379}}"
  local password="${3:-${REDIS_PASSWORD:-}}"
  if command -v redis-cli >/dev/null 2>&1; then
    if [[ -n "$password" ]]; then
      redis-cli -h "$host" -p "$port" -a "$password" ping 2>/dev/null || return "$?"
    else
      redis-cli -h "$host" -p "$port" ping 2>/dev/null || return "$?"
    fi
  else
    return 1
  fi
}
