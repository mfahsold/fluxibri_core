#!/usr/bin/env bash
# run_all.sh – bootstrap the *LLM-local* stack  ©2025 – v1.4
# -----------------------------------------------------------
# Redis ▸ Model-Server ▸ Worker ▸ Orchestrator
# • Idempotent          (flock   – nur eine Instanz)
# • Robust gegen OOM-Kills (PID sofort gesichert)
# • Farben: true-colour   (DEBUG=1 zeigt set -x)

set -euo pipefail
export PYTHONUNBUFFERED=1
shopt -s lastpipe                      # «… | read var»

#####################################################################
## 0) Verzeichnisse + Lock
#####################################################################
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_DIR="$ROOT/.pids";   mkdir -p "$PID_DIR"
LOG_DIR="$ROOT/logs";    mkdir -p "$LOG_DIR"

LOCK_FILE="$PID_DIR/run_all.lock"
exec 9>"$LOCK_FILE"
flock -n 9 || { echo "[run_all] ‼ already running"; exit 0; }

#####################################################################
## 1) Farben + Mini-Logger
#####################################################################
BOLD=$'\e[1m'; DIM=$'\e[2m'; GRN=$'\e[32m'; YLW=$'\e[33m'; RED=$'\e[31m'; NC=$'\e[0m'
log(){ printf '%s[%(%F %T)T]%s %s\n' "$DIM" -1 "$NC" "$*"; }

#####################################################################
## 2) Settings → ENV (reines Python – kein jq nötig)
#####################################################################
read_cfg(){ python - <<'PY'
from orchestrator.settings import CFG
data = {
    "M_HOST": CFG.models["mistral"].get("host", "127.0.0.1"),
    "M_PORT": CFG.models["mistral"]["port"],
    "P_PORT": CFG.models["phi3"]["port"],
    "T_CTX":  CFG.ctx_timeout,
    "T_SML":  CFG.small_timeout,
    "T_BIG":  max(CFG.big_timeout, 480),   # +Puffer
}
for k, v in data.items():
    v = str(v).replace('"', r'\"')
    print(f'export {k}="{v}"')
PY
}
eval "$(read_cfg)" || { log "${RED}settings import failed${NC}"; exit 1; }

#####################################################################
## 3) Flags, Helper & Trap
#####################################################################
SKIP_BIG=${SKIP_BIG:-0}
NO_MODELS=0; [[ ${1:-} == "--no-models" ]] && NO_MODELS=1

is_up()   { nc -z "$1" "$2" 2>/dev/null; }
await_up(){ local h=$1 p=$2 t=$3; while ((t--)); do is_up "$h" "$p" && return 0; sleep .5; done; return 1; }

declare -A PIDS=(
  [redis]=$PID_DIR/redis.pid  [phi3]=$PID_DIR/phi3.pid    [mistral]=$PID_DIR/mistral.pid
  [ctx]=$PID_DIR/worker_ctx.pid [ws]=$PID_DIR/worker_small.pid [wb]=$PID_DIR/worker_big.pid
  [orch]=$PID_DIR/orchestrator.pid [logs]=$PID_DIR/stream_logs.pid
)

cleanup(){ "$ROOT/scripts/stop_all.sh" -q || true; }
trap cleanup INT TERM EXIT

#####################################################################
## 4) RAM-Check – Warnung bei < 6.5 GB frei
#####################################################################
free_mem=$(awk '/MemAvailable:/ {print $2}' /proc/meminfo)
(( free_mem < 6500000 )) && log "${YLW}⚠️  < 6.5 GB RAM – OOM-Kill möglich${NC}"

#####################################################################
## 5) Redis
#####################################################################
log "🚀 Redis"
if ! is_up 127.0.0.1 6379; then
  redis-server "$ROOT/redis.conf" \
      --daemonize yes --pidfile "${PIDS[redis]}" \
      --logfile "$LOG_DIR/redis.log" --save "" --appendonly no
fi
await_up 127.0.0.1 6379 40 || { log "${RED}❌ Redis failed${NC}"; exit 1; }
log "${GRN}✅ Redis ready${NC}"

#####################################################################
## 6) Modell-Server (Phi-3 / Mistral)
#####################################################################
start_model(){       # $1 name $2 port $3 script $4 pidf $5 wait
  local name=$1 port=$2 script=$3 pidf=$4 wait=$5
  ((NO_MODELS)) && { log "⏩ skip models (--no-models)"; return; }
  log "🚀 $name"

  if ! is_up 127.0.0.1 "$port"; then
      bash "$script" &>>"$LOG_DIR/${name// /}.log" &
      echo $! >"$pidf"            # PID sofort sichern
  else
      lsof -t -i :"$port" | head -n1 >"$pidf"
  fi

  await_up 127.0.0.1 "$port" "$wait" \
      || { log "${RED}❌ $name bind failed${NC}"; rm -f "$pidf"; exit 1; }
  log "${GRN}✅ $name on :$port${NC}"
}

start_model "Phi-3 Mini" "$P_PORT" "$ROOT/scripts/start_phi3_server.sh" "${PIDS[phi3]}" 60
if (( !SKIP_BIG )); then
  start_model "Mistral-7B" "$M_PORT" "$ROOT/scripts/start_mistral_server.sh" "${PIDS[mistral]}" 180
else
  log "ℹ️  Big-LLM skipped (SKIP_BIG=$SKIP_BIG)"
fi

#####################################################################
## 7) Worker-Prozesse
#####################################################################
start_worker(){      # $1 module $2 pidf $3 ready_flag $4 tout $5 prom_base
  local mod=$1 pidf=$2 flag=$3 tout=$4 prom=$5
  log "🚀 $mod"
  PROM_PORT_BASE=$prom PYTHONPATH="$ROOT" \
      nohup python -u -m "$mod" &>>"$LOG_DIR/${mod//./_}.log" &
  echo $! >"$pidf"                               # sofort

  while ! redis-cli GET "$flag" &>/dev/null && ((tout--)); do sleep .5; done
  redis-cli GET "$flag" &>/dev/null || { log "${RED}❌ $mod not ready${NC}"; exit 1; }
  log "${GRN}✅ $mod ready${NC}"
}

start_worker worker.context_builder.worker "${PIDS[ctx]}"  llm:worker_ctx:ready   $T_CTX 9190
start_worker worker.small_llm.worker       "${PIDS[ws]}"  llm:worker_small:ready $T_SML 9200
if (( !SKIP_BIG )); then
  start_worker worker.big_llm.worker       "${PIDS[wb]}"  llm:worker_big:ready   $T_BIG 9201
fi

#####################################################################
## 8) Orchestrator + Log-Streamer
#####################################################################
log "🚀 orchestrator"
PYTHONPATH="$ROOT" nohup python -u -m orchestrator.main --headless \
        &>>"$LOG_DIR/orch.log" & echo $! >"${PIDS[orch]}"

log "🚀 log-streamer"
nohup "$ROOT/scripts/stream_logs.sh" -r 10 \
        &>>"$LOG_DIR/stream.log" & echo $! >"${PIDS[logs]}"

log "${BOLD}${GRN}🎉 Stack ready${NC} – Ctrl-C to stop.  Logs → $LOG_DIR"
wait                                    # hält Vordergrund offen
