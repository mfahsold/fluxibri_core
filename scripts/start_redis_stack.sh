#!/usr/bin/env bash
set -euo pipefail
script_dir="$(dirname "$0")"
# shellcheck disable=SC1090
source "$script_dir/redis_helpers.sh"

# load environment variables safely
set +u
if [ -f .env ]; then
  set -o allexport
  source .env
  set +o allexport
fi
set -u

name=$(redis_container_name)
echo "▶ ensure $name container"

# use arm64 image when running on ARM hosts
platform_args=()
case $(uname -m) in
  aarch64|arm64)
    platform_args+=(--platform linux/arm64)
    ;;
esac
if docker ps -a --format '{{.Names}}' | grep -q "^$name$"; then
  docker rm -f "$name"
fi

# ensure persistent volume
docker volume create redis_data >/dev/null

REDIS_CONF_PATH="${REDIS_CONF:-$(git rev-parse --show-toplevel)/redis.conf}"
docker run -d --name "$name" "${platform_args[@]}" \
  -p 6379:6379 \
  -v "$REDIS_CONF_PATH:/redis.conf:ro" \
  -v redis_data:/data \
  --health-cmd="redis-cli ping" \
  --health-interval=10s --health-retries=5 \
  redis/redis-stack-server:latest \
  sh -c "grep -v '^bind 127\\.0\\.0\\.1' /redis.conf > /tmp/redis.conf && \
    if [ -n \"$REDIS_PASSWORD\" ]; then echo 'requirepass $REDIS_PASSWORD' >> /tmp/redis.conf; fi && \
    redis-stack-server /tmp/redis.conf"
