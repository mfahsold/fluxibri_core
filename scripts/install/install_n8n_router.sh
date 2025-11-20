#!/bin/bash
# n8n Smart LLM Router - Installation Helper
# Usage: ./install_n8n_router.sh [--auto-import] [--execute] [--input='{"query":"hi"}']

set -euo pipefail

NAMESPACE="kubeai-system"
WORKFLOW_FILE="infra/n8n/workflows/smart-llm-router.json"
AUTO_IMPORT=false
RUN_EXECUTE=false
INPUT_PAYLOAD='{"query":"Explain Fluxibri architecture in two sentences.","model":"llmd-coding"}'

while [[ $# -gt 0 ]]; do
  case "$1" in
    --auto-import)
      AUTO_IMPORT=true
      ;;
    --execute)
      AUTO_IMPORT=true
      RUN_EXECUTE=true
      ;;
    --input=*)
      INPUT_PAYLOAD="${1#*=}"
      ;;
  esac
  shift
done

echo "🚀 Installing n8n Smart LLM Router..."

# 1. Find n8n pod
N8N_POD=$(kubectl get pods -n "$NAMESPACE" -l app=n8n -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")

if [ -z "$N8N_POD" ]; then
  echo "❌ ERROR: n8n pod not found in namespace $NAMESPACE"
  echo "   Run: kubectl get pods -n $NAMESPACE | grep n8n"
  exit 1
fi

echo "✅ Found n8n pod: $N8N_POD"

# 2. Check if workflow file exists
if [ ! -f "$WORKFLOW_FILE" ]; then
  echo "❌ ERROR: Workflow file not found: $WORKFLOW_FILE"
  exit 1
fi

echo "✅ Workflow file found: $WORKFLOW_FILE"

# 3. Copy workflow to n8n pod
echo "📤 Copying workflow to n8n pod..."
kubectl cp "$WORKFLOW_FILE" "$NAMESPACE/$N8N_POD:/tmp/smart-llm-router.json"

if [ $? -eq 0 ]; then
  echo "✅ Workflow copied successfully"
else
  echo "❌ ERROR: Failed to copy workflow"
  exit 1
fi

if [ "$AUTO_IMPORT" = true ]; then
  echo "📥 Importing workflow into the running n8n instance..."
  if kubectl exec -n "$NAMESPACE" "$N8N_POD" -- n8n import:workflow --input /tmp/smart-llm-router.json --separate --overwrite >/tmp/n8n-import.log 2>&1; then
    echo "✅ Workflow imported successfully"
  else
    echo "❌ ERROR: n8n import command reported a failure. Inspect details below." >&2
    cat /tmp/n8n-import.log >&2 || true
    rm -f /tmp/n8n-import.log
    exit 1
  fi
  rm -f /tmp/n8n-import.log
fi

if [ "$RUN_EXECUTE" = true ]; then
  echo "▶️ Executing workflow inside the n8n pod with sample payload..."
  if kubectl exec -n "$NAMESPACE" "$N8N_POD" -- /bin/bash -c "cat <<JSON >/tmp/n8n-input.json
$INPUT_PAYLOAD
JSON
n8n execute --file /tmp/smart-llm-router.json --raw --input=/tmp/n8n-input.json"; then
    echo "✅ Workflow execution finished (see pod logs for streamed output)."
  else
    echo "❌ ERROR: Workflow execution failed. Check the n8n pod logs for stack traces." >&2
  fi
fi

# 4. Get n8n service URL
N8N_URL=$(kubectl get ingress -n "$NAMESPACE" -o jsonpath='{.items[?(@.metadata.name=="n8n")].spec.rules[0].host}' 2>/dev/null || echo "n8n.fluxibri.internal")

if [ -z "$N8N_URL" ]; then
  N8N_URL="n8n.fluxibri.internal"
fi

echo ""
echo "✅ Installation complete!"
echo ""
echo "📋 Next steps:"
echo "   1. Open n8n: https://$N8N_URL"
echo "   2. If you skipped --auto-import, use 'Workflows' → 'Import from File' with $WORKFLOW_FILE"
echo "   3. Use 'Execute Workflow' for manual verification or rerun this script with --execute"
echo ""
echo "🧪 To test the workflow:"
echo "   1. Open the workflow in n8n"
echo "   2. Click 'Execute Workflow'"
echo "   3. Add test data:"
echo "      {\"query\": \"Write a Python function to reverse a string\"}"
echo "   4. Expected routing: complexity=code, model=qwen2.5-coder:7b-instruct"
echo ""
echo "📊 Monitor performance:"
echo "   - KubeAI metrics: kubectl get models -n kubeai-system"
echo "   - Check scaling: kubectl get pods -n kubeai-system | grep qwen"
echo ""
echo "📖 Full documentation: infra/n8n/workflows/README.md"
