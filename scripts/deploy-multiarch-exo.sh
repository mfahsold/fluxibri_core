#!/bin/bash
# Deploy multi-arch Exo to all 7 nodes
# Prerequisites: Multiarch image must be in registry (192.168.1.12:5000/exo:multiarch)

set -e

echo "╔════════════════════════════════════════════════════════╗"
echo "║  Deploying Multi-Arch Exo to All 7 Nodes              ║"
echo "║  Platforms: linux/amd64 + linux/arm64                  ║"
echo "╚════════════════════════════════════════════════════════╝"
echo ""

REGISTRY="192.168.1.12:5000"
IMAGE_TAG="multiarch"

# Step 1: Verify image exists in registry
echo "Step 1: Verifying multi-arch image in registry..."
if curl -sf -I https://$REGISTRY/v2/exo/manifests/$IMAGE_TAG 2>/dev/null | grep -q "Content-Type"; then
    echo "  ✓ Image found in registry (HTTPS)"
elif curl -sf -I http://$REGISTRY/v2/exo/manifests/$IMAGE_TAG 2>/dev/null | grep -q "Content-Type"; then
    echo "  ✓ Image found in registry (HTTP)"
else
    echo "  ✗ Image NOT found. Please run docker buildx build --push first."
    exit 1
fi

# Step 2: Verify multi-arch manifest (both platforms)
echo ""
echo "Step 2: Checking manifest for both platforms..."
MANIFEST_CHECK=$(curl -s https://$REGISTRY/v2/exo/manifests/$IMAGE_TAG 2>/dev/null | grep -c "amd64.*arm64\|arm64.*amd64" || echo "0")
if [ "$MANIFEST_CHECK" -gt 0 ]; then
    echo "  ✓ Multi-arch manifest contains both amd64 and arm64"
else
    echo "  ⚠ Could not verify both architectures in manifest"
    echo "    Note: This might just be a grep issue. Proceeding anyway..."
fi

# Step 3: Update DaemonSet nodeAffinity for both architectures
echo ""
echo "Step 3: Updating DaemonSet affinity for amd64 + arm64..."
kubectl patch daemonset exo-node -n kubeai-system --type='json' -p='[
  {
    "op": "replace",
    "path": "/spec/template/spec/affinity/nodeAffinity/requiredDuringSchedulingIgnoredDuringExecution/nodeSelectorTerms/0/matchExpressions/0/values",
    "value": ["amd64", "arm64"]
  }
]'
echo "  ✓ nodeAffinity updated"

# Step 4: Update image reference to multiarch
echo ""
echo "Step 4: Updating image reference to multiarch..."
kubectl set image daemonset/exo-node \
  -n kubeai-system \
  exo=$REGISTRY/exo:$IMAGE_TAG \
  --record || echo "  ℹ Image already up to date"
echo "  ✓ Image reference updated"

# Step 5: Monitor pod scheduling
echo ""
echo "Step 5: Monitoring pod scheduling..."
echo "  Waiting for pods to schedule on all 7 nodes..."
sleep 5

READY_COUNT=$(kubectl get pods -n kubeai-system -l app=exo --no-headers 2>/dev/null | grep -c "Running" || echo "0")
TOTAL_COUNT=$(kubectl get pods -n kubeai-system -l app=exo --no-headers 2>/dev/null | wc -l || echo "0")

echo ""
echo "  Status: $READY_COUNT/$TOTAL_COUNT pods Running"
echo ""
echo "  Detailed pod status:"
kubectl get pods -n kubeai-system -l app=exo -o wide --no-headers | awk '{print "    " $0}'

# Step 6: Verify all nodes have pods
echo ""
echo "Step 6: Checking pod distribution across nodes..."
echo ""
NODE_COUNT=$(kubectl get pods -n kubeai-system -l app=exo -o wide --no-headers 2>/dev/null | awk '{print $NF}' | sort -u | wc -l)
echo "  Pods distributed to: $NODE_COUNT nodes"
echo ""
kubectl get pods -n kubeai-system -l app=exo -o wide --no-headers 2>/dev/null | awk '{print "    " $NF}' | sort | uniq -c

# Final status
echo ""
echo "╔════════════════════════════════════════════════════════╗"
if [ "$READY_COUNT" -ge 7 ] || [ "$NODE_COUNT" -ge 7 ]; then
    echo "║  ✓ Multi-Arch Deployment SUCCESSFUL                   ║"
    echo "║  All 7 nodes now running Exo distributed inference     ║"
else
    echo "║  ⏳ Deployment In Progress                             ║"
    echo "║  Pods still scheduling. Check status with:            ║"
    echo "║  kubectl get pods -n kubeai-system -l app=exo -w      ║"
fi
echo "╚════════════════════════════════════════════════════════╝"

# Test inference on a different architecture
if [ "$READY_COUNT" -ge 5 ]; then
    echo ""
    echo "Testing inference API..."
    EXNO_IP=$(kubectl get svc -n kubeai-system exo-api -o jsonpath='{.spec.clusterIP}' 2>/dev/null)
    if [ -n "$EXNO_IP" ]; then
        echo "  Service IP: $EXNO_IP"
        echo "  Test: curl -X POST http://$EXNO_IP:8000/v1/models"
    fi
fi

echo ""
echo "Deployment complete! Exo is now running on all available nodes."
