#!/usr/bin/env bash
# env_check.sh - verify local tooling and run a minimal test suite
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"
# shellcheck disable=SC1091
source "$script_dir/lib/env_check_common.sh"

cleanup() {
  docker rm -f env-check-redis >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "## Redis container"
docker rm -f env-check-redis >/dev/null 2>&1 || true
docker run -d --name env-check-redis -p 6379:6379 redis/redis-stack-server:latest >/dev/null
sleep 3
if ! docker ps --format '{{.Names}}' | grep -q env-check-redis; then
  echo "❌ redis container failed to start" >&2
  exit 1
fi

REDIS_CONTAINER_NAME=env-check-redis scripts/check_prereqs.sh

check_ffmpeg_dummy
run_short_go_tests
