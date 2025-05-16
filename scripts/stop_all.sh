#!/usr/bin/env bash
# Stoppt den kompletten LLM-Stack inkl. Kinderprozesse   ©2025
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

stamp() { printf '[%(%F %T)T] %s\n' -1 "$*"; }

stop_tree () {                 # säubert Prozess-Gruppe:contentReference[oaicite:9]{index=9}
  local pid=$1
  [[ -z $pid ]] && return
  if kill -0 "$pid" 2>/dev/null; then
    stamp "• beende PGID $pid"
    kill -TERM -- "-$pid" 2>/dev/null || true  # ganze Gruppe
    sleep 2
    kill -KILL -- "-$pid" 2>/dev/null || true
  fi
}

echo
stamp "── Stoppe lokalen LLM-Stack ──"

for pf in "$ROOT"/.pids/*.pid; do
  [[ -e $pf ]] || continue
  stop_tree "$(cat "$pf")"
  rm -f "$pf"
done

stamp "✔︎ Stack gestoppt & PID-Dateien entfernt"
