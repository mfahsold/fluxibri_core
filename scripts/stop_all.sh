#!/usr/bin/env bash
# stop_all.sh – terminates the whole LLM-local stack  ©2025
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_DIR="$ROOT/.pids"
[[ -d $PID_DIR ]] || exit 0

grace() { kill -TERM "$1" 2>/dev/null || true; }
force() { kill -KILL "$1" 2>/dev/null || true; }

for pidf in "$PID_DIR"/*.pid; do
  [[ -f $pidf ]] || continue
  pid=$(cat "$pidf") || continue
  [[ -z $pid ]] && continue
  echo "[stop_all] TERM $pid ($pidf)"
  grace "$pid"
done

# 3 s grace-period
sleep 3
for pidf in "$PID_DIR"/*.pid; do
  [[ -f $pidf ]] || continue
  pid=$(cat "$pidf") || continue
  kill -0 "$pid" 2>/dev/null && { echo "[stop_all] KILL $pid"; force "$pid"; }
  rm -f "$pidf"
done
echo "[stop_all] done"
