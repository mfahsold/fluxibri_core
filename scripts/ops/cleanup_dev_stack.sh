#!/usr/bin/env bash
# cleanup_dev_stack.sh - stop leftover dev servers if running
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

SERVICES=(orchestrator retriever worker_small worker_big context_builder energy_manager)
for srv in "${SERVICES[@]}"; do
  pkill -f "./cmd/${srv}" 2>/dev/null || true
done

if [[ -f /tmp/redis_pidfile.pid ]]; then
  pid=$(cat /tmp/redis_pidfile.pid)
  if ps -p "$pid" >/dev/null 2>&1; then
    kill "$pid" 2>/dev/null || true
  fi
  rm -f /tmp/redis_pidfile.pid
fi
