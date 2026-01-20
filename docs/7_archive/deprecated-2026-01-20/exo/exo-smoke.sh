#!/usr/bin/env bash
set -euo pipefail

API_URL="${API_URL:-https://api.fluxibri.lan}"
MODEL="${MODEL:-llama-3.2-1b}"
TIMEOUT="${TIMEOUT:-60}"
RETRIES="${RETRIES:-10}"
SLEEP="${SLEEP:-6}"
INSECURE="${INSECURE:-0}"
if [ "${INSECURE}" = "1" ]; then
  CURL_OPTS=(--fail --show-error --silent --insecure --max-time "${TIMEOUT}" -H "Content-Type: application/json")
else
  CURL_OPTS=(--fail --show-error --silent --max-time "${TIMEOUT}" -H "Content-Type: application/json")
fi

json() {
  jq -r . 2>/dev/null || cat
}

echo "[exo-smoke] Target: ${API_URL} (model: ${MODEL})"

# 1) List models
echo "[exo-smoke] Listing models..."
if ! curl "${API_URL}/v1/models" "${CURL_OPTS[@]}" | json; then
  echo "[exo-smoke] WARN: /v1/models request failed. Check URL/DNS/ingress." >&2
fi

# 2) Simple chat completion
REQ=$(cat <<'JSON'
{
  "model": "__MODEL__",
  "messages": [
    {"role": "system", "content": "You are a concise, helpful assistant."},
    {"role": "user", "content": "Say hello and state your model name in one short sentence."}
  ],
  "temperature": 0.2,
  "max_tokens": 64
}
JSON
)
REQ=${REQ/__MODEL__/${MODEL}}

echo "[exo-smoke] Chat completion (with retry ${RETRIES}x/${SLEEP}s)..."
ok=false
for i in $(seq 1 "${RETRIES}"); do
  RESP=$(curl -w "\nHTTP:%{http_code}\n" -X POST "${API_URL}/v1/chat/completions" "${CURL_OPTS[@]}" -d "${REQ}" || true)
  CODE=$(printf "%s" "${RESP}" | awk -FHTTP: 'NF>1{print $2}' | tr -d '\n\r ')
  BODY=$(printf "%s" "${RESP}" | sed '/^HTTP:/d')

  if [ "${CODE}" = "200" ]; then
    printf "%s\n" "${BODY}" | json
    ok=true
    break
  else
    echo "[exo-smoke] Attempt ${i}/${RETRIES} → HTTP ${CODE:-?}. Waiting ${SLEEP}s..."
    sleep "${SLEEP}"
  fi
done

if [ "${ok}" != true ]; then
  echo "[exo-smoke] ERROR: Chat completion did not succeed after retries." >&2
  echo "[exo-smoke] Last response:" >&2
  printf "%s\n" "${BODY}" >&2
  exit 1
fi

echo "[exo-smoke] Success."
