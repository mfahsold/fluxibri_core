#!/bin/bash
# Grafana Dashboard Import Helper
# Imports Warp-Core performance dashboard into Grafana

set -e

DASHBOARD_FILE="deploy/dashboards/warp_core_performance.json"
GRAFANA_URL="${GRAFANA_URL:-http://localhost:3001}"
GRAFANA_USER="${GRAFANA_USER:-admin}"
GRAFANA_PASSWORD="${GRAFANA_PASSWORD:-admin}"

echo "========================================="
echo "Grafana Dashboard Import"
echo "========================================="
echo "Dashboard: $DASHBOARD_FILE"
echo "Grafana URL: $GRAFANA_URL"
echo ""

# Check if Grafana is running
if ! curl -sf "$GRAFANA_URL/api/health" >/dev/null 2>&1; then
    echo "❌ ERROR: Grafana not reachable at $GRAFANA_URL"
    echo ""
    echo "Please start Grafana first:"
    echo "  docker compose -f deploy/compose/docker-compose.yml up -d grafana"
    echo ""
    echo "Or set GRAFANA_URL to your Grafana instance:"
    echo "  export GRAFANA_URL=http://your-grafana:3000"
    exit 1
fi

echo "✅ Grafana is reachable"
echo ""

# Check if dashboard file exists
if [ ! -f "$DASHBOARD_FILE" ]; then
    echo "❌ ERROR: Dashboard file not found: $DASHBOARD_FILE"
    exit 1
fi

echo "✅ Dashboard file exists"
echo ""

# Import dashboard
echo "Importing dashboard..."
RESPONSE=$(curl -sf -X POST "$GRAFANA_URL/api/dashboards/db" \
    -u "$GRAFANA_USER:$GRAFANA_PASSWORD" \
    -H "Content-Type: application/json" \
    -d @"$DASHBOARD_FILE" 2>&1) || {
    echo "❌ ERROR: Dashboard import failed"
    echo ""
    echo "Response: $RESPONSE"
    echo ""
    echo "Common issues:"
    echo "1. Wrong credentials (default: admin/admin)"
    echo "   Set: export GRAFANA_USER=your-user GRAFANA_PASSWORD=your-password"
    echo ""
    echo "2. Grafana API requires authentication"
    echo "   Try: curl -u admin:admin http://localhost:3000/api/health"
    echo ""
    echo "3. Dashboard JSON format invalid"
    echo "   Validate: cat $DASHBOARD_FILE | jq"
    exit 1
}

echo "✅ Dashboard imported successfully!"
echo ""
echo "Dashboard URL: $GRAFANA_URL/d/warp-core-performance"
echo ""
echo "Next steps:"
echo "1. Open dashboard in browser"
echo "2. Configure Prometheus datasource (if not already done)"
echo "3. Select store filter (variable dropdown)"
echo "4. Monitor metrics: warp_pq_cache_hit_rate, warp_adaptive_epsilon_hot_ranges"
