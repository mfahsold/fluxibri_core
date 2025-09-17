#!/usr/bin/env bash
# wait_for_redis.sh - poll docker health until Redis is ready
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/../lib/redis.sh"

flux_load_dotenv "$(flux_repo_root)/.env"
flux_load_dotenv "$(flux_repo_root)/.env.local"
name="${REDIS_CONTAINER_NAME:-redis}"
timeout=${TIMEOUT_SEC:-60}
interval=${INTERVAL_SEC:-2}
host=${REDIS_HOST:-127.0.0.1}
port=${REDIS_PORT:-6379}
pass=${REDIS_PASSWORD:-}
dbg=${REDIS_WAIT_DEBUG:-}

ping_redis() {
  local h
  for h in "$host" 127.0.0.1 localhost; do
    [[ -n "$dbg" ]] && echo "DBG: PING $h:$port" >&2
    if flux_redis_ping "$h" "$port" "$pass"; then
      return 0
    fi
  done
  nc -z "$host" "$port" 2>/dev/null || nc -z 127.0.0.1 "$port" 2>/dev/null || nc -z localhost "$port" 2>/dev/null
}

end=$((SECONDS+timeout))
while (( SECONDS < end )); do
  status=$(docker inspect --format '{{.State.Health.Status}}' "$name" 2>/dev/null | tr -d '\r' | tr -d '\n' || true)
  [[ -z "$status" ]] && status=missing
  [[ -n "$dbg" ]] && echo "DBG: docker health status='$status'" >&2
  if [[ $status == healthy ]]; then
    echo "$name healthy"
    exit 0
  fi
  if [[ $status == missing ]]; then
    # Fallback: accept an already running Redis on REDIS_HOST:REDIS_PORT
    if ping_redis; then
      echo "redis reachable on ${host}:${port} (no container)"
      exit 0
    fi
    echo "$name not running; probing ${host}:${port}…" >&2
  else
    echo "waiting for $name ($status)..."
  fi
  sleep "$interval"
done
echo "timeout waiting for redis (container=$name host=${host} port=${port})" >&2
exit 1
