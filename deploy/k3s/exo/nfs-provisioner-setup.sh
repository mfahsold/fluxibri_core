#!/bin/bash
# Local-Path Storage Setup for Exo vLLM Distributed Inference
# Uses K3s built-in local-path provisioner (RWO) with per-pod PVCs
# Author: Fluxibri AI Cluster
# Date: 2026-01-08

set -e

NAMESPACE="exo-system"

echo "=== Local-Path Storage Setup for Exo ==="
echo "Storage: K3s local-path (built-in)"
echo "Mode: Per-pod PVCs (100Gi each)"

# 1. Check cluster connectivity
echo ""
echo "[1/5] Checking cluster connectivity..."
kubectl cluster-info > /dev/null 2>&1 || { echo "ERROR: kubectl not configured"; exit 1; }
kubectl get nodes > /dev/null 2>&1 || { echo "ERROR: Cannot connect to cluster"; exit 1; }
echo "✓ Cluster accessible"

# 2. Create exo-system namespace if needed
echo ""
echo "[2/3] Creating exo-system namespace..."
kubectl get namespace $NAMESPACE > /dev/null 2>&1 || kubectl create namespace $NAMESPACE
echo "✓ Namespace ready"

# 3. Verify local-path storage class exists
echo ""
echo "[3/3] Verifying local-path storage class..."
kubectl get storageclass local-path > /dev/null 2>&1 || { echo "ERROR: local-path storage class not found"; exit 1; }
echo "✓ Storage class 'local-path' ready (K3s built-in)"

echo ""
echo "=== Setup Complete ==="
echo ""
echo "Storage Configuration:"
echo "  StorageClass: local-path (RWO)"
echo "  Per-Pod Size: 100Gi"
echo "  Total Pods: 6"
echo "  Total Storage: ~600Gi across all nodes"
echo ""
echo "Next steps:"
echo "1. Deploy vLLM StatefulSet: kubectl apply -f vllm-statefulset.yaml"
echo "2. Watch PVCs created: kubectl get pvc -n $NAMESPACE -w"
echo "3. Verify pods: kubectl get pods -n $NAMESPACE -l app=exo-vllm"
echo "4. Check each pod's storage: kubectl exec -n $NAMESPACE exo-vllm-0 -- df -h /models"
