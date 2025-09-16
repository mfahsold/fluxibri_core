#!/usr/bin/env bash
# wait_for_redis.sh - poll docker health until redis-stack is ready
set -euo pipefail
source "$(dirname "$0")/mise_silence.sh" 2>/dev/null || true
name="${REDIS_CONTAINER_NAME:-redis-stack}"
timeout=${TIMEOUT_SEC:-60}
interval=${INTERVAL_SEC:-2}
host=${REDIS_HOST:-127.0.0.1}
port=${REDIS_PORT:-6379}
pass=${REDIS_PASSWORD:-}

ping_redis() {
  if command -v redis-cli >/dev/null; then
    # Try without auth first (covers the common case where no password is set)
    for h in "$host" 127.0.0.1 localhost; do
      pong=$(redis-cli -h "$h" -p "$port" ping 2>/dev/null || true)
      if [[ "$pong" == "PONG" ]]; then
        return 0
      fi
    done
    # If a password is configured, try with auth
    if [[ -n "$pass" ]]; then
      for h in "$host" 127.0.0.1 localhost; do
        pong=$(redis-cli -h "$h" -p "$port" -a "$pass" ping 2>/dev/null || true)
        if [[ "$pong" == "PONG" ]]; then
          return 0
        fi
      done
      # Handle the case: client sent AUTH but server has no password; retry no-auth
      for h in "$host" 127.0.0.1 localhost; do
        pong=$(redis-cli -h "$h" -p "$port" ping 2>/dev/null || true)
        if [[ "$pong" == "PONG" ]]; then
          return 0
        fi
      done
    fi
    return 1
  fi
  # best-effort TCP check via nc when redis-cli is unavailable
  nc -z "$host" "$port" 2>/dev/null || nc -z 127.0.0.1 "$port" 2>/dev/null || nc -z localhost "$port" 2>/dev/null
}

end=$((SECONDS+timeout))
while (( SECONDS < end )); do
  status=$(docker inspect --format '{{.State.Health.Status}}' "$name" 2>/dev/null || echo missing)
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
