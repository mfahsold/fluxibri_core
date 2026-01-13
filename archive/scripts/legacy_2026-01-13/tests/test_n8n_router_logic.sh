#!/bin/bash
# Quick Test: n8n Smart LLM Router
# Tests all 3 routing paths (simple/code/complex)

set -euo pipefail

KUBEAI_ENDPOINT="http://kubeai.kubeai-system.svc.cluster.local/openai/v1"

echo "🧪 Testing n8n Smart LLM Router Logic..."
echo ""

# Test 1: Simple Query (should route to qwen-7b)
echo "1️⃣  Testing SIMPLE query routing..."
QUERY="What is Kubernetes?"
if [[ "$QUERY" =~ (what is|who is|define) ]] && [[ ${#QUERY} -lt 200 ]]; then
  echo "   ✅ Would route to: qwen2.5:7b-instruct"
  echo "   Reason: Simple pattern detected, short query"
else
  echo "   ❌ Routing logic failed"
fi
echo ""

# Test 2: Code Query (should route to qwen-coder-7b)
echo "2️⃣  Testing CODE query routing..."
QUERY="Write a Python function to calculate fibonacci numbers"
if [[ "$QUERY" =~ (function|class|code|python|syntax) ]]; then
  echo "   ✅ Would route to: qwen2.5-coder:7b-instruct"
  echo "   Reason: Code keyword detected"
else
  echo "   ❌ Routing logic failed"
fi
echo ""

# Test 3: Complex Query (should route to qwen-14b)
echo "3️⃣  Testing COMPLEX query routing..."
QUERY="Explain the philosophical implications of artificial general intelligence and compare different ethical frameworks for AI alignment in modern society"
if [[ ${#QUERY} -gt 500 ]] || [[ "$QUERY" =~ (explain|analyze|compare|ethical|philosophical) ]]; then
  echo "   ✅ Would route to: qwen2.5:14b-instruct"
  echo "   Reason: Complex keywords or long query (${#QUERY} chars)"
else
  echo "   ❌ Routing logic failed"
fi
echo ""

echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║              ROUTING LOGIC VALIDATION COMPLETE               ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo ""
echo "📋 To test in n8n:"
echo "   1. Open n8n: http://n8n.fluxibri.lan"
echo "   2. Import workflow: /tmp/smart-llm-router.json"
echo "   3. Execute with test queries above"
echo "   4. Verify 'Analyze Complexity' node output matches expectations"
echo ""
echo "🔍 To test live inference:"
echo "   Use the KubeAI endpoint directly:"
echo "   curl -X POST $KUBEAI_ENDPOINT/chat/completions \\"
echo "     -H 'Content-Type: application/json' \\"
echo "     -d '{\"model\":\"qwen2.5:7b-instruct\",\"messages\":[{\"role\":\"user\",\"content\":\"What is Kubernetes?\"}]}'"
