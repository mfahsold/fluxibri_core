#!/usr/bin/env bash
# Kill a random worker_small or worker_big process.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

pids=()
while read -r pid; do
  pids+=("$pid")
done < <(pgrep -f worker_small || true)
while read -r pid; do
  pids+=("$pid")
done < <(pgrep -f worker_big || true)

if [[ ${#pids[@]} -eq 0 ]]; then
  flux_log_warn "no worker process found"
  exit 0
fi
victim=${pids[RANDOM % ${#pids[@]}]}
kill -9 "$victim"
flux_log_success "killed worker $victim"
