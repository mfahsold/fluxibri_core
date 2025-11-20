#!/usr/bin/env bash
# Import Grafana Dashboards manually (workaround for Sidecar bug)
set -euo pipefail

GRAFANA_URL="http://localhost:3000"
GRAFANA_USER="admin"
GRAFANA_PASS=$(kubectl get secret monitoring-grafana -n monitoring -o jsonpath='{.data.admin-password}' | base64 -d)
NAMESPACE="monitoring"

DASHBOARDS=(
  "node-resources-dashboard"
  "orchestrator-health-dashboard"
  "retriever-performance-dashboard"
  "redis-backend-dashboard"
  "pod-monitoring-dashboard"
  "inference-benchmarks-dashboard"
  "fluxibri-grafana-dashboard"
)

echo "🔧 Importing Fluxibri Dashboards to Grafana..."

for dashboard in "${DASHBOARDS[@]}"; do
  echo "  📊 Importing: $dashboard"
  
  # Extract JSON from ConfigMap (use correct key name)
  if [ "$dashboard" = "fluxibri-grafana-dashboard" ]; then
    KEY="fluxibri-kubeai-overview-dashboard.json"
  else
    KEY="${dashboard}.json"
  fi
  
  # Escape dots in jsonpath (use bracket notation)
  JSON=$(kubectl get configmap "$dashboard" -n "$NAMESPACE" -o jsonpath="{.data['$KEY']}" 2>&1)
  
  if [ -z "$JSON" ] || echo "$JSON" | grep -q "Error from server"; then
    echo "     ❌ ConfigMap not found or empty (key: $KEY)"
    echo "     Debug: $JSON" | head -1
    continue
  fi
  
  # Import via Grafana API (exec into pod to avoid network issues)
  RESULT=$(kubectl exec -n monitoring deployment/monitoring-grafana -c grafana -- sh -c "
    cat <<'DASHBOARD_EOF' | curl -X POST -H 'Content-Type: application/json' -u '$GRAFANA_USER:$GRAFANA_PASS' '$GRAFANA_URL/api/dashboards/db' -d @-
{
  \"dashboard\": $JSON,
  \"folderId\": 0,
  \"overwrite\": true
}
DASHBOARD_EOF
  ")
  
  if echo "$RESULT" | grep -q '"status":"success"'; then
    echo "     ✅ Imported successfully"
  else
    echo "     ⚠️  Import failed: $RESULT"
  fi
done

echo ""
echo "✨ Dashboard Import Complete!"
echo "   Access Grafana: http://grafana.fluxibri.lan"
echo "   Navigate to: Dashboards → General"
