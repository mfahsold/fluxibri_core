#!/usr/bin/env bash
# smoke_stack.sh – Insight-rich Thin E2E-Test
# v2.3  (timeit-Fix, await_key-Verbesserung)

set -euo pipefail
ROOT="$(cd -- "$(dirname "$0")/.." && pwd)"
LOG_DIR="$ROOT/logs"; mkdir -p "$LOG_DIR"
LOG="$LOG_DIR/smoke.log"; : >"$LOG"

############ CLI Flags ############
TIMEOUT=60; PIPELINE_TOUT=600; NO_COLOUR=0; SKIP_BIG=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --timeout)   TIMEOUT=$2;   shift 2;;
    --pipeline)  PIPELINE_TOUT=$2; shift 2;;
    --no-colour) NO_COLOUR=1;  shift;;
    --skip-big)  SKIP_BIG=1;   shift;;
    *) echo "Unknown arg: $1" >&2; exit 2;;
  esac
done

############ Farben ###############
if ((NO_COLOUR)); then BOLD=""; DIM=""; GRN=""; RED=""; YLW=""; NC="";
else
  BOLD=$'\e[1m'; DIM=$'\e[2m'; GRN=$'\e[32m'; RED=$'\e[31m'; YLW=$'\e[33m'; NC=$'\e[0m';
fi
ts(){ date '+%F %T'; }
log(){ printf '%s[%s]%s %s\n' "$DIM" "$(ts)" "$NC" "$*" | tee -a "$LOG"; }
pass(){ printf '%b✔%b %-26s %8s\n' "$GRN" "$NC" "$1" "$2"; }
fail(){ printf '%b✖%b %-26s %8s\n' "$RED" "$NC" "$1" "$2"; FAILED=1; }

log "${BOLD}Smoke-test $(ts) – TIMEOUT=${TIMEOUT}s  PIPELINE=${PIPELINE_TOUT}s${NC}"

############ Helpers ##############
ms(){ date +%s%3N; }
timeit(){ local t0; t0=$(ms); "$@" >/dev/null 2>&1; printf '%dms' $(( $(ms)-t0 )); }
await_key(){                  # $1 key  $2 seconds
  for ((i=0;i<$2;i++)); do
    v=$(redis-cli --raw GET "$1" 2>/dev/null || true)
    [[ -n $v ]] && { AGE=$i; return 0; }
    sleep 1
  done; return 1
}

FAILED=0

############ 1) Infrastruktur #####
d=$(timeit redis-cli PING);                       [[ $? == 0 ]] && pass "Redis" "$d"          || fail "Redis" "$d"
d=$(timeit curl -sf http://127.0.0.1:8002/v1/models); [[ $? == 0 ]] && pass "Φ-3 REST" "$d"  || fail "Φ-3 REST" "$d"
d=$(timeit curl -sf http://127.0.0.1:8001/v1/models); [[ $? == 0 ]] && pass "Mistral REST" "$d" || fail "Mistral REST" "$d"

############ 2) Worker-Flags ######
for flag in ctx small big; do
  [[ $flag == big && $SKIP_BIG == 1 ]] && continue
  key="llm:worker_${flag}:ready"
  d=$(timeit redis-cli GET "$key")
  [[ -n $(redis-cli --raw GET "$key" 2>/dev/null) ]] \
      && pass "${flag^}-worker flag" "$d" \
      || fail "${flag^}-worker flag" "$d"
done

############ 3) Prometheus ########
for port in 9200 9201; do
  [[ $port == 9201 && $SKIP_BIG == 1 ]] && continue
  d=$(timeit curl -sI "http://127.0.0.1:$port/metrics")
  [[ $? == 0 ]] && pass "Metrics :$port" "$d" || fail "Metrics :$port" "$d"
done

############ 4) 2+2-Rechnung ######
jid="smk$RANDOM"
redis-cli -x publish llm:jobs_small <<<"{\"id\":\"$jid\",\"prompt\":\"2+2=\"}" >/dev/null
if await_key "llm:answers:$jid" "$TIMEOUT"; then
  ans=$(redis-cli --raw GETDEL "llm:answers:$jid")
  grep -q '"content":[[:space:]]*"4"' <<<"$ans" \
      && pass "E2E arith (small)" "≤${AGE}s" \
      || fail "E2E arith (small)" "wrong"
else
  fail "E2E arith (small)" ">${TIMEOUT}s"
fi

############ 5) Voll-Pipeline ######
jid="smk$RANDOM"; prompt="Smoke-prompt $RANDOM"
redis-cli -x publish llm:jobs_ctx <<<"{\"id\":\"$jid\",\"prompt\":\"$prompt\"}" >/dev/null
if await_key "llm:answers:$jid" "$PIPELINE_TOUT"; then
  pass "Ctx→Big pipeline" "≤${AGE}s"
else
  fail "Ctx→Big pipeline" ">${PIPELINE_TOUT}s"
fi

############ 6) Summary ###########
if ((FAILED)); then
  log "${RED}Some checks FAILED – inspect → $LOG${NC}"
  printf '%s\n' "${RED}❌ Board not green${NC}"
  exit 1
else
  log "${GRN}ALL TESTS PASS – stack looks healthy 🎉${NC}"
  printf '%s\n' "${GRN}✅ All good${NC}"
  exit 0
fi
