#!/bin/bash
# Enable TLS on the Docker Registry itself
# This configures the registry pod to serve HTTPS instead of HTTP

set -e

REGISTRY_NAMESPACE="${REGISTRY_NAMESPACE:-kube-system}"
CERT_DIR="/tmp/registry-tls-new"

echo "════════════════════════════════════════════════════════════════"
echo "  Enable TLS on Docker Registry Pod"
echo "════════════════════════════════════════════════════════════════"
echo ""

# Step 1: Create K8s Secret with TLS certificate
echo "[1/3] Creating Kubernetes Secret with TLS certificate..."
if kubectl get secret registry-tls -n "$REGISTRY_NAMESPACE" &>/dev/null; then
    echo "  Secret already exists, deleting old one..."
    kubectl delete secret registry-tls -n "$REGISTRY_NAMESPACE"
fi

kubectl create secret generic registry-tls \
    --from-file=tls.crt="$CERT_DIR/registry.crt" \
    --from-file=tls.key="$CERT_DIR/registry.key" \
    -n "$REGISTRY_NAMESPACE"
echo "✅ Secret created"

# Step 2: Patch registry deployment to mount TLS certs
echo ""
echo "[2/3] Patching registry deployment..."

cat > /tmp/registry-tls-patch.yaml <<'EOF'
spec:
  template:
    spec:
      containers:
      - name: registry
        env:
        - name: REGISTRY_HTTP_TLS_CERTIFICATE
          value: /certs/tls.crt
        - name: REGISTRY_HTTP_TLS_KEY
          value: /certs/tls.key
        - name: REGISTRY_HTTP_ADDR
          value: 0.0.0.0:5000
        volumeMounts:
        - name: registry-tls
          mountPath: /certs
          readOnly: true
      volumes:
      - name: registry-tls
        secret:
          secretName: registry-tls
EOF

kubectl patch deployment registry -n "$REGISTRY_NAMESPACE" --patch-file /tmp/registry-tls-patch.yaml
echo "✅ Deployment patched"

# Step 3: Wait for rollout
echo ""
echo "[3/3] Waiting for registry to restart..."
kubectl rollout status deployment/registry -n "$REGISTRY_NAMESPACE" --timeout=60s
echo "✅ Registry restarted with TLS"

# Step 4: Validate
echo ""
echo "════════════════════════════════════════════════════════════════"
echo "  Validation"
echo "════════════════════════════════════════════════════════════════"

REGISTRY_POD=$(kubectl get pod -n "$REGISTRY_NAMESPACE" -l app=registry -o jsonpath='{.items[0].metadata.name}')
echo "Registry Pod: $REGISTRY_POD"

echo ""
echo "Testing HTTPS endpoint..."
if kubectl exec -n "$REGISTRY_NAMESPACE" "$REGISTRY_POD" -- curl -k "https://${REGISTRY:-registry.registry.svc.cluster.local:5000}/v2/" &>/dev/null; then
    echo "✅ Registry responding on HTTPS"
else
    echo "⚠️  HTTPS test failed, check logs:"
    kubectl logs -n "$REGISTRY_NAMESPACE" "$REGISTRY_POD" --tail=20
fi

echo ""
echo "════════════════════════════════════════════════════════════════"
echo "  ✅ TLS enabled on registry!"
echo "════════════════════════════════════════════════════════════════"
echo ""
echo "Test push from any node:"
echo "  docker push registry.fluxibri.lan:5000/myapp:latest"
echo ""
