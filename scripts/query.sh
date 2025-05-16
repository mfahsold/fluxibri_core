#!/usr/bin/env bash
# query.sh – schickt einen Prompt an den laufenden Orchestrator oder direkt via Redis.
set -euo pipefail
[[ ${DEBUG:-0} == 1 ]] && set -x

PROMPT="${*:-Hallo 🤖}"           # Alles nach dem Skriptnamen ist der Prompt
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Settings einmal einlesen (Channel-Namen):contentReference[oaicite:10]{index=10}
read_cfg () { python - <<'PY'
from orchestrator.settings import CFG, json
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

# Läuft Orchestrator (stdin-Modus)?
if pgrep -f "orchestrator/main.py" &>/dev/null; then
  printf "%s\n" "$PROMPT" | python - "$ROOT" <<'PY'
import sys, subprocess, pathlib; root = pathlib.Path(sys.argv[1])
subprocess.run([sys.executable, str(root/"orchestrator/main.py")], check=True)
PY
  exit $?
fi

# Fallback: Publish direkt in Redis
JOB_ID=$(python - <<'PY'
import uuid, sys; print(uuid.uuid4())
PY
)

PAYLOAD=$(python - "$JOB_ID" "$PROMPT" <<'PY'
import json, sys
print(json.dumps({"id": sys.argv[1], "prompt": sys.argv[2]}))
PY
)

redis-cli -x publish "$CH_SMALL" <<<"$PAYLOAD" >/dev/null
echo "→ Job $JOB_ID veröffentlicht ($CH_SMALL)"

KEY="$ANS_PREF$JOB_ID"; printf "⏳ "
until ANSWER="$(redis-cli --raw getdel "$KEY")" && [[ -n $ANSWER ]]; do
  sleep 0.3; printf "."
done

CONTENT=$(jq -r '.content' <<<"$ANSWER")
echo -e "\n\n🎉  Antwort:\n$CONTENT"
[[ $CONTENT == "❌"* ]] && exit 1 || exit 0    # Exit-Code für CI
