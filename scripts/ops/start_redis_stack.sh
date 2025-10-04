#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/../lib/redis.sh"


flux_load_dotenv .env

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

# Resolve redis.conf path. Prefer deploy/configs/redis.conf, then root redis.conf, or generate a minimal one.
repo_root="$(flux_repo_root)"
default_root_conf="$repo_root/redis.conf"
default_deploy_conf="$repo_root/deploy/configs/redis.conf"

candidate="${REDIS_CONF:-}"
if [[ -z "$candidate" ]]; then
  if [[ -f "$default_deploy_conf" ]]; then
    candidate="$default_deploy_conf"
  else
    candidate="$default_root_conf"
  fi
fi

if [[ ! -f "$candidate" ]]; then
  mkdir -p "$repo_root/build"
  candidate="$repo_root/build/redis_minimal.conf"
  cat >"$candidate" <<'EOF'
bind 127.0.0.1
port 6379
protected-mode yes
timeout 0
tcp-keepalive 300
daemonize no
supervised no
databases 16
save ""
EOF
fi

REDIS_CONF_PATH="$(flux_redis_resolve_conf "$candidate")"
health_cmd="redis-cli ping"
# Pick desired port: argument > env REDIS_PORT > default
port="${1:-${REDIS_PORT:-6379}}"
if [ -n "${REDIS_PASSWORD:-}" ]; then
  health_cmd="redis-cli -a \"$REDIS_PASSWORD\" ping"
fi
# redis.conf in this repo binds only to 127.0.0.1. We additionally strip
# any IPv6 bind directive ("::1") just in case and always append
# "bind 0.0.0.0" so the container listens on all interfaces.
# If port is busy, decide whether to skip container or relocate port
if nc -z 127.0.0.1 "$port" 2>/dev/null; then
  # If an existing Redis answers, skip starting a duplicate container
  if command -v redis-cli >/dev/null; then
    if [[ -n "${REDIS_PASSWORD:-}" ]]; then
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

# Pass REDIS_PASSWORD only if set (avoid unbound variable error)
env_args=()
if [[ -n "${REDIS_PASSWORD:-}" ]]; then
  env_args+=(-e "REDIS_PASSWORD=$REDIS_PASSWORD")
fi

# Build redis-server command with optional password
redis_cmd="redis-stack-server --bind 0.0.0.0 --port 6379 --save '' --appendonly no"
if [[ -n "${REDIS_PASSWORD:-}" ]]; then
  redis_cmd="$redis_cmd --requirepass '$REDIS_PASSWORD'"
fi

docker run -d --name "$name" "${platform_args[@]}" \
  -p "$port":6379 \
  -v redis_data:/data \
  "${env_args[@]}" \
  --health-cmd="$health_cmd" \
  --health-interval=10s --health-retries=10 --health-start-period=30s \
  redis/redis-stack-server:latest \
  sh -c "$redis_cmd"
