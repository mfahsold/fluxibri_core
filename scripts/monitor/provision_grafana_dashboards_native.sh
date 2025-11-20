#!/usr/bin/env bash
# Provision Grafana Dashboards via Native ConfigMap (NO Sidecar needed)
set -euo pipefail

NAMESPACE="monitoring"
DASHBOARDS_DIR="deploy/k3s/monitoring"

echo "🔧 Provisioning Grafana Dashboards (Native ConfigMap Approach)..."
echo ""

# Create Dashboard Provisioning ConfigMap
kubectl create configmap grafana-dashboards-fluxibri -n "$NAMESPACE" \
  --from-file="$DASHBOARDS_DIR/node-resources-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/orchestrator-health-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/retriever-performance-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/redis-backend-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/pod-monitoring-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/inference-benchmarks-dashboard.json" \
  --from-file="$DASHBOARDS_DIR/fluxibri-kubeai-overview-dashboard.json" \
  --dry-run=client -o yaml | kubectl apply -f -

# Add label for identification
kubectl label configmap grafana-dashboards-fluxibri -n "$NAMESPACE" \
  app.kubernetes.io/name=grafana-dashboards \
  app.kubernetes.io/component=dashboards \
  fluxibri.io/dashboard-set=core \
  --overwrite

# Create Dashboard Provider ConfigMap (tells Grafana where to find dashboards)
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: ConfigMap
metadata:
  name: grafana-dashboard-provider-fluxibri
  namespace: $NAMESPACE
  labels:
    app.kubernetes.io/name: grafana
    app.kubernetes.io/component: dashboard-provider
data:
  fluxibri-provider.yaml: |
    apiVersion: 1
    providers:
      - name: 'fluxibri'
        orgId: 1
        folder: 'Fluxibri'
        type: file
        disableDeletion: false
        updateIntervalSeconds: 30
        allowUiUpdates: true
        options:
          path: /var/lib/grafana/dashboards/fluxibri
EOF

echo ""
echo "✅ ConfigMaps created!"
echo ""
echo "⚠️  MANUAL STEP REQUIRED:"
echo "   Edit Grafana Deployment to mount these ConfigMaps:"
echo ""
echo "   1. Volume:"
echo "      - name: dashboards-fluxibri"
echo "        configMap:"
echo "          name: grafana-dashboards-fluxibri"
echo ""
echo "   2. VolumeMount (in grafana container):"
echo "      - name: dashboards-fluxibri"
echo "        mountPath: /var/lib/grafana/dashboards/fluxibri"
echo ""
echo "   3. Provider VolumeMount:"
echo "      - name: dashboard-provider-fluxibri"
echo "        mountPath: /etc/grafana/provisioning/dashboards/fluxibri-provider.yaml"
echo "        subPath: fluxibri-provider.yaml"
echo ""
echo "   Then restart: kubectl rollout restart deployment/monitoring-grafana -n monitoring"
