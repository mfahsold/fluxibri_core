#!/bin/bash
# ComfyUI On-Demand Startup Script
# Purpose: Scale ComfyUI from 0→1, wait for Ready, open port-forward
# Usage: ./scripts/cluster/comfyui_start.sh

set -euo pipefail

NAMESPACE="kubeai-system"
DEPLOYMENT="comfyui"
PORT="8188"

echo "🚀 Starting ComfyUI on-demand..."

# Check if already running
CURRENT_REPLICAS=$(kubectl get deployment $DEPLOYMENT -n $NAMESPACE -o jsonpath='{.spec.replicas}' 2>/dev/null || echo "0")
if [ "$CURRENT_REPLICAS" -ge 1 ]; then
  echo "✅ ComfyUI already running ($CURRENT_REPLICAS replicas)"
else
  echo "📈 Scaling ComfyUI 0→1..."
  kubectl scale deployment $DEPLOYMENT -n $NAMESPACE --replicas=1
  
  echo "⏳ Waiting for ComfyUI pod Ready (max 3 min)..."
  if kubectl wait --for=condition=available deployment/$DEPLOYMENT -n $NAMESPACE --timeout=180s; then
    echo "✅ ComfyUI pod Ready"
  else
    echo "⚠️  Timeout waiting for Ready - check pod status:"
    kubectl get pods -n $NAMESPACE -l app=comfyui
    kubectl logs -n $NAMESPACE -l app=comfyui --tail=20
    exit 1
  fi
fi

echo ""
echo "🌐 Starting port-forward to localhost:$PORT..."
echo "   Open: http://localhost:$PORT"
echo ""
echo "Press Ctrl+C to stop port-forward (ComfyUI keeps running)"
echo "To stop ComfyUI: kubectl scale deployment $DEPLOYMENT -n $NAMESPACE --replicas=0"
echo ""

# Kill existing port-forward
pkill -f "port-forward.*$DEPLOYMENT" 2>/dev/null || true
sleep 1

# Start port-forward (blocks until Ctrl+C)
kubectl port-forward -n $NAMESPACE svc/$DEPLOYMENT $PORT:$PORT
