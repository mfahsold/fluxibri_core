#!/usr/bin/env bash
# check_rs_index.sh - verify RediSearch index exists
# Usage: scripts/check_rs_index.sh [host] [port]
# host defaults to 127.0.0.1, port 6379

host=${1:-127.0.0.1}
port=${2:-6379}

# Pseudocode implementation
# 1. Use redis-cli to list indexes
# 2. Fail if 'emb_idx' is not found

indexes=$(redis-cli -h "$host" -p "$port" FT._LIST 2>/dev/null)
if ! echo "$indexes" | grep -q "emb_idx"; then
  echo "emb_idx not found on $host:$port" >&2
  exit 1
fi

echo "emb_idx ready on $host:$port"
