#!/usr/bin/env bash
# env_check.sh - verify local tooling and run a minimal test suite
set -euo pipefail
cd "$(dirname "$0")/.."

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

echo "## gcc"
if ! command -v gcc >/dev/null 2>&1; then
  echo "❌ gcc missing" >&2
  exit 1
fi

gcc --version | head -n1

echo "## pkg-config"
if ! command -v pkg-config >/dev/null 2>&1; then
  echo "❌ pkg-config missing" >&2
  exit 1
fi

pkg-config --version

echo "## ffmpeg-dummy"
if ./testbin/ffmpeg-dummy >/dev/null 2>&1; then
  echo "dummy ok"
else
  echo "❌ ffmpeg-dummy missing or broken" >&2
  exit 1
fi

echo "## Go test suite"
go test ./pkg/simpleworker ./cmd/worker_big ./pkg/orchestrator ./pkg/memvid
