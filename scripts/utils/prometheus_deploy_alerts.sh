#!/bin/bash
# Prometheus Alert Rules Deployment Helper
# Integrates Warp-Core alert rules into Prometheus (Docker Compose or Kubernetes)

set -e

ALERT_FILE="deploy/alerts/warp_core_alerts.yml"
PROMETHEUS_CONFIG="${PROMETHEUS_CONFIG:-deploy/compose/prometheus.yml}"

echo "========================================="
echo "Prometheus Alert Rules Deployment"
echo "========================================="
echo "Alert file: $ALERT_FILE"
echo ""

# Check if alert file exists
if [ ! -f "$ALERT_FILE" ]; then
    echo "❌ ERROR: Alert file not found: $ALERT_FILE"
    exit 1
fi

echo "✅ Alert file exists"
echo ""

# Detect deployment method
if command -v kubectl >/dev/null 2>&1 && kubectl get nodes >/dev/null 2>&1; then
    echo "📦 Deployment: Kubernetes (detected kubectl)"
    echo ""
    echo "Creating ConfigMap for alert rules..."
    
    # Wrap in Kubernetes ConfigMap
    cat > /tmp/prometheus_alerts_configmap.yaml <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: prometheus-warp-core-alerts
  namespace: default
data:
  warp_core_alerts.yml: |
$(sed 's/^/    /' "$ALERT_FILE")
EOF
    
    kubectl apply -f /tmp/prometheus_alerts_configmap.yaml
    
    echo "✅ Alert rules deployed as ConfigMap: prometheus-warp-core-alerts"
    echo ""
    echo "Next steps:"
    echo "1. Mount ConfigMap in Prometheus pod:"
    echo "   volumeMounts:"
    echo "     - name: warp-alerts"
    echo "       mountPath: /etc/prometheus/rules/warp_core_alerts.yml"
    echo "       subPath: warp_core_alerts.yml"
    echo ""
    echo "2. Update Prometheus config to load rules:"
    echo "   rule_files:"
    echo "     - '/etc/prometheus/rules/*.yml'"
    echo ""
    echo "3. Reload Prometheus:"
    echo "   kubectl exec -it prometheus-0 -- kill -HUP 1"
    
elif [ -f "deploy/compose/docker-compose.yml" ]; then
    echo "🐳 Deployment: Docker Compose (detected docker-compose.yml)"
    echo ""
    
    # Check if Prometheus service exists
    if ! grep -q "prometheus:" deploy/compose/docker-compose.yml; then
        echo "⚠️  WARNING: No Prometheus service found in docker-compose.yml"
        echo ""
        echo "To add Prometheus + Grafana stack:"
        echo "1. Add to deploy/compose/docker-compose.yml:"
        echo ""
        cat <<'EOF'
  prometheus:
    image: prom/prometheus:latest
    ports:
      - "9090:9090"
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml
      - ../../deploy/alerts:/etc/prometheus/rules
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.path=/prometheus'
      - '--web.enable-lifecycle'

  grafana:
    image: grafana/grafana:latest
    ports:
      - "3000:3000"
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
    volumes:
      - grafana-data:/var/lib/grafana
EOF
        echo ""
        echo "2. Create deploy/compose/prometheus.yml:"
        echo ""
        cat <<'EOF'
global:
  scrape_interval: 15s

rule_files:
  - '/etc/prometheus/rules/*.yml'

scrape_configs:
  - job_name: 'warp_core'
    static_configs:
      - targets: ['orchestrator:9000', 'retriever:9001']
EOF
        echo ""
        exit 1
    fi
    
    echo "✅ Prometheus service found in docker-compose.yml"
    echo ""
    echo "Copying alert rules to Prometheus rules directory..."
    
    # Create rules directory if not exists
    mkdir -p deploy/compose/prometheus_rules
    cp "$ALERT_FILE" deploy/compose/prometheus_rules/
    
    echo "✅ Alert rules copied to: deploy/compose/prometheus_rules/"
    echo ""
    echo "Next steps:"
    echo "1. Ensure Prometheus mounts the rules directory:"
    echo "   volumes:"
    echo "     - ./prometheus_rules:/etc/prometheus/rules"
    echo ""
    echo "2. Reload Prometheus:"
    echo "   docker compose -f deploy/compose/docker-compose.yml exec prometheus kill -HUP 1"
    echo "   # OR: curl -X POST http://localhost:9090/-/reload"
    echo ""
    echo "3. Verify rules loaded:"
    echo "   curl http://localhost:9090/api/v1/rules | jq '.data.groups[] | select(.name==\"warp_core_performance\")'"
    
else
    echo "❌ ERROR: No deployment method detected"
    echo ""
    echo "Please choose one:"
    echo ""
    echo "Option 1: Docker Compose"
    echo "  - Add Prometheus service to deploy/compose/docker-compose.yml"
    echo "  - Run: bash scripts/prometheus_deploy_alerts.sh"
    echo ""
    echo "Option 2: Kubernetes"
    echo "  - Ensure kubectl is configured"
    echo "  - Run: kubectl apply -f <(bash scripts/prometheus_deploy_alerts.sh)"
    echo ""
    echo "Option 3: Manual"
    echo "  - Copy $ALERT_FILE to your Prometheus rules directory"
    echo "  - Add to prometheus.yml:"
    echo "    rule_files:"
    echo "      - '/path/to/warp_core_alerts.yml'"
    exit 1
fi
