#!/usr/bin/env bash
# ──────────────────────────────────────────────────────────────
# scripts/stop_all.sh  –  souveräner Shutdown für LLM-Local-Stack
# * TERM ▸ wartet ▸ ggf. KILL   * Port-Freigabe 9200/9201
# * -q   = silent   * optional Argument = Timeout-Sekunden
#
# ©2025  v1.4  (port cleanup + präzisere pkill Filter)
# ──────────────────────────────────────────────────────────────
set -euo pipefail

QUIET=0; TIMEOUT=5
while [[ $# -gt 0 ]]; do
  case $1 in
    -q) QUIET=1 ;;
    *)  TIMEOUT=$1 ;;
  esac; shift
done
say(){ ((QUIET)) || echo "$*"; }

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_DIR="$ROOT/.pids"
[[ -d $PID_DIR ]] || { say "[stop_all] nothing to do"; exit 0; }

grace(){ kill -TERM "$1" 2>/dev/null || true; }
force(){ kill -KILL "$1" 2>/dev/null || true; }

# ── 1) PIDs terminieren ──────────────────────────────────────
for pidf in "$PID_DIR"/*.pid; do
  [[ -s $pidf ]] || continue
  pid=$(<"$pidf")
  say "[stop_all] TERM $pid ($(basename "$pidf"))"
  grace "$pid"
done

# ── 2) auf sauberes Beenden warten ───────────────────────────
end=$((SECONDS + TIMEOUT))
while pgrep -f "$ROOT" >/dev/null 2>&1 && ((SECONDS < end)); do sleep .2; done

# ── 3) Rest-Prozesse hart killen (falls nötig) ───────────────
if pgrep -f "$ROOT" >/dev/null 2>&1; then
  say "[stop_all] KILL remaining worker processes"
  pkill -KILL -f "$ROOT" || true
fi

# ── 4) Ports 9200 / 9201 freigeben – könnten hängen bleiben ─
for port in 9200 9201; do
  if lsof -t -i :"$port" >/dev/null 2>&1; then
    say "[stop_all] force-free port $port"
    fuser -k "${port}"/tcp 2>/dev/null || true
  fi
done

# ── 5) Aufräumen ─────────────────────────────────────────────
rm -f "$PID_DIR"/*.pid "$PID_DIR"/run_all.lock
say "[stop_all] ✔ done"
