#!/bin/bash
set -e
script_dir="$(dirname "$0")"
# shellcheck disable=SC1090
source "$script_dir/redis_helpers.sh"
source "$script_dir/env_check_common.sh"

echo "## Redis-Container"
name=$(redis_container_name)
docker rm -f "$name" >/dev/null 2>&1 || true
docker run -d --name "$name" -p 6379:6379 redis/redis-stack-server:latest >/dev/null

REDIS_CONTAINER_NAME="$name" scripts/check_prereqs.sh

check_ffmpeg_dummy
run_short_go_tests
