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
case "$(uname -m)" in
  aarch64|arm64)
    platform_args+=(--platform linux/arm64)
    ;;
esac
if docker ps -a --format '{{.Names}}' | grep -q "^$name$"; then
  docker rm -f "$name"
fi

# remove outdated volume accidentally created when REDIS_CONF was a relative path
if docker volume ls --format '{{.Name}}' | grep -q '^redis.conf$'; then
  docker volume rm redis.conf >/dev/null || true
fi

# ensure persistent volume
docker volume create redis_data >/dev/null

REDIS_CONF_PATH="${REDIS_CONF:-$(git rev-parse --show-toplevel)/redis.conf}"
# resolve to an absolute path when possible
if command -v realpath >/dev/null; then
  REDIS_CONF_PATH=$(realpath "$REDIS_CONF_PATH")
else
  REDIS_CONF_PATH=$(readlink -f "$REDIS_CONF_PATH")
fi
# docker treats plain strings without a leading './' or '/' as named volumes
case "$REDIS_CONF_PATH" in
  /*|./*) ;;
  *) REDIS_CONF_PATH="$(pwd)/$REDIS_CONF_PATH" ;;
esac
if [ ! -e "$REDIS_CONF_PATH" ]; then
  echo "redis.conf not found: $REDIS_CONF_PATH" >&2
  exit 1
fi
if [ -d "$REDIS_CONF_PATH" ]; then
  echo "redis.conf path is a directory: $REDIS_CONF_PATH" >&2
  exit 1
fi
health_cmd="redis-cli ping"
# Pick desired port: argument > env REDIS_PORT > default
port="${1:-${REDIS_PORT:-6379}}"
if [ -n "$REDIS_PASSWORD" ]; then
  health_cmd="redis-cli -a \"$REDIS_PASSWORD\" ping"
fi
# redis.conf in this repo binds only to 127.0.0.1. We additionally strip
# any IPv6 bind directive ("::1") just in case and always append
# "bind 0.0.0.0" so the container listens on all interfaces.
# If port is busy, decide whether to skip container or relocate port
if nc -z 127.0.0.1 "$port" 2>/dev/null; then
  # If an existing Redis answers, skip starting a duplicate container
  if command -v redis-cli >/dev/null; then
    if [[ -n "$REDIS_PASSWORD" ]]; then
      pong=$(redis-cli -h 127.0.0.1 -p "$port" -a "$REDIS_PASSWORD" ping 2>/dev/null || true)
    else
      pong=$(redis-cli -h 127.0.0.1 -p "$port" ping 2>/dev/null || true)
    fi
    if [[ "$pong" == "PONG" ]]; then
      echo "ℹ️  existing redis on 127.0.0.1:$port — skipping container"
      exit 0
    fi
  fi
  # find a free alternative port starting at 6380
  newp=6380
  while nc -z 127.0.0.1 "$newp" 2>/dev/null; do newp=$((newp+1)); done
  echo "ℹ️  host port $port busy; using $newp for container"
  port="$newp"
  # Export for subsequent scripts in this shell
  export REDIS_PORT="$port"
  # Persist to .env.local for the CLI
  if [ -w . ]; then
    touch .env.local
    if grep -q '^REDIS_PORT=' .env.local; then
      sed -i "s/^REDIS_PORT=.*/REDIS_PORT=$port/" .env.local
    else
      echo "REDIS_PORT=$port" >> .env.local
    fi
  fi
fi

docker run -d --name "$name" "${platform_args[@]}" \
  -p "$port":6379 \
  -v "$REDIS_CONF_PATH:/redis.conf:ro" \
  -v redis_data:/data \
  -e REDIS_PASSWORD \
  --health-cmd="$health_cmd" \
  --health-interval=10s --health-retries=10 --health-start-period=30s \
  redis/redis-stack-server:latest \
  sh -c 'grep -v "^bind 127\.0\.0\.1" /redis.conf | grep -v "^bind ::1" > /tmp/redis.conf && \
    echo "bind 0.0.0.0" >> /tmp/redis.conf && \
    if [ -n "$REDIS_PASSWORD" ]; then
      echo "requirepass $REDIS_PASSWORD" >> /tmp/redis.conf
    fi && \
    redis-stack-server /tmp/redis.conf'
