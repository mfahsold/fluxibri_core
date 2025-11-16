#!/usr/bin/env bash
set -euo pipefail

# verify_raptor_mini_kubeai_stream.sh
# Smoke test to exercise streaming completions via the KubeAI OpenAI-compatible endpoint
# It runs from the open-webui pod so that it hits KubeAI inside the cluster (no external ingress)

NAMESPACE=${K8S_NS:-kubeai-system}
STREAM_MODE=false
TIMEOUT=${TIMEOUT:-600} # default 10m for long responses

usage() {
  cat <<EOF
Usage: $0 [--stream] [-t seconds]
  --stream  enable streaming (SSE/chunked) mode
  -t TIMEOUT  set maximum timeout for non-streaming request (default: ${TIMEOUT}s)
Examples:
  # streaming test (recommended for large outputs)
  $0 --stream

  # non-streaming test with 5 minute timeout
  TIMEOUT=300 $0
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

echo "Using Open WebUI pod: $POD"

# Long prompt for streaming test
PROMPT='Write an 800-word essay about the history of computing and its most important milestones.'

if [ "$STREAM_MODE" = true ]; then
  echo "Running streaming test (timeout $TIMEOUT)"

  # Build payload on host (safe quoting) and copy it into the pod then stream via curl
  PAYLOAD_FILE="/tmp/raptor_stream_payload_$$.json"
  cat > "$PAYLOAD_FILE" <<JSON
  {
    "model":"raptor-mini",
    "messages":[{"role":"user","content":"$PROMPT"}],
    "stream": true
  }
JSON

  # upload to pod
  kubectl cp "$PAYLOAD_FILE" "$NAMESPACE/$POD:/tmp/raptor_stream_payload.json" >/dev/null 2>&1 || true
  rm -f "$PAYLOAD_FILE"

  # Stream the response (SSE or chunked). Use -N --no-buffer to avoid curl buffering.
  echo "Streaming to: http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions"
  kubectl exec -n "$NAMESPACE" "$POD" -- sh -c "curl -s -N -X POST -H 'Content-Type: application/json' -d @/tmp/raptor_stream_payload.json http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions" | awk '/^data: /{print; count++} END{print "\n[Streaming events seen:", (count+0), "]"}'

  echo "Streaming test complete."; exit 0
else
  echo "Running blocking (non-streaming) test with timeout ${TIMEOUT}s"

  PAYLOAD_FILE="/tmp/raptor_block_payload_$$.json"
  cat > "$PAYLOAD_FILE" <<JSON
  {
    "model":"raptor-mini",
    "messages":[{"role":"user","content":"$PROMPT"}],
    "stream": false
  }
JSON

  kubectl cp "$PAYLOAD_FILE" "$NAMESPACE/$POD:/tmp/raptor_block_payload.json" >/dev/null 2>&1 || true
  rm -f "$PAYLOAD_FILE"

  # Use curl with explicit timeout
  RESPONSE=$(kubectl exec -n "$NAMESPACE" "$POD" -- curl -m "$TIMEOUT" -s -X POST -H 'Content-Type: application/json' -d @/tmp/raptor_block_payload.json http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions || true)
  if [ -z "$RESPONSE" ]; then
    echo "No response from KubeAI (empty) — request timed out or failed." >&2
    exit 2
  fi

  echo "Received response (truncated):"
  echo "$RESPONSE" | head -c 1000; echo "\n..."

  # Validate JSON structure
  echo "$RESPONSE" | python3 - <<'PY'
import sys, json
try:
    data=json.load(sys.stdin)
except Exception as e:
    print('Invalid JSON:', e); sys.exit(2)
if 'choices' not in data or not data['choices']:
    print('Invalid completion response format: missing choices'); sys.exit(2)
print('✅ raptor-mini responded (non-streaming) - choices:', len(data['choices']))
sys.exit(0)
PY

fi
