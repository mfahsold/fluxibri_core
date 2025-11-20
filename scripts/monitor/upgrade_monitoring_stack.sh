#!/usr/bin/env bash
# Upgrade kube-prometheus-stack and fix Grafana Sidecar
set -euo pipefail

NAMESPACE="monitoring"
RELEASE_NAME="monitoring"
CHART_VERSION="79.5.0"  # Latest stable version
SIDECAR_VERSION="1.31.0"  # Latest k8s-sidecar (fixes Python bugs)

echo "🔄 Upgrading kube-prometheus-stack..."
echo "   Chart: prometheus-community/kube-prometheus-stack:$CHART_VERSION"
echo "   Sidecar: quay.io/kiwigrid/k8s-sidecar:$SIDECAR_VERSION"
echo ""

# Get current values
echo "📋 Backing up current values..."
helm get values $RELEASE_NAME -n $NAMESPACE -o yaml > /tmp/monitoring-values-backup.yaml

# Create upgrade values (merge with current + sidecar image update)
cat > /tmp/monitoring-upgrade-values.yaml <<EOF
# Current values (preserved)
alertmanager:
  enabled: false

grafana:
  enabled: true
  defaultDashboardsEnabled: false
  adminUser: admin
  adminPassword: Ham2025c0deA1
  
  service:
    type: ClusterIP
  
  ingress:
    enabled: false
  
  # Fix Sidecar image to latest version (fixes Python TypeError bug)
  sidecar:
    image:
      repository: quay.io/kiwigrid/k8s-sidecar
      tag: "$SIDECAR_VERSION"
    
    dashboards:
      enabled: true
      folder: /tmp/dashboards
      label: grafana_dashboard
      labelValue: fluxibri
      searchNamespace: ALL
    
    datasources:
      enabled: true
      label: grafana_datasource
      labelValue: fluxibri
      searchNamespace: ALL
  
  # Keep Fluxibri Prometheus datasource
  additionalDataSources:
    - name: Fluxibri Prometheus
      type: prometheus
      uid: fluxibri-prom
      access: proxy
      url: http://prometheus-operated.monitoring.svc.cluster.local:9090
      isDefault: true
      editable: false

prometheus:
  prometheusSpec:
    retention: 30d
    scrapeInterval: 30s
    evaluationInterval: 30s
    serviceMonitorSelectorNilUsesHelmValues: false
    podMonitorSelectorNilUsesHelmValues: false
    ruleSelectorNilUsesHelmValues: false

# Disable unnecessary components for k3s
kubeEtcd:
  enabled: false
kubeControllerManager:
  enabled: false
kubeScheduler:
  enabled: false
kubeProxy:
  enabled: false
EOF

echo "✅ Upgrade values created"
echo ""

# Upgrade Helm release
echo "⬆️  Upgrading Helm release..."
helm upgrade $RELEASE_NAME prometheus-community/kube-prometheus-stack \
  --namespace $NAMESPACE \
  --version $CHART_VERSION \
  --values /tmp/monitoring-upgrade-values.yaml \
  --wait \
  --timeout 10m

echo ""
echo "🎉 Upgrade complete!"
echo ""
echo "📊 Re-importing dashboards..."
python3 scripts/import_grafana_dashboards.py

echo ""
echo "✨ Done! Grafana is now running with fixed sidecar."
echo "   Access: http://grafana.fluxibri.lan"
echo ""
echo "🔍 Verify:"
echo "   kubectl get pods -n monitoring -l app.kubernetes.io/name=grafana"
echo "   kubectl logs -n monitoring -l app.kubernetes.io/name=grafana -c grafana-sc-dashboard --tail=50"
