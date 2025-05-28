#!/usr/bin/env bash
# query.sh – schickt einen Prompt an den laufenden Orchestrator
#            oder publiziert direkt in Redis (falls kein Orchestrator läuft).

set -euo pipefail
[[ ${DEBUG:-0} == 1 ]] && set -x

PROMPT="${*:-Hallo 🤖}"           # Alles nach dem Skriptnamen ist der Prompt
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Settings laden (nur einmal, für Channel-Namen)
read_cfg() { python - <<'PY'
from orchestrator.settings import CFG
import json, sys
print(json.dumps({
    "job_small": CFG.job_channel_small or CFG.job_channel,
    "ans_pref":  CFG.answer_prefix
}))
PY
}
CFG_JSON=$(read_cfg)
CH_SMALL=$(jq -r '.job_small' <<<"$CFG_JSON")
ANS_PREF=$(jq -r '.ans_pref'  <<<"$CFG_JSON")

# 1) Versuchen, einen laufenden Orchestrator zu finden
ORCH_PID=$(pgrep -f "orchestrator/main.py" || true)
if [[ -n $ORCH_PID ]]; then
  # Prompt direkt an dessen stdin schreiben
  printf "%s\n" "$PROMPT" >"/proc/$ORCH_PID/fd/0"
  echo "→ Prompt an laufenden Orchestrator (PID $ORCH_PID) gesendet."
  exit 0
fi

# 2) Kein Orchestrator?  Fallback via Redis-Publish
JOB_ID=$(python - <<'PY'
import uuid; print(uuid.uuid4())
PY
)

PAYLOAD=$(python - "$JOB_ID" "$PROMPT" <<'PY'
import json, sys
print(json.dumps({"id": sys.argv[1], "prompt": sys.argv[2]}))
PY
)

redis-cli -x publish "$CH_SMALL" <<<"$PAYLOAD" >/dev/null
echo "→ Job  $JOB_ID  veröffentlicht ($CH_SMALL)"

KEY="$ANS_PREF$JOB_ID"; printf "⏳ "
until ANSWER="$(redis-cli --raw getdel "$KEY")" && [[ -n $ANSWER ]]; do
  sleep 0.3; printf "."
done
CONTENT=$(jq -r '.content' <<<"$ANSWER")

echo -e "\n🎉  Antwort:\n$CONTENT"
[[ $CONTENT == "❌"* ]] && exit 1 || exit 0
