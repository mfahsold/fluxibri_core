#!/usr/bin/env bash
# Kill a random worker_small or worker_big process
# Usage: chaos_monkey.sh

set -euo pipefail

pids=()
while read -r pid; do
  pids+=("$pid")
done < <(pgrep -f worker_small || true)
while read -r pid; do
  pids+=("$pid")
done < <(pgrep -f worker_big || true)

if [[ ${#pids[@]} -eq 0 ]]; then
  echo "[chaos_monkey] no worker found"
  exit 0
fi
victim=${pids[RANDOM % ${#pids[@]}]}
kill -9 "$victim" && echo "[chaos_monkey] killed worker $victim"

