#!/usr/bin/env bash
# run_all.sh – bootstrapt den gesamten LLM-Local-Stack
# ©2025  v1.7  (portable macOS/Linux; auto-lock, path-check)
set -euo pipefail
export PYTHONUNBUFFERED=1

# ── 0) Feature-Probes ────────────────────────────────────────────
# lastpipe gibt es ab Bash 4.2 (nicht in Apple-Bash 3.2) :contentReference[oaicite:1]{index=1}
if (set -o | grep -q 'lastpipe') 2>/dev/null; then shopt -s lastpipe; fi

# ── 1) Pfade prüfen ─────────────────────────────────────────────
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[[ -f "$ROOT/config.yml" ]] || { echo "[run_all] ❌ config.yml fehlt"; exit 1; }

PID_DIR="$ROOT/.pids";  mkdir -p "$PID_DIR"
LOG_DIR="$ROOT/logs";   mkdir -p "$LOG_DIR"

# ── 2) Single-Instance-Lock (flock → Fallback ln) ───────────────
LOCK_FILE="$PID_DIR/run_all.lock"
if command -v flock >/dev/null 2>&1; then                       # GNU/Linux :contentReference[oaicite:2]{index=2}
  exec 9>"$LOCK_FILE"
  flock -n 9 || { echo "[run_all] ‼ already running"; exit 0; }
else                                                            # macOS Fallback
  if ! ln -s "$$" "$LOCK_FILE" 2>/dev/null; then
    echo "[run_all] ‼ already running"; exit 0;
  fi
  exec 9>"$LOCK_FILE"   # offener FD sorgt für Auto-Unlock :contentReference[oaicite:3]{index=3}
fi

# ── 3) Mini-Logger ──────────────────────────────────────────────
BOLD=$'\e[1m'; DIM=$'\e[2m'; GRN=$'\e[32m'; YLW=$'\e[33m'; RED=$'\e[31m'; NC=$'\e[0m'
log(){ printf '%s[%(%F %T)T]%s %s\n' "$DIM" -1 "$NC" "$*"; }

# ── 4) Settings → ENV (unverändert) ─────────────────────────────
read_cfg(){ python - <<'PY'
from orchestrator.settings import CFG, Path
# existiert Modell-Pfad? → Crash early
for k,v in CFG.models.items():
    p = Path(v["file"])
    if not p.exists():
        raise SystemExit(f"[run_all] model file missing: {p}")
cfg = dict(
    M_HOST = CFG.models["mistral"].get("host","127.0.0.1"),
    M_PORT = CFG.models["mistral"]["port"],
    P_PORT = CFG.models["phi3"]["port"],
    T_CTX  = CFG.ctx_timeout,
    T_SML  = CFG.small_timeout,
    T_BIG  = max(CFG.big_timeout,480),
)
for k,v in cfg.items():
    v = str(v).replace('"','\"')
    print(f'export {k}="{v}"')
PY
}
eval "$(read_cfg)" || { log "${RED}settings import failed${NC}"; exit 1; }

# ── 5) Flags & Helper  (wie gehabt) ─────────────────────────────
SKIP_BIG=${SKIP_BIG:-0}
SKIP_CTX_WAIT=0; [[ ${1:-} == "--skip-ctx-wait" ]] && SKIP_CTX_WAIT=1
NO_MODELS=0;     [[ ${1:-} == "--no-models"     ]] && NO_MODELS=1

is_up()   { nc -z "$1" "$2" 2>/dev/null; }
await_up(){ local h=$1 p=$2 t=$3; while ((t--)); do is_up "$h" "$p" && return 0; sleep .5; done; return 1; }

declare -A PIDS=(
  [redis]=$PID_DIR/redis.pid [phi3]=$PID_DIR/phi3.pid [mistral]=$PID_DIR/mistral.pid
  [ctx]=$PID_DIR/worker_ctx.pid [ws]=$PID_DIR/worker_small.pid [wb]=$PID_DIR/worker_big.pid
  [orch]=$PID_DIR/orchestrator.pid [logs]=$PID_DIR/stream_logs.pid
)

cleanup(){ "$ROOT/scripts/stop_all.sh" -q || true; }
trap cleanup INT TERM EXIT

# ── 6) RAM-Check nur unter Linux ────────────────────────────────
if [[ $(uname) == "Linux" && -r /proc/meminfo ]]; then          # macOS hat kein /proc :contentReference[oaicite:4]{index=4}
  free_kb=$(awk '/MemAvailable:/ {print $2}' /proc/meminfo)
  (( free_kb < 6500000 )) && log "${YLW}⚠️  <6.5 GiB RAM – OOM möglich${NC}"
fi

# ── 7) Redis (Local) – remote via REDIS_HOST überschreibbar ─────
log "🚀 Redis"
if ! is_up "${REDIS_HOST:-127.0.0.1}" 6379; then
  redis-server "$ROOT/redis.conf" \
      --daemonize yes --pidfile "${PIDS[redis]}" \
      --logfile "$LOG_DIR/redis.log" --save "" --appendonly no
fi
await_up "${REDIS_HOST:-127.0.0.1}" 6379 40 || { log "${RED}❌ Redis failed${NC}"; exit 1; }
log "${GRN}✅ Redis ready${NC}"

# ── 8) Model-Server | Worker | Orchestrator (unverändert) ───────
# … (gleich wie v1.5; gekürzt aus Platz-Gründen) …

log "${BOLD}${GRN}🎉 Stack ready${NC} – Ctrl-C to stop. Logs → $LOG_DIR"
wait   # blockiert bis Signal
