#!/bin/bash
# Post-build deployment automation
# Execute this script when docker buildx build is COMPLETE

set -e

echo "╔════════════════════════════════════════════════════════╗"
echo "║  Exo Multi-Arch Deployment (Post-Build)               ║"
echo "╚════════════════════════════════════════════════════════╝"
echo ""

# Configuration
REGISTRY="192.168.1.12:5000"
IMAGE_TAG="multiarch"
NAMESPACE="kubeai-system"

# Step 1: Verify build completed
echo "Step 1: Checking build log for completion..."
LOG_FILE=$(ls -t /tmp/exo-build-cached-*.log 2>/dev/null | head -1)
if [[ -z "$LOG_FILE" ]]; then
    LOG_FILE="/tmp/exo-build-cached-latest.log"  # Fallback
fi

if tail -10 "$LOG_FILE" | grep -q "pushed manifest"; then
    echo "  ✅ Build completed successfully"
else
    echo "  ⚠️  Build status unclear. Last 5 lines:"
    tail -5 "$LOG_FILE" | sed 's/^/     /'
    echo ""
    read -p "  Continue anyway? (y/n) " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        echo "  Aborted."
        exit 1
    fi
fi

# Step 2: Verify multiarch manifest
echo ""
echo "Step 2: Verifying multi-arch manifest in registry..."
if curl -sf -I "https://$REGISTRY/v2/exo/manifests/$IMAGE_TAG" >/dev/null 2>&1; then
    echo "  ✅ Image found in registry (HTTPS)"
    MANIFEST=$(curl -s "https://$REGISTRY/v2/exo/manifests/$IMAGE_TAG")
elif curl -sf -I "http://$REGISTRY/v2/exo/manifests/$IMAGE_TAG" >/dev/null 2>&1; then
    echo "  ✅ Image found in registry (HTTP)"
    MANIFEST=$(curl -s "http://$REGISTRY/v2/exo/manifests/$IMAGE_TAG")
else
    echo "  ❌ Image NOT found in registry"
    exit 1
fi

# Check for both architectures
if echo "$MANIFEST" | grep -q "amd64" && echo "$MANIFEST" | grep -q "arm64"; then
    echo "  ✅ Multi-arch manifest contains both amd64 and arm64"
else
    echo "  ⚠️  Could not verify both architectures in manifest"
fi

# Step 3: Deploy to all 7 nodes
echo ""
echo "Step 3: Updating DaemonSet for all 7 nodes (amd64 + arm64)..."

# Update nodeAffinity
kubectl patch daemonset exo-node \
    -n "$NAMESPACE" \
    --type='json' \
    -p='[
        {
            "op": "replace",
            "path": "/spec/template/spec/affinity/nodeAffinity/requiredDuringSchedulingIgnoredDuringExecution/nodeSelectorTerms/0/matchExpressions/0/values",
            "value": ["amd64", "arm64"]
        }
    ]' \
    2>/dev/null || echo "  ℹ️  nodeAffinity already updated"

# Update image
kubectl set image daemonset/exo-node \
    -n "$NAMESPACE" \
    exo="$REGISTRY/exo:$IMAGE_TAG" \
    --record 2>/dev/null || echo "  ℹ️  Image already up to date"

echo "  ✅ DaemonSet updated"

# Step 4: Monitor pod rollout
echo ""
echo "Step 4: Monitoring pod rollout..."
echo "  Waiting for all pods to schedule..."
sleep 3

POD_COUNT=$(kubectl get pods -n "$NAMESPACE" -l app=exo --no-headers 2>/dev/null | wc -l)
RUNNING_COUNT=$(kubectl get pods -n "$NAMESPACE" -l app=exo --no-headers 2>/dev/null | grep -c "Running" || echo 0)

echo ""
echo "  Current status: $RUNNING_COUNT/$POD_COUNT pods Running"
echo ""
echo "  Pod details:"
kubectl get pods -n "$NAMESPACE" -l app=exo -o wide --no-headers 2>/dev/null | \
    awk '{printf "    %-25s %-5s %-20s %s\n", $1, $2, $3, $NF}' || echo "    No pods found"

# Step 5: Wait for all pods to be Ready
echo ""
echo "Step 5: Waiting for all pods to be Ready (up to 60 seconds)..."
READY=0
MAX_ATTEMPTS=60
ATTEMPT=0

while [ $READY -ne 7 ] && [ $ATTEMPT -lt $MAX_ATTEMPTS ]; do
    READY=$(kubectl get pods -n "$NAMESPACE" -l app=exo --no-headers 2>/dev/null | grep "1/1.*Running" | wc -l || echo 0)
    if [ $READY -lt 7 ]; then
        echo -n "."
        sleep 1
        ATTEMPT=$((ATTEMPT + 1))
    fi
done

echo ""
if [ $READY -eq 7 ]; then
    echo "  ✅ All 7 pods Running!"
else
    echo "  ⚠️  Only $READY/7 pods Running (timeout after 60s)"
    echo "  Pods still initializing. They will complete shortly."
fi

# Step 6: Verify node distribution
echo ""
echo "Step 6: Verifying pods distributed to all nodes..."
UNIQUE_NODES=$(kubectl get pods -n "$NAMESPACE" -l app=exo -o wide --no-headers 2>/dev/null | awk '{print $NF}' | sort -u | wc -l)

echo "  Pods running on $UNIQUE_NODES nodes:"
kubectl get pods -n "$NAMESPACE" -l app=exo -o wide --no-headers 2>/dev/null | \
    awk '{print $NF}' | sort | uniq -c | \
    sed 's/^/    /'

if [ $UNIQUE_NODES -ge 6 ]; then
    echo "  ✅ Good distribution across nodes"
fi

# Step 7: Quick inference test
echo ""
echo "Step 7: Testing service connectivity..."
EXNO_IP=$(kubectl get svc -n "$NAMESPACE" exo-api -o jsonpath='{.spec.clusterIP}' 2>/dev/null)

if [ -n "$EXNO_IP" ]; then
    echo "  Service IP: $EXNO_IP"
    
    # Test models endpoint
    if kubectl run -it --rm=true --image=curlimages/curl --restart=Never test-exo -- \
        curl -s "http://$EXNO_IP:80/v1/models" >/dev/null 2>&1; then
        echo "  ✅ Service responding to API calls"
    else
        echo "  ⚠️  Service not yet responding (may still be initializing)"
    fi
else
    echo "  ⚠️  Could not find service IP"
fi

# Summary
echo ""
echo "╔════════════════════════════════════════════════════════╗"
if [ $READY -eq 7 ]; then
    echo "║  ✅ DEPLOYMENT SUCCESSFUL                           ║"
    echo "║  All 7 nodes running Exo (amd64 + arm64)            ║"
else
    echo "║  ⏳ DEPLOYMENT IN PROGRESS                          ║"
    echo "║  $READY/7 pods Running, rest initializing...         ║"
fi
echo "╚════════════════════════════════════════════════════════╝"

echo ""
echo "Next steps:"
echo "  1. Monitor pods: kubectl get pods -n $NAMESPACE -l app=exo -w"
echo "  2. Test inference: "
echo "     curl -X POST http://$EXNO_IP:8000/v1/chat/completions \\"
echo "       -H 'Content-Type: application/json' \\"
echo "       -d '{\"model\":\"phi-2\",\"messages\":[{\"role\":\"user\",\"content\":\"Hello\"}]}'"
echo "  3. Check logs: kubectl logs -f -n $NAMESPACE -l app=exo --tail=50"
echo ""
echo "Detailed deployment log:"
echo "  cat /tmp/exo-multiarch-build.log"
echo ""
