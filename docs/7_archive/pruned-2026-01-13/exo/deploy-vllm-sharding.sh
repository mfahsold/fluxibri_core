#!/bin/bash
# Quick deployment script for vLLM distributed sharding (Phase 2b redesigned)
# Execute this to go from Phase 2a to Phase 2b multi-architecture inference
# Estimated time: 15 minutes (+ 30-60 minutes for model loading)
# Multi-arch support: AMD64 (ROCm), ARM64 (Jetson CUDA, T14s CPU-only)

set -e

NAMESPACE="exo-system"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     vLLM Distributed Inference Deployment (Phase 2b)           ║"
echo "║     Multi-Architecture: amd64/arm64                            ║"
echo "║     Local-Path Storage (Per-Pod PVCs)                          ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Step 1: Prerequisites check
echo "[1/6] Checking prerequisites..."
kubectl cluster-info > /dev/null 2>&1 || { echo "ERROR: kubectl not accessible"; exit 1; }
echo "✓ Prerequisites OK"
echo ""

# Step 2: Build multi-arch vLLM images (optional - skip if already in registry)
echo "[2/6] Checking for vLLM images in registry..."
REGISTRY="192.168.1.12:5000"
if ! curl -sf "http://${REGISTRY}/v2/fluxibri/vllm/tags/list" > /dev/null 2>&1; then
  echo "! vLLM images not found in registry"
  read -p "Build multi-arch vLLM now? (y/n) " -n 1 -r
  echo
  if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "Building AMD64 (ROCm), ARM64 (Jetson), ARM64 CPU-only (T14s)..."
    bash "$SCRIPT_DIR/build-vllm-multiarch.sh" || { echo "Build failed"; exit 1; }
  else
    echo "Skipping build. Images must be available in registry."
    exit 1
  fi
else
  echo "✓ vLLM images found in registry"
fi
echo ""

# Step 3: Storage setup (local-path)
echo "[3/6] Setting up storage..."
cd "$SCRIPT_DIR"
bash nfs-provisioner-setup.sh > /tmp/storage-setup.log 2>&1
echo "✓ Local-path storage configured"
echo "  Storage class: local-path (K3s built-in)"
echo "  Per-pod PVC: 100Gi"
echo ""

# Step 4: HuggingFace token secret
echo "[4/6] Creating HuggingFace token secret..."
if [ -z "$HF_TOKEN" ]; then
  echo "  ⚠ HF_TOKEN not set. If deploying Llama models, set:"
  echo "    export HF_TOKEN='hf_xxxxx...'"
  echo "    Then run this script again"
  read -p "  Continue without token? (models won't load) [y/N]: " -n 1 -r
  echo
  [[ $REPLY =~ ^[Yy]$ ]] || exit 1
else
  kubectl create secret generic huggingface-token \
    --from-literal=token="$HF_TOKEN" \
    -n $NAMESPACE \
    --dry-run=client -o yaml | kubectl apply -f - > /dev/null 2>&1
  echo "✓ HF_TOKEN secret created"
fi
echo ""

# Step 5: Deploy vLLM manifests
echo "[5/6] Deploying vLLM StatefulSet..."
kubectl apply -f vllm-ray-config.yaml \
  -f vllm-statefulset.yaml \
  -f vllm-services.yaml > /tmp/vllm-deploy.log 2>&1
echo "✓ Manifests deployed"
echo ""

# Step 6: Wait for pods to be ready
echo "[6/6] Waiting for pods to start (this may take 5-10 minutes)..."
echo "  Monitoring: exo-vllm-0 through exo-vllm-2 (3 GPU nodes)"
echo ""

READY_COUNT=0
MAX_WAIT=600  # 10 minutes
ELAPSED=0

while [ $READY_COUNT -lt 3 ] && [ $ELAPSED -lt $MAX_WAIT ]; do
  READY_COUNT=$(kubectl get pods -n $NAMESPACE -l app=exo-vllm \
    -o jsonpath='{.items[?(@.status.conditions[?(@.type=="Ready")].status=="True")].metadata.name}' \
    | wc -w)
  
  if [ $READY_COUNT -lt 3 ]; then
    printf "\r  Ready: %d/3 pods (elapsed: %d seconds)" $READY_COUNT $ELAPSED
    sleep 5
    ELAPSED=$((ELAPSED + 5))
  fi
