#!/usr/bin/env bash
# stop_all.sh – Shutdown & Cleanup für LLM-Local-Stack
# ©2025  v1.5  (portable macOS/Linux; ln-Lock & Port-Kill fallback)
set -euo pipefail

QUIET=0; TIMEOUT=5
while [[ $# -gt 0 ]]; do
  case $1 in -q) QUIET=1 ;; *) TIMEOUT=$1 ;; esac; shift; done
say(){ ((QUIET)) || echo "$*"; }

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_DIR="$ROOT/.pids"
[[ -d $PID_DIR ]] || { say "[stop_all] nothing to do"; exit 0; }

grace(){ kill -TERM "$1" 2>/dev/null || true; }
force(){ kill -KILL "$1" 2>/dev/null || true; }

# ── 1) PIDs terminieren ─────────────────────────────────────────
for pidf in "$PID_DIR"/*.pid; do
  [[ -s $pidf ]] || continue
  pid=$(<"$pidf");  say "[stop_all] TERM $pid ($(basename "$pidf"))"
  grace "$pid"
done

# ── 2) warten bis alles weg ist ─────────────────────────────────
end=$((SECONDS + TIMEOUT))
while pgrep -f "$ROOT" >/dev/null 2>&1 && ((SECONDS < end)); do sleep .2; done

# ── 3) Rest killen (falls nötig) ────────────────────────────────
if pgrep -f "$ROOT" >/dev/null 2>&1; then
  say "[stop_all] KILL remaining worker processes"
  pkill -KILL -f "$ROOT" || true
fi

# ── 4) Ports (9200/9201) freigeben ──────────────────────────────
for port in 9200 9201; do
  if lsof -ti tcp:"$port" >/dev/null 2>&1; then
    say "[stop_all] force-free port $port"
    lsof -ti tcp:"$port" | xargs -r kill -9 2>/dev/null  # BSD-/macOS-Variante :contentReference[oaicite:5]{index=5}
  fi
done

# ── 5) Lock entfernen (flock oder ln-Symlink) ───────────────────
rm -f "$PID_DIR"/*.pid
[[ -e "$PID_DIR/run_all.lock" ]] && rm -f "$PID_DIR/run_all.lock"

say "[stop_all] ✔ done"
