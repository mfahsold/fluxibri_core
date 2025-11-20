#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# ComfyUI Quick Test Script  
# ==============================================================================
# Purpose: Simple test for ComfyUI deployment and GPU sharing
# ==============================================================================

echo "🎨 ComfyUI Quick Test"
echo "===================="
echo ""

# Check pod status
echo "1. Checking ComfyUI pod status..."
kubectl get pods -n kubeai-system -l app=comfyui

echo ""
echo "2. Waiting for ComfyUI to be ready (max 2 minutes)..."
kubectl wait --for=condition=ready pod -l app=comfyui -n kubeai-system --timeout=120s || {
    echo "❌ ComfyUI pod not ready within 2 minutes"
    echo ""
    echo "Checking pod details:"
    kubectl describe pod -l app=comfyui -n kubeai-system | tail -30
    exit 1
}

echo "✅ ComfyUI is ready!"
echo ""

# Port forward
echo "3. Setting up port-forward to ComfyUI (http://localhost:8188)..."
kubectl port-forward -n kubeai-system svc/comfyui 8188:8188 &
PF_PID=$!

# Wait for port-forward
sleep 3

echo ""
echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║              🎨 ComfyUI Ready for Testing!                   ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo ""
echo "📊 Access ComfyUI:"
echo "   Browser: http://localhost:8188"
echo ""
echo "🧪 Quick Test:"
echo "   1. Open browser to http://localhost:8188"
echo "   2. Load default workflow"
echo "   3. Click 'Queue Prompt'"
echo "   4. Watch image generation!"
echo ""
echo "🔧 GPU Sharing:"
echo "   - ComfyUI runs on CPU (control plane)"
echo "   - Uses GPU dynamically when needed"
echo "   - Shares GPU with LLM models (qwen2-5-14b, etc.)"
echo ""
echo "Press Ctrl+C to stop port-forward when done testing"
echo ""

# Keep port-forward alive
wait $PF_PID