done
echo ""

if [ $READY_COUNT -eq 3 ]; then
  echo "✓ All 3 vLLM pods ready"
else
  echo "⚠ Timeout waiting for all pods. Check logs with:"
  echo "  kubectl logs -f -l app=exo-vllm -n $NAMESPACE"
  echo "  Or use hardware monitoring:"
  echo "  bash scripts/ops/node-hardware-monitor.sh pod-logs exo-vllm-0 exo-system"
  echo ""
fi
echo ""

# Step 7: Verify API
echo "[7/7] Verifying API endpoint..."
kubectl run exo-health-check \
  --image=curlimages/curl \
  --restart=Never \
  -n $NAMESPACE \
  --image-pull-policy=IfNotPresent \
  --override-type=merge \
  --overrides='{"spec":{"activeDeadlineSeconds":30}}' \
  -- curl -s http://exo-vllm-0.exo-vllm-api.exo-system.svc:8000/health 2>/dev/null && \
  kubectl wait --for=condition=Ready pod/exo-health-check -n $NAMESPACE --timeout=30s 2>/dev/null || true

if kubectl get pod exo-health-check -n $NAMESPACE &>/dev/null; then
  HEALTH=$(kubectl logs exo-health-check -n $NAMESPACE 2>/dev/null | grep -o '"status":"ready"' || echo "")
  if [ -n "$HEALTH" ]; then
    echo "✓ API is healthy and responding"
  else
    echo "⚠ API responded but model might still be loading"
    echo "  Check logs: kubectl logs -f exo-vllm-0 -n $NAMESPACE | grep -i 'loaded\|ready'"
  fi
  kubectl delete pod exo-health-check -n $NAMESPACE --ignore-not-found 2>/dev/null || true
fi
echo ""

# Summary
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                   DEPLOYMENT COMPLETE                         ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""
echo "vLLM Configuration:"
echo "  Replicas: 3 pods (1 per GPU node)"
echo "  Architecture Support: amd64 (ROCm), arm64 (Jetson CUDA, T14s CPU)"
echo "  Storage: local-path (100Gi per pod)"
echo "  GPU Distribution:"
echo "    - exo-vllm-0 → fluxibriserver (AMD RDNA)"
echo "    - exo-vllm-1 → codeaijetson-desktop (NVIDIA Jetson)"
echo "    - exo-vllm-2 → codeai-thinkpad-t14s-gen-6 (Qualcomm Adreno CPU)"
echo "  Model: meta-llama/Llama-2-7b-chat-hf (single GPU per pod)"
echo "  Tensor Parallel (TP): 1 (single GPU)"
echo "  Pipeline Parallel (PP): 1 (no distributed inference)"
echo ""
echo "Cluster Status:"
kubectl get pods -n $NAMESPACE -l app=exo-vllm --no-headers | wc -l | xargs echo "  Running pods:"
kubectl get pvc -n $NAMESPACE --no-headers | wc -l | xargs echo "  PVCs created:"
echo ""
echo "Next Steps:"
echo "  1. Monitor model loading:"
echo "     kubectl logs -f exo-vllm-0 -n $NAMESPACE | grep -i 'loaded\|ready'"
echo ""
echo "  2. Test inference:"
echo "     kubectl run exo-test --image=curlimages/curl --restart=Never -n $NAMESPACE -it -- \\"
echo "       curl -X POST http://exo-vllm-frontend.exo-system.svc:8000/v1/chat/completions \\"
echo "         -H 'Content-Type: application/json' \\"
echo "         -d '{\"model\":\"meta-llama/Llama-2-70b-chat-hf\",\"messages\":[{\"role\":\"user\",\"content\":\"Hello\"}]}'"
echo ""
echo "  3. View Ray cluster dashboard:"
echo "     kubectl port-forward pod/exo-vllm-0 -n $NAMESPACE 8265:8265"
echo "     # Then open: http://localhost:8265"
echo ""
echo "  4. For detailed troubleshooting, see:"
echo "     docs/2_how-to/exo/vLLM_Distributed_Sharding_Deployment.md"
echo ""
