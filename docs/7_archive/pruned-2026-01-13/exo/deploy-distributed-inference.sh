#!/bin/bash
# Deploy distributed vLLM inference across heterogeneous GPU/CPU cluster
# Phase 3: Distributed, shared inference with Ray-based sharding

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
NAMESPACE="exo-system"

echo "=========================================="
echo "Fluxibri Distributed Inference Deployment"
echo "=========================================="
echo

# Step 1: Verify cluster health
echo "==> Checking cluster health..."
READY_NODES=$(kubectl get nodes --no-headers | grep -c " Ready " || true)
TOTAL_NODES=$(kubectl get nodes --no-headers | wc -l)
echo "Nodes: ${READY_NODES}/${TOTAL_NODES} Ready"

if [ "$READY_NODES" -lt 3 ]; then
  echo "WARNING: Less than 3 nodes ready. Distributed inference requires multiple nodes."
  read -p "Continue anyway? (y/N) " -n 1 -r
  echo
  if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    exit 1
  fi
fi

# Step 2: Label nodes for GPU targeting
echo "==> Labeling GPU nodes..."
kubectl label nodes codeaijetson-desktop fluxibri.ai/gpu-type=nvidia-tegra --overwrite || true
kubectl label nodes codeai-fluxibriserver fluxibri.ai/gpu-type=amd-rocm --overwrite || true
kubectl label nodes codeai-thinkpad-t14s-gen-6 fluxibri.ai/gpu-type=qualcomm-adreno --overwrite || true

# Label CPU-only nodes
kubectl label nodes codeai fluxibri.ai/tier=cpu fluxibri.ai/gpu-enabled=false --overwrite || true
kubectl label nodes codeai-worker-amd64 fluxibri.ai/tier=cpu fluxibri.ai/gpu-enabled=false --overwrite || true
kubectl label nodes codeai-esprimo-q958 fluxibri.ai/tier=cpu fluxibri.ai/gpu-enabled=false --overwrite || true

# GPU-enabled nodes
kubectl label nodes codeaijetson-desktop fluxibri.ai/gpu-enabled=true --overwrite || true
kubectl label nodes codeai-fluxibriserver fluxibri.ai/gpu-enabled=true --overwrite || true
kubectl label nodes codeai-thinkpad-t14s-gen-6 fluxibri.ai/gpu-enabled=true --overwrite || true

echo "==> Node labels updated"

# Step 3: Deploy GPU device plugins
echo "==> Deploying GPU device plugins..."
kubectl apply -f "${SCRIPT_DIR}/gpu-device-plugins.yaml"
echo "Waiting for device plugins to initialize..."
sleep 10

# Check GPU resources
echo "==> Checking GPU resource availability..."
kubectl get nodes -o json | jq -r '.items[] | select(.status.capacity | has("nvidia.com/gpu") or has("amd.com/gpu")) | "\(.metadata.name): nvidia.com/gpu=\(.status.capacity["nvidia.com/gpu"] // "0"), amd.com/gpu=\(.status.capacity["amd.com/gpu"] // "0")"'

# Step 4: Create namespace if it doesn't exist
echo "==> Ensuring namespace ${NAMESPACE} exists..."
kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -

# Step 5: Check for NFS shared storage
echo "==> Checking for shared model storage..."
if kubectl get pvc -n "${NAMESPACE}" | grep -q "shared-models-cache"; then
  echo "Shared models PVC found"
else
  echo "WARNING: Shared models PVC not found. Creating NFS-backed storage..."
  kubectl apply -f "${SCRIPT_DIR}/pvc-exo-models-cache.yaml"
fi

# Step 6: Deploy ConfigMap
echo "==> Deploying vLLM configuration..."
kubectl apply -f "${SCRIPT_DIR}/configmap.yaml"

# Step 7: Apply updated CPU-only instance first
echo "==> Deploying CPU-only vLLM instance (bootstrap)..."
kubectl apply -f "${SCRIPT_DIR}/vllm-statefulset.yaml"
kubectl apply -f "${SCRIPT_DIR}/vllm-services.yaml"

