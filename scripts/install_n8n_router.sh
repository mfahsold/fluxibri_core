#!/bin/bash
# n8n Smart LLM Router - Installation Helper
# Usage: ./install_n8n_router.sh

set -euo pipefail

NAMESPACE="kubeai-system"
WORKFLOW_FILE="infra/n8n/workflows/smart-llm-router.json"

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

# 4. Get n8n service URL
N8N_URL=$(kubectl get ingress -n "$NAMESPACE" -o jsonpath='{.items[?(@.metadata.name=="n8n")].spec.rules[0].host}' 2>/dev/null || echo "n8n.fluxibri.internal")

if [ -z "$N8N_URL" ]; then
  N8N_URL="n8n.fluxibri.internal"
fi

echo ""
echo "✅ Installation complete!"
echo ""
echo "📋 Next steps:"
echo "   1. Open n8n: http://$N8N_URL"
echo "   2. Click 'Workflows' → 'Import from File'"
echo "   3. Select file: /tmp/smart-llm-router.json (inside the pod)"
echo "   OR import directly from your local machine:"
echo "      File: $PWD/$WORKFLOW_FILE"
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
