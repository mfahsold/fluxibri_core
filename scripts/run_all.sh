#!/usr/bin/env bash
###############################################################################
# run_all.sh – robust + idempotent   ©2025
###############################################################################
set -euo pipefail
[[ ${DEBUG:-0} == 1 ]] && set -x

export PYTHONUNBUFFERED=1
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG_DIR="$ROOT/logs";  mkdir -p "$LOG_DIR"
PID_DIR="$ROOT/.pids"; mkdir -p "$PID_DIR"

stamp() { printf '[%(%F %T)T] %s\n' -1 "$*"; }
log()   { stamp "$*" | { [[ ${DEBUG:-0} == 1 ]] && cat || tee -a "$LOG_DIR/boot.log" ;} ; }

# ── Settings aus Python lesen ────────────────────────────────────────────────
read_cfg () { python - <<'PY'
from orchestrator.settings import CFG, json
import json, sys
print(json.dumps({
    "m_port": CFG.models["mistral"]["port"],
    "p_port": CFG.models["phi3"]["port"],
    "s_tout": CFG.small_timeout,
    "b_tout": CFG.big_timeout
}))
PY
}
CFG_JSON=$(read_cfg)
M_PORT=$(jq -r '.m_port' <<<"$CFG_JSON")
P_PORT=$(jq -r '.p_port' <<<"$CFG_JSON")
SMALL_TOUT=$(jq -r '.s_tout' <<<"$CFG_JSON")
BIG_TOUT=$(jq -r '.b_tout' <<<"$CFG_JSON")

is_listening() { nc -z 127.0.0.1 "$1" 2>/dev/null; }   # Port-Ping:contentReference[oaicite:7]{index=7}

declare -A PIDS=(
  [redis]="$PID_DIR/redis.pid"
  [mistral]="$PID_DIR/mistral.pid"
  [phi3]="$PID_DIR/phi3.pid"
  [ws]="$PID_DIR/worker_small.pid"
  [wb]="$PID_DIR/worker_big.pid"
  [orch]="$PID_DIR/orchestrator.pid"
)

# ── Cleanup bei Abbruch ──────────────────────────────────────────────────────
cleanup() { "$ROOT/scripts/stop_all.sh"; }
trap cleanup INT TERM

# ── 0) evtl. laufende Instanzen stoppen ─────────────────────────────────────
"$ROOT/scripts/stop_all.sh" >/dev/null || true

# ── 1) Redis starten & warten bis PING OK ────────────────────────────────────
log "🚀  Starte Redis"
redis-server "$ROOT/redis.conf" \
  --daemonize yes --pidfile "${PIDS[redis]}" \
  --logfile "$LOG_DIR/redis.log" --save "" --appendonly no
for i in {1..40}; do redis-cli PING &>/dev/null && break || sleep 0.2; done  #:contentReference[oaicite:8]{index=8}
redis-cli PING &>/dev/null || { log "❌ Redis start failed"; exit 1; }
log "✅  Redis läuft"

# ── 2) Modell-Server starten ────────────────────────────────────────────────
start_model () {
  local name=$1 port=$2 script=$3 pidfile=$4 logfile=$5 wait=${6:-120}
  log "🚀  Starte $name"
  is_listening "$port" || {
    nohup bash "$script" >>"$logfile" 2>&1 &
    echo $! >"$pidfile"
  }
  for _ in $(seq 1 "$wait"); do is_listening "$port" && break || sleep 0.5; done
  is_listening "$port" || { log "❌ $name start failed"; exit 1; }
  log "✅  $name lauscht auf :$port"
}
start_model "Mistral-7B" "$M_PORT" "$ROOT/scripts/start_mistral_server.sh" \
            "${PIDS[mistral]}" "$LOG_DIR/mistral.log" 180
start_model "Phi-3 Mini" "$P_PORT" "$ROOT/scripts/start_phi3_server.sh" \
            "${PIDS[phi3]}" "$LOG_DIR/phi3.log" 120

# ── 3) Worker-Prozesse starten & auf Ready-Flag warten ───────────────────────
start_worker () {
  local mod=$1 pidf=$2 logfile=$3 flag=$4 tout=$5
  log "🚀  Starte $mod"
  PYTHONPATH="$ROOT" nohup python3 -u -m "$mod" >>"$logfile" 2>&1 &
  echo $! >"$pidf"
  for i in $(seq 1 "$tout"); do
    redis-cli --raw get "$flag" &>/dev/null && break || sleep 0.5
  done
  redis-cli --raw get "$flag" &>/dev/null || \
    { log "❌ $mod not ready in $tout s"; exit 1; }
  log "✅  $mod bereit"
}
start_worker "worker.small_llm.worker" "${PIDS[ws]}" "$LOG_DIR/worker_small.log" \
             "llm:worker_small:ready" "$SMALL_TOUT"
start_worker "worker.big_llm.worker"   "${PIDS[wb]}" "$LOG_DIR/worker_big.log" \
             "llm:worker_big:ready"   "$BIG_TOUT"

# ── 4) Orchestrator (CLI-Modus) ──────────────────────────────────────────────
log "🚀  Orchestrator starten"
PYTHONPATH="$ROOT" nohup python3 -u "$ROOT/orchestrator/main.py" \
    >>"$LOG_DIR/orch.log" 2>&1 &
echo $! >"${PIDS[orch]}"
log "✅  Stack steht – run_all.sh fertig"
wait
