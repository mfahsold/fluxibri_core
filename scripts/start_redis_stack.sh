#!/usr/bin/env bash
set -euo pipefail

echo "▶ ensure redis-stack container"
if docker ps -a --format '{{.Names}}' | grep -q '^redis-stack$'; then
  docker rm -f redis-stack
fi

docker run -d --name redis-stack \
  -p 6379:6379 \
  --health-cmd="redis-cli ping" \
  --health-interval=10s --health-retries=5 \
  redis/redis-stack-server:latest
