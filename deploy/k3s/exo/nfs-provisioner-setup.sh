#!/bin/bash
# NFS Provisioner Setup for Exo vLLM Distributed Inference
# Enables RWX (ReadWriteMany) storage for multi-pod model cache
# Author: Fluxibri AI Cluster
# Date: 2026-01-08

set -e

NAMESPACE="exo-system"
NFS_SERVER_IP="${NFS_SERVER_IP:-192.168.1.12}"  # Control-plane node
NFS_EXPORT_PATH="${NFS_EXPORT_PATH:-/mnt/nfs-exo-models}"
PVC_SIZE="${PVC_SIZE:-500Gi}"  # Shared cache for 6 replicas

echo "=== NFS Provisioner Setup for Exo ==="
echo "NFS Server: $NFS_SERVER_IP"
echo "Export Path: $NFS_EXPORT_PATH"
echo "PVC Size: $PVC_SIZE"

# 1. Check cluster connectivity
echo ""
echo "[1/5] Checking cluster connectivity..."
kubectl cluster-info > /dev/null 2>&1 || { echo "ERROR: kubectl not configured"; exit 1; }
kubectl get nodes > /dev/null 2>&1 || { echo "ERROR: Cannot connect to cluster"; exit 1; }
echo "✓ Cluster accessible"

# 2. Create exo-system namespace if needed
echo ""
echo "[2/5] Creating exo-system namespace..."
kubectl get namespace $NAMESPACE > /dev/null 2>&1 || kubectl create namespace $NAMESPACE
echo "✓ Namespace ready"

# 3. Deploy NFS provisioner via Helm
echo ""
echo "[3/5] Installing NFS provisioner via Helm..."
helm repo add nfs-subdir-external-provisioner https://kubernetes-sigs.github.io/nfs-subdir-external-provisioner/ > /dev/null 2>&1 || true
helm repo update > /dev/null 2>&1

helm upgrade --install nfs-provisioner nfs-subdir-external-provisioner/nfs-subdir-external-provisioner \
  --namespace kube-system \
  --set nfs.server=$NFS_SERVER_IP \
  --set nfs.path=$NFS_EXPORT_PATH \
  --set storageClass.name=nfs-exo \
  --set storageClass.defaultClass=false \
  --wait --timeout 5m > /dev/null 2>&1

echo "✓ NFS provisioner deployed"

# 4. Verify storage class
echo ""
echo "[4/5] Verifying storage class..."
kubectl get storageclass nfs-exo > /dev/null 2>&1 || { echo "ERROR: Storage class not ready"; exit 1; }
echo "✓ Storage class 'nfs-exo' ready"

# 5. Create shared model cache PVC
echo ""
echo "[5/5] Creating shared model cache PVC..."
cat <<EOF | kubectl apply -f - > /dev/null 2>&1
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: exo-models-cache
  namespace: $NAMESPACE
spec:
  accessModes:
    - ReadWriteMany  # Enables multiple pods to mount simultaneously
  storageClassName: nfs-exo
  resources:
    requests:
      storage: $PVC_SIZE
EOF

echo "✓ PVC 'exo-models-cache' created"

# 6. Wait for PVC binding and show status
echo ""
echo "[Complete] Waiting for PVC to bind..."
kubectl wait --for=condition=Bound pvc/exo-models-cache -n $NAMESPACE --timeout=30s 2>/dev/null || true

echo ""
echo "=== Setup Complete ==="
echo ""
kubectl get pvc -n $NAMESPACE
echo ""
echo "Status:"
kubectl get pvc exo-models-cache -n $NAMESPACE -o wide
echo ""
echo "Next steps:"
echo "1. Deploy vLLM StatefulSet: kubectl apply -k deploy/k3s/exo/"
echo "2. Verify pods: kubectl get pods -n $NAMESPACE -l app=exo-vllm"
echo "3. Check storage: kubectl get pvc -n $NAMESPACE"
echo "4. Test API: kubectl port-forward svc/exo-vllm-api $NAMESPACE 8000:8000"