# Wait for CPU instance
echo "Waiting for CPU instance to become Ready..."
kubectl wait --for=condition=Ready pod/exo-vllm-0 -n "${NAMESPACE}" --timeout=180s || {
  echo "WARNING: CPU instance not ready yet. Checking logs..."
  kubectl logs -n "${NAMESPACE}" exo-vllm-0 --tail=50
}

# Step 8: Deploy GPU shards (when nodes are healthy)
echo "==> Checking GPU node readiness..."
GPU_NODES_READY=$(kubectl get nodes -l fluxibri.ai/gpu-enabled=true --no-headers 2>/dev/null | grep -c " Ready " || echo "0")

if [ "$GPU_NODES_READY" -ge 1 ]; then
  echo "Found ${GPU_NODES_READY} ready GPU nodes"
  read -p "Deploy GPU shards now? (y/N) " -n 1 -r
  echo
  if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "==> Deploying GPU shards..."
    # Create GPU-specific StatefulSet with larger model
    cat <<EOF | kubectl apply -f -
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: exo-vllm-gpu
  namespace: ${NAMESPACE}
spec:
  serviceName: exo-vllm-api
  replicas: ${GPU_NODES_READY}
  selector:
    matchLabels:
      app: exo-vllm
      tier: gpu
  template:
    metadata:
      labels:
        app: exo-vllm
        tier: gpu
    spec:
      affinity:
        nodeAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
            nodeSelectorTerms:
            - matchExpressions:
              - key: fluxibri.ai/gpu-enabled
                operator: In
                values:
                - "true"
        podAntiAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
          - labelSelector:
              matchLabels:
                app: exo-vllm
            topologyKey: kubernetes.io/hostname
      containers:
      - name: vllm
        image: vllm/vllm-openai:v0.6.6
        args:
        - --model
        - meta-llama/Llama-3.2-3B-Instruct
        - --host
        - "0.0.0.0"
        - --port
        - "8000"
        - --dtype
        - auto
        - --max-model-len
        - "8192"
        - --tensor-parallel-size
        - "1"
        - --enable-prefix-caching
        - --gpu-memory-utilization
        - "0.95"
        ports:
        - containerPort: 8000
          name: http
        resources:
          requests:
            nvidia.com/gpu: 1
            memory: 8Gi
          limits:
            nvidia.com/gpu: 1
            memory: 16Gi
        volumeMounts:
        - name: models-shared
          mountPath: /models
      volumes:
      - name: models-shared
        persistentVolumeClaim:
          claimName: shared-models-cache
EOF
    echo "GPU shards deployed"
  fi
else
  echo "No GPU nodes ready. Skipping GPU shard deployment."
  echo "To deploy later: fluxibriserver needs BIOS reset, then uncordon and run this script again."
fi

# Step 9: Verify deployment
echo
echo "=========================================="
echo "Deployment Summary"
echo "=========================================="
kubectl get pods -n "${NAMESPACE}" -o wide
echo
kubectl get svc -n "${NAMESPACE}"
echo

# Step 10: Test inference endpoint
echo "==> Testing inference endpoint..."
FRONTEND_IP=$(kubectl get svc -n "${NAMESPACE}" exo-vllm-frontend -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || echo "pending")
if [ "$FRONTEND_IP" != "pending" ] && [ -n "$FRONTEND_IP" ]; then
  echo "Frontend LoadBalancer IP: ${FRONTEND_IP}"
  echo "Test with: curl http://${FRONTEND_IP}:8000/v1/models"
else
  echo "LoadBalancer pending. Use port-forward for testing:"
  echo "  kubectl -n ${NAMESPACE} port-forward svc/exo-vllm-frontend 8000:8000"
  echo "  curl http://localhost:8000/v1/models"
fi

echo
echo "=========================================="
echo "Distributed inference deployment complete!"
echo "=========================================="
echo
echo "Next steps:"
echo "1. Monitor GPU allocation: kubectl get nodes -o json | jq '.items[] | {name:.metadata.name, gpu:.status.allocatable}'"
echo "2. Check Ray cluster: kubectl logs -n ${NAMESPACE} -l app=exo-vllm --tail=20 | grep -i ray"
echo "3. Test sharding: Send requests and observe which pods handle them"
echo "4. Scale GPU shards: kubectl scale statefulset/exo-vllm-gpu -n ${NAMESPACE} --replicas=3"
echo
