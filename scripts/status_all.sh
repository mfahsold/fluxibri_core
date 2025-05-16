#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG="$ROOT/logs"
printf "[%s] ── Stack-Status ──\n" "$(date '+%F %T')"

show_pid () {
  local pf=$1 desc=$2
  if [[ -f $ROOT/$pf ]]; then
    local pid; pid=$(cat "$ROOT/$pf")
    if kill -0 "$pid" 2>/dev/null; then
      echo "  ✅ $desc (PID $pid)"
      return
    fi
  fi
  echo "  ❌ $desc nicht aktiv"
}

show_pid .pid_redis        "Redis-Server"
show_pid .pid_mistral      "Mistral-7B"
show_pid .pid_phi3         "Phi-3-mini"
show_pid .pid_worker_small "Worker-small"
show_pid .pid_worker_big   "Worker-big"

printf "\nKurzer Health-Ping …\n"
python -m orchestrator.health
echo
