#!/usr/bin/env bash
# check_redisearch.sh - verify RediSearch module is loaded
# Usage: scripts/check_redisearch.sh [host] [port]
# host defaults to 127.0.0.1, port 6379
set -euo pipefail

host=${1:-127.0.0.1}
port=${2:-6379}

if ! redis-cli -h "$host" -p "$port" MODULE LIST | grep -q search; then
  echo "RediSearch module not loaded on $host:$port" >&2
  exit 1
fi

echo "RediSearch module loaded on $host:$port"
