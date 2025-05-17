#!/usr/bin/env bash
# stop_all.sh – graceful shutdown for LLM-local  ©2025 – v1.2
# Usage: stop_all.sh [-q] [timeout]
#   -q        quiet
#   timeout   Sekunden bis SIGKILL (default 5)

set -euo pipefail
QUIET=0; TIMEOUT=5
while [[ $# -gt 0 ]]; do
  case $1 in -q) QUIET=1;; *) TIMEOUT=$1;; esac; shift
done
say(){ ((QUIET)) || echo "$*"; }

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_DIR="$ROOT/.pids"; [[ -d $PID_DIR ]] || { say "[stop_all] nothing to do"; exit 0; }

grace(){ kill -TERM "$1" 2>/dev/null || true; }
force(){ kill -KILL "$1" 2>/dev/null || true; }

for pidf in "$PID_DIR"/*.pid; do
  [[ -s $pidf ]] || continue
  pid=$(<"$pidf")
  say "[stop_all] TERM $pid ($(basename "$pidf"))"; grace "$pid"
done

for ((i=TIMEOUT*10;i--;)); do pkill -0 -f "$ROOT" 2>/dev/null || break; sleep .1; done
pkill -KILL -f "$ROOT" 2>/dev/null || true   # last resort

rm -f "$PID_DIR"/*.pid "$PID_DIR/run_all.lock"
say "[stop_all] ✔ done"
