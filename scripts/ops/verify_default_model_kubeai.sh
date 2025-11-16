#!/usr/bin/env bash
set -euo pipefail

# Verify the current DEFAULT_MODEL configured in Open WebUI via KubeAI
# Usage:
#   MODEL=qwen2-5-3b-instruct ./scripts/ops/verify_default_model_kubeai.sh --stream
#   TIMEOUT=300 ./scripts/ops/verify_default_model_kubeai.sh

NAMESPACE=${K8S_NS:-kubeai-system}
STREAM_MODE=false
TIMEOUT=${TIMEOUT:-120}
MODEL=${MODEL:-qwen2-5-3b-instruct}

usage() {
  cat <<EOF
Usage: $0 [--stream] [-t seconds]
  --stream  enable streaming (SSE/chunked) mode
  -t TIMEOUT  set maximum timeout for non-streaming request (default: ${TIMEOUT}s)
  MODEL=...  override model name (default: ${MODEL})
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --stream) STREAM_MODE=true; shift ;;
    -t|--timeout) TIMEOUT="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown arg: $1"; usage; exit 2 ;;
  esac
done

POD=$(kubectl get pods -n "$NAMESPACE" -l app=open-webui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [ -z "$POD" ]; then
  echo "Open WebUI pod not found in namespace $NAMESPACE; cannot run test." >&2
  exit 1
fi

echo "Using Open WebUI pod: $POD" ; echo

PROMPT='Write a short 1-paragraph summary about the importance of distributed inference using small models.'

PAYLOAD_FILE="/tmp/verify_model_payload_$$.json"
if [ "$STREAM_MODE" = true ]; then
  cat > "$PAYLOAD_FILE" <<JSON
  {
    "model":"${MODEL}",
    "messages":[{"role":"user","content":"${PROMPT}"}],
    "stream": true
  }
JSON

  kubectl cp "$PAYLOAD_FILE" "${NAMESPACE}/${POD}:/tmp/verify_model_payload.json" >/dev/null 2>&1 || true
  rm -f "$PAYLOAD_FILE"

  echo "Streaming test for model ${MODEL} (timeout ${TIMEOUT}s):"
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -c "curl -s -N -X POST -H 'Content-Type: application/json' -d @/tmp/verify_model_payload.json http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions" | awk '/^data: /{print; count++} END{print "\n[Streaming events seen:", (count+0), "]"}'
  echo "Streaming test complete."; exit 0
else
  cat > "$PAYLOAD_FILE" <<JSON
  {
    "model":"${MODEL}",
    "messages":[{"role":"user","content":"${PROMPT}"}],
    "stream": false
  }
JSON

  kubectl cp "$PAYLOAD_FILE" "${NAMESPACE}/${POD}:/tmp/verify_model_payload.json" >/dev/null 2>&1 || true
  rm -f "$PAYLOAD_FILE"

  echo "Blocking test for model ${MODEL} (timeout ${TIMEOUT}s):"
  RESPONSE=$(kubectl exec -n "$NAMESPACE" "$POD" -- curl -m "$TIMEOUT" -s -X POST -H 'Content-Type: application/json' -d @/tmp/verify_model_payload.json http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions || true)
  if [ -z "$RESPONSE" ]; then
    echo "No response from KubeAI (empty) — request timed out or failed." >&2
    exit 2
  fi
  echo "Received response (truncated):"; echo "$RESPONSE" | head -c 1000; echo "\n..." ;

  echo "$RESPONSE" | python3 - <<'PY'
import sys, json
try:
    data=json.load(sys.stdin)
except Exception as e:
    print('Invalid JSON:', e); sys.exit(2)
if 'choices' not in data or not data['choices']:
    print('Invalid completion response format: missing choices'); sys.exit(2)
print('✅ Default model responded (non-streaming) - choices:', len(data['choices']))
sys.exit(0)
PY

fi
