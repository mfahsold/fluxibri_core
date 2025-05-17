#!/usr/bin/env bash
# --------------------------------------------------------------------
# smoke_stack.sh – *Thin* but **insight-rich** End-to-End sanity test
# --------------------------------------------------------------------
#  expects an already running stack  (→ run_all.sh)
#  usage:  ./scripts/smoke_stack.sh [--timeout 60] [--pipeline 180] \
#                                   [--no-colour] [--skip-big]
#
#  exit-code: 0 = green board   1 = ≥1 red tile
# --------------------------------------------------------------------
# v2.2.1 (2025-05-17)  – fix “ctx: unbound variable” + minor tweaks
# --------------------------------------------------------------------

set -euo pipefail

ROOT="$(cd -- "$(dirname "$0")/.." && pwd)"
LOG_DIR="$ROOT/logs"; mkdir -p "$LOG_DIR"
LOG="$LOG_DIR/smoke.log"; : >"$LOG"

############################  CLI Flags  ################################
TIMEOUT=40          # max wait for single async op
PIPELINE_TOUT=120   # ctx➝small➝big may need more time
NO_COLOUR=0
SKIP_BIG=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --timeout)   TIMEOUT=$2;   shift 2;;
    --pipeline)  PIPELINE_TOUT=$2; shift 2;;
    --no-colour) NO_COLOUR=1;  shift;;
    --skip-big)  SKIP_BIG=1;   shift;;
    *) echo "Unknown arg: $1" >&2; exit 2;;
  esac
done

############################  Colours  ##################################
if ((NO_COLOUR)); then BOLD=""; DIM=""; GRN=""; RED=""; YLW=""; NC="";
else
  BOLD=$'\e[1m'; DIM=$'\e[2m'; GRN=$'\e[32m'; RED=$'\e[31m'; YLW=$'\e[33m'; NC=$'\e[0m';
fi

ts(){ date '+%F %T'; }
log(){ printf '%s[%s]%s %s\n' "$DIM" "$(ts)" "$NC" "$*" | tee -a "$LOG"; }
pass(){ printf '%b✔%b %-26s %8s\n' "$GRN" "$NC" "$1" "$2"; }
fail(){ printf '%b✖%b %-26s %8s\n' "$RED" "$NC" "$1" "$2"; FAILED=1; }

FAILED=0
log "${BOLD}Smoke-test $(ts) – TIMEOUT=${TIMEOUT}s  PIPELINE=${PIPELINE_TOUT}s${NC}"

############################  Helpers  ##################################
ms(){ date +%s%3N; }                       # epoch millis
timeit(){ local t0=$(ms); "$@" >/dev/null 2>&1; printf '%dms' $(( $(ms)-t0 )); }
await_key(){                               # $1 redis-key  $2 seconds
  for ((i=0;i<$2;i++)); do
    [[ -n $(redis-cli --raw GET "$1" 2>/dev/null) ]] && return 0
    sleep 1
  done; return 1
}

###################### 1) Infrastructure health #########################
d=$(timeit redis-cli PING);                               [[ $? == 0 ]] && pass "Redis" "$d"            || fail "Redis" "$d"
d=$(timeit curl -sf http://127.0.0.1:8002/v1/models);     [[ $? == 0 ]] && pass "Φ-3 REST" "$d"        || fail "Φ-3 REST" "$d"
d=$(timeit curl -sf http://127.0.0.1:8001/v1/models);     [[ $? == 0 ]] && pass "Mistral REST" "$d"    || fail "Mistral REST" "$d"

###################### 2) Worker ready flags ############################
for flag in ctx small big; do
  if [[ "$flag" == "big" && $SKIP_BIG -eq 1 ]]; then continue; fi
  key="llm:worker_${flag}:ready"
  d=$(timeit redis-cli GET "$key")
  if [[ -n $(redis-cli --raw GET "$key" 2>/dev/null) ]]; then
    pass "${flag^}-worker flag" "$d"
  else
    fail "${flag^}-worker flag" "$d"
  fi
done

###################### 3) Prometheus endpoints ##########################
for port in 9200 9201; do
  if [[ $port == 9201 && $SKIP_BIG -eq 1 ]]; then continue; fi
  d=$(timeit curl -sI "http://127.0.0.1:$port/metrics")
  [[ $? == 0 ]] && pass "Metrics :$port" "$d" || fail "Metrics :$port" "$d"
done

###################### 4) Quick 2+2 arithmetic ##########################
jid="smk$RANDOM"
redis-cli -x publish llm:jobs_small <<<"{\"id\":\"$jid\",\"prompt\":\"2+2=\"}" >/dev/null
if await_key "llm:answers:$jid" "$TIMEOUT"; then
  ans=$(redis-cli --raw GETDEL "llm:answers:$jid")
  grep -q '"content":[[:space:]]*"4"' <<<"$ans" \
       && pass "E2E arith (small)" "≤${TIMEOUT}s" \
       || fail "E2E arith (small)" "wrong"
else
  fail "E2E arith (small)" ">${TIMEOUT}s"
fi

###################### 5) ctx ➝ small ➝ big pipeline ####################
jid="smk$RANDOM"; prompt="Smoke-prompt $RANDOM"
redis-cli -x publish llm:jobs_ctx <<<"{\"id\":\"$jid\",\"prompt\":\"$prompt\"}" >/dev/null
if await_key "llm:answers:$jid" "$PIPELINE_TOUT"; then
  pass "Ctx→Big pipeline" "≤${PIPELINE_TOUT}s"
else
  fail "Ctx→Big pipeline" ">${PIPELINE_TOUT}s"
fi

######################## 6) Summary / exit ##############################
if ((FAILED)); then
  log "${RED}Some checks FAILED – inspect → $LOG${NC}"
  printf '%s\n' "${RED}❌ Board not green${NC}"
  exit 1
else
  log "${GRN}ALL TESTS PASS – stack looks healthy 🎉${NC}"
  printf '%s\n' "${GRN}✅ All good${NC}"
  exit 0
fi
