#!/usr/bin/env bash
# Quick health check for n8n workflow after import

echo "🔍 Checking n8n Smart Router workflow health..."
echo ""

# Check 1: n8n reachable
echo -n "1. n8n UI reachable... "
if curl -s -f http://n8n.192.168.1.12.nip.io > /dev/null 2>&1; then
    echo "✅ OK"
else
    echo "❌ FAILED"
    exit 1
fi

# Check 2: KubeAI service
echo -n "2. KubeAI service... "
if kubectl get svc -n kubeai-system kubeai > /dev/null 2>&1; then
    echo "✅ OK"
else
    echo "❌ FAILED"
    exit 1
fi

# Check 3: Required models
echo "3. Model availability:"
kubectl get models -n kubeai-system -o custom-columns=NAME:.metadata.name,READY:.status.replicas.ready,TOTAL:.status.replicas.all 2>/dev/null | grep -E "qwen2-5-(7b|coder-7b|14b)"

echo ""
echo "✅ Health check complete!"
echo ""
echo "Next steps:"
echo "1. Import workflow in n8n UI"
echo "2. Run: ./scripts/test_n8n_workflow_quick.sh all"
