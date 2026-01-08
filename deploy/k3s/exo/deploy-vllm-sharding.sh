#!/bin/bash
# Quick deployment script for vLLM distributed sharding (Phase 2b redesigned)
# Execute this to go from Phase 2a to Phase 2b multi-node inference
# Estimated time: 15 minutes (+ 30-60 minutes for model loading)

set -e

NAMESPACE="exo-system"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     vLLM Distributed Inference Deployment (Phase 2b)           ║"
echo "║     Tensor Parallel + Pipeline Parallel Sharding               ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Step 1: Prerequisites check
echo "[1/6] Checking prerequisites..."
kubectl cluster-info > /dev/null 2>&1 || { echo "ERROR: kubectl not accessible"; exit 1; }
helm version > /dev/null 2>&1 || { echo "ERROR: helm not installed"; exit 1; }
echo "✓ Prerequisites OK"
echo ""

# Step 2: NFS provisioner setup
echo "[2/6] Setting up NFS provisioner..."
cd "$SCRIPT_DIR"
bash nfs-provisioner-setup.sh > /tmp/nfs-setup.log 2>&1
echo "✓ NFS provisioner deployed"
echo "  Storage class: nfs-exo"
echo "  PVC: exo-models-cache (500Gi, RWX)"
echo ""

# Step 3: HuggingFace token secret
echo "[3/6] Creating HuggingFace token secret..."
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

# Step 4: Deploy vLLM manifests
echo "[4/6] Deploying vLLM StatefulSet..."
kubectl apply -f vllm-ray-config.yaml \
  -f vllm-statefulset.yaml \
  -f vllm-services.yaml > /tmp/vllm-deploy.log 2>&1
echo "✓ Manifests deployed"
echo ""

# Step 5: Wait for pods to be ready
echo "[5/6] Waiting for pods to start (this may take 5-10 minutes)..."
echo "  Monitoring: exo-vllm-0 through exo-vllm-5"
echo ""

READY_COUNT=0
MAX_WAIT=600  # 10 minutes
ELAPSED=0

while [ $READY_COUNT -lt 6 ] && [ $ELAPSED -lt $MAX_WAIT ]; do
  READY_COUNT=$(kubectl get pods -n $NAMESPACE -l app=exo-vllm \
    -o jsonpath='{.items[?(@.status.conditions[?(@.type=="Ready")].status=="True")].metadata.name}' \
    | wc -w)
  
  if [ $READY_COUNT -lt 6 ]; then
    printf "\r  Ready: %d/6 pods (elapsed: %d seconds)" $READY_COUNT $ELAPSED
    sleep 5
    ELAPSED=$((ELAPSED + 5))
  fi
done
echo ""

if [ $READY_COUNT -eq 6 ]; then
  echo "✓ All 6 vLLM pods ready"
else
  echo "⚠ Timeout waiting for all pods. Check logs with:"
  echo "  kubectl logs -f -l app=exo-vllm -n $NAMESPACE"
  echo ""
fi
echo ""

# Step 6: Verify API
echo "[6/6] Verifying API endpoint..."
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
echo "  Replicas: 6 pods (1 per worker node)"
echo "  Tensor Parallel (TP): 4 (per node GPU count)"
echo "  Pipeline Parallel (PP): 6 (number of nodes)"
echo "  Model: meta-llama/Llama-2-70b-chat-hf"
echo ""
echo "Cluster Status:"
kubectl get pods -n $NAMESPACE -l app=exo-vllm --no-headers | wc -l | xargs echo "  Running pods:"
kubectl get pvc -n $NAMESPACE exo-models-cache -o jsonpath='{.status.phase}' | xargs echo "  Storage status:"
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
