#!/usr/bin/env bash
# dev_check.sh - run a lightweight sanity check for developers
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/lib/env_check_common.sh"

cd "$(flux_repo_root)"

cleanup() {
  docker rm -f dev-check-redis >/dev/null 2>&1 || true
}
trap cleanup EXIT

flux_log_info "Redis container"
docker rm -f dev-check-redis >/dev/null 2>&1 || true
docker run -d --name dev-check-redis -p 6379:6379 redis/redis-stack-server:latest >/dev/null
sleep 3
if ! docker ps --format '{{.Names}}' | grep -q dev-check-redis; then
  flux_die "redis container failed to start"
fi

flux_log_info "gcc"
flux_require_command gcc
gcc --version | head -n1

flux_log_info "pkg-config"
flux_require_command pkg-config
pkg-config --version

flux_log_info "ffmpeg dummy"
if ./testbin/ffmpeg-dummy >/dev/null 2>&1; then
  flux_log_success "dummy ok"
else
  flux_die "ffmpeg-dummy missing or broken"
fi

flux_log_info "Go tests"
GO_BIN=${GO_BINARY:-go}
flux_require_command "$GO_BIN"
"$GO_BIN" test ./...
