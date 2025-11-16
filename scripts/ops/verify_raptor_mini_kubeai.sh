#!/usr/bin/env bash
set -euo pipefail

# verify_raptor_mini_kubeai.sh
# Simple check that KubeAI returns a valid completion for model `raptor-mini`.

NAMESPACE=${K8S_NS:-kubeai-system}

if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl not found. Please install and configure kubectl."
  exit 1
fi

POD=$(kubectl get pods -n "$NAMESPACE" -l app=open-webui -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [ -z "$POD" ]; then
  echo "Open WebUI pod not found in namespace $NAMESPACE; cannot run test."
  exit 1
fi

echo "Using Open WebUI pod: $POD"

TIMEOUT=${TIMEOUT:-60}
BODY='{"model":"raptor-mini","messages":[{"role":"user","content":"say hello"}]}'

echo "Sending test chat completion request to KubeAI via open-webui pod..."
response=$(kubectl exec -n "$NAMESPACE" "$POD" -- curl -m "$TIMEOUT" -s -X POST http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions -H 'Content-Type: application/json' -d "$BODY" || true)

if [ -z "$response" ]; then
  echo "No response from KubeAI (empty) — request timed out or failed." >&2
  exit 2
fi

# Validate JSON structure and presence of 'choices' and model name
echo "$response" | python3 - <<'PY'
import sys, json
try:
    data = json.load(sys.stdin)
except Exception as e:
    print('Invalid JSON response:', e, file=sys.stderr)
    sys.exit(2)

if 'choices' not in data or not data['choices']:
    print('Invalid completion response format: missing choices', file=sys.stderr)
    sys.exit(2)

model = data.get('model') or data.get('model_name') or None
if model:
    print('Model returned:', model)
else:
    print('Model field missing in response; but choices present. OK')

print('✅ raptor-mini responded via KubeAI: ', data['choices'][0].get('message', {}).get('content', '')[:128].strip())
sys.exit(0)
PY
