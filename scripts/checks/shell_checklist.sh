#!/usr/bin/env bash
# shellcheck shell=bash
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/../lib/redis.sh"
# shellcheck disable=SC1091
source "$script_dir/lib/env_check_common.sh"

flux_require_command docker

echo "## Redis-Container"
name=$(redis_container_name)

cleanup() {
    docker rm -f "$name" >/dev/null 2>&1 || true
}

trap cleanup EXIT
cleanup

docker run -d --name "$name" -p 6379:6379 redis/redis-stack-server:latest >/dev/null

REDIS_CONTAINER_NAME="$name" scripts/check_prereqs.sh

check_ffmpeg_dummy
run_short_go_tests
