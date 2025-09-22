#!/usr/bin/env bash
# Minimal curl-based checks for the Fluxibri API bridge.
# Requires the API server to be running on $API_PORT (default 8100).
# For chat calls to succeed, an orchestrator must be reachable via ORCHESTRATOR_ADDR.
set -euo pipefail

PORT="${API_PORT:-8100}"
BASE="http://localhost:${PORT}"

echo "▶ GET /v1/models"
curl -sS "${BASE}/v1/models" | jq . >/dev/null || {
  echo "models endpoint failed" >&2; exit 1;
}

echo "▶ GET /v1/audio/status"
curl -sS "${BASE}/v1/audio/status" | jq . >/dev/null || {
  echo "audio status failed" >&2; exit 1;
}

echo "▶ POST /v1/chat/completions (non-stream)"
if ! curl -sS "${BASE}/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"Hello"}]}' | jq -e '.choices[0].message.content' >/dev/null; then
  echo "chat non-stream likely failed (orchestrator not reachable?)" >&2
fi

echo "▶ POST /v1/chat/completions (stream)"
curl -sN "${BASE}/v1/chat/completions" \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"Hello"}],"stream":true}' \
  | head -n 3 || true

echo "Done."

