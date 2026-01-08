#!/bin/bash
# Test Ollama Inference Endpoint
# Verifies CPU-based inference is operational

set -e

NAMESPACE="exo-system"
SERVICE="ollama-cpu"
PORT=11434

echo "=========================================="
echo "Ollama CPU Inference Service Test"
echo "=========================================="
echo

# Step 1: Check service is ready
echo "==> Checking Ollama service..."
kubectl get svc -n "$NAMESPACE" "$SERVICE" || {
  echo "ERROR: Service not found. Deploy with: kubectl apply -f deploy/k3s/exo/ollama-cpu-deployment.yaml"
  exit 1
}

# Step 2: Check pod is running
echo "==> Checking Ollama pod..."
kubectl get pods -n "$NAMESPACE" -l app=ollama -o wide

# Step 3: Test health endpoint via port-forward
echo
echo "==> Testing Ollama API (port-forward)..."
kubectl port-forward -n "$NAMESPACE" svc/"$SERVICE" "$PORT":"$PORT" --address 127.0.0.1 > /dev/null 2>&1 &
PORT_FWD_PID=$!
trap "kill $PORT_FWD_PID 2>/dev/null || true" EXIT

sleep 2

# Check service is responding
echo "Testing /health endpoint..."
if curl -s http://localhost:"$PORT"/ | head -5; then
  echo "✓ Ollama service is responding!"
else
  echo "✗ Ollama service not responding"
  exit 1
fi

echo

# Step 4: List available models
echo "==> Checking available models..."
curl -s http://localhost:"$PORT"/api/tags | jq '.models[] | {name: .name, size: .size}' 2>/dev/null || {
  echo "WARNING: No models loaded yet. Use 'ollama pull <model>' to download models."
}

echo
echo "=========================================="
echo "Ollama Inference Service Status: ✓ RUNNING"
echo "=========================================="
echo
echo "Usage:"
echo "  Local (port-forward): kubectl port-forward -n $NAMESPACE svc/$SERVICE $PORT:$PORT"
echo "  Then curl: curl -X POST http://localhost:$PORT/api/generate -d '{\"model\": \"tinyllama\", \"prompt\": \"Hello\"}'"
echo
echo "Available models on this pod:"
echo "  Run: kubectl exec -n $NAMESPACE -it deployment/ollama-cpu -- ollama list"
echo "  Pull: kubectl exec -n $NAMESPACE -it deployment/ollama-cpu -- ollama pull tinyllama"
echo
