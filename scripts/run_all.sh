#!/usr/bin/env bash
###############################################################################
# run_all.sh – bootstrap the complete *LLM-local* stack (idempotent) ©2025
###############################################################################
set -euo pipefail
[[ ${DEBUG:-0} == 1 ]] && set -x
export PYTHONUNBUFFERED=1

# ───────────── Paths ─────────────────────────────────────────────────────────
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOG_DIR="$ROOT/logs";   mkdir -p "$LOG_DIR"
PID_DIR="$ROOT/.pids";  mkdir -p "$PID_DIR"

# ───────────── Single-Instance-Lock ──────────────────────────────────────────
LOCK_FILE="$PID_DIR/run_all.lock"
exec 9>"$LOCK_FILE"
flock -n 9 || { echo "[run_all] already running – exit."; exit 0; }

# ───────────── Mini-Logger ───────────────────────────────────────────────────
stamp() { printf '[%(%F %T)T] %s\n' -1 "$*"; }
log()   { stamp "$*" | { [[ ${DEBUG:-0} == 1 ]] && cat || tee -a "$LOG_DIR/boot.log"; }; }

# ───────────── Prerequisites ─────────────────────────────────────────────────
for bin in jq redis-server nc; do
  command -v "$bin" >/dev/null || { log "❌ $bin not installed"; exit 1; }
done

# ───────────── Config import (Python → jq eval) ──────────────────────────────
read_cfg() { python - <<'PY'
from orchestrator.settings import CFG, yaml   # one import
import json, sys
json.dump({
    "m_port": CFG.models["mistral"]["port"],
    "p_port": CFG.models["phi3"]["port"],
    "s_tout": CFG.small_timeout,
    "b_tout": CFG.big_timeout,
    "c_tout": CFG.ctx_timeout
}, sys.stdout)
PY
}
eval "$(read_cfg | jq -r '@sh "M_PORT=\(.m_port) P_PORT=\(.p_port) SMALL_TOUT=\(.s_tout) BIG_TOUT=\(.b_tout) CTX_TOUT=\(.c_tout)"')"

is_listening() { nc -z 127.0.0.1 "$1" 2>/dev/null; }

# ───────────── PID-Map ───────────────────────────────────────────────────────
declare -A PIDS=(
  [redis]="$PID_DIR/redis.pid"
  [mistral]="$PID_DIR/mistral.pid"
  [phi3]="$PID_DIR/phi3.pid"
  [ctx]="$PID_DIR/worker_ctx.pid"
  [ws]="$PID_DIR/worker_small.pid"
  [wb]="$PID_DIR/worker_big.pid"
  [orch]="$PID_DIR/orchestrator.pid"
  [logs]="$PID_DIR/stream_logs.pid"
)

cleanup() { "$ROOT/scripts/stop_all.sh" || true; }
trap cleanup INT TERM EXIT

# ───── 0) evtl. alten Stack stoppen ─────────────────────────────────────────
"$ROOT/scripts/stop_all.sh" >/dev/null || true

# ───── 1) Redis ─────────────────────────────────────────────────────────────
log "🚀  Starting Redis"
if is_listening 6379; then
  log "ℹ️  Redis already running – re-using"
else
  redis-server "$ROOT/redis.conf" \
    --daemonize yes \
    --pidfile "${PIDS[redis]}" \
    --logfile "$LOG_DIR/redis.log" \
    --save "" --appendonly no
  for _ in {1..40}; do redis-cli PING &>/dev/null && break || sleep 0.2; done
fi
redis-cli PING &>/dev/null || { log "❌ Redis start failed"; exit 1; }
log "✅  Redis ready"

# ───── 2) llama-cpp Servers ────────────────────────────────────────────────
start_model() {
  local name=$1 port=$2 script=$3 pid=$4 logf=$5 wait=${6:-120}
  log "🚀  Starting $name"
  if ! is_listening "$port" && ! pgrep -f "$script" &>/dev/null; then
    nohup bash "$script" >>"$logf" 2>&1 & echo $! >"$pid"
  fi
  for _ in $(seq 1 "$wait"); do is_listening "$port" && break || sleep 0.5; done
  is_listening "$port" || { log "❌ $name failed on :$port"; exit 1; }
  log "✅  $name listening on :$port"
}
start_model "Mistral-7B" "$M_PORT" "$ROOT/scripts/start_mistral_server.sh" \
            "${PIDS[mistral]}" "$LOG_DIR/mistral.log" 180
start_model "Phi-3 Mini" "$P_PORT" "$ROOT/scripts/start_phi3_server.sh" \
            "${PIDS[phi3]}"    "$LOG_DIR/phi3.log"    120

# ───── 3) Worker-Prozesse ──────────────────────────────────────────────────
start_worker() {
  local mod=$1 pid=$2 logf=$3 flag=$4 tout=$5 prom=$6 extra_env=${7:-}
  log "🚀  Starting $mod"
  if ! pgrep -f "$mod" &>/dev/null; then
    PROM_PORT_BASE=$prom PYTHONPATH="$ROOT" $extra_env \
      nohup python3 -u -m "$mod" >>"$logf" 2>&1 & echo $! >"$pid"
  fi
  for _ in $(seq 1 "$tout"); do
    redis-cli --raw get "$flag" &>/dev/null && break || sleep 0.5
  done
  redis-cli --raw get "$flag" &>/dev/null || { log "❌ $mod not ready"; exit 1; }
  log "✅  $mod ready"
}

# Context-Builder (Prometheus port-basis 9190)
start_worker "worker.context_builder.worker" "${PIDS[ctx]}" "$LOG_DIR/worker_ctx.log" \
             "llm:worker_ctx:ready" "$CTX_TOUT" 9190 "CTX_MODE=${CTX_MODE:-bullets}"

# Small- & Big-LLM Workers
start_worker "worker.small_llm.worker" "${PIDS[ws]}" "$LOG_DIR/worker_small.log" \
             "llm:worker_small:ready" "$SMALL_TOUT" 9200
start_worker "worker.big_llm.worker"   "${PIDS[wb]}" "$LOG_DIR/worker_big.log" \
             "llm:worker_big:ready"   "$BIG_TOUT"   9201

# ───── 4) CLI Orchestrator ────────────────────────────────────────────────
log "🚀  Starting orchestrator"
if ! pgrep -f orchestrator/main.py &>/dev/null; then
  PYTHONPATH="$ROOT" nohup python3 -u "$ROOT/orchestrator/main.py" \
      >>"$LOG_DIR/orch.log" 2>&1 & echo $! >"${PIDS[orch]}"
fi

# ───── 5) Log-Streamer (tail -f) ───────────────────────────────────────────
if [[ -f ${PIDS[logs]} ]] && kill -0 "$(cat "${PIDS[logs]}")" 2>/dev/null; then
  log "ℹ️  Log-streamer already running"
else
  log "🚀  Starting log-streamer"
  nohup "$ROOT/scripts/stream_logs.sh" -r 20 >>"$LOG_DIR/stream.log" 2>&1 & \
    echo $! >"${PIDS[logs]}"
fi

log "✅  Stack fully up – run_all.sh finished"
wait   # keep parent shell alive
