#!/usr/bin/env bash
# wait_for_redis.sh - poll docker health until redis-stack is ready
set -euo pipefail
source "$(dirname "$0")/mise_silence.sh" 2>/dev/null || true
name="${REDIS_CONTAINER_NAME:-redis-stack}"
timeout=${TIMEOUT_SEC:-60}
interval=${INTERVAL_SEC:-2}
end=$((SECONDS+timeout))
while (( SECONDS < end )); do
  status=$(docker inspect --format '{{.State.Health.Status}}' "$name" 2>/dev/null || echo missing)
  if [[ $status == healthy ]]; then
    echo "$name healthy"
    exit 0
  fi
  if [[ $status == missing ]]; then
    echo "$name not running" >&2
  else
    echo "waiting for $name ($status)..."
  fi
  sleep "$interval"
done
echo "timeout waiting for $name" >&2
exit 1
