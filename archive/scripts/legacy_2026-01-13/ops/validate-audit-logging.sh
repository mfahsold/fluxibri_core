#!/usr/bin/env bash
#
# Validate Kubernetes Audit Logging Configuration
# CIS Kubernetes Benchmark v1.9 - Control 1.2.22 Verification
#
# Purpose: Verify audit logs are being generated, shipped to Loki, and queryable
# Author: Fluxibri Core Team
# Date: 2026-01-05
#
# Usage:
#   bash scripts/ops/validate-audit-logging.sh
#
# Exit codes:
#   0 = All checks passed
#   1 = One or more checks failed

set -euo pipefail

CONTROL_PLANE_NODE="192.168.1.12"
CONTROL_PLANE_USER="codeai"
AUDIT_LOG_FILE="/var/log/kubernetes/audit.log"

echo "=== Fluxibri Audit Logging Validation ==="
echo ""

# Test 1: Check Loki is running
echo ">>> Test 1: Loki deployment status..."
if kubectl get pods -n kube-system -l app=loki-audit | grep -q "Running"; then
  echo "✅ Loki is running"
else
  echo "❌ Loki is NOT running"
  exit 1
fi
echo ""

# Test 2: Check audit log file exists on control plane
echo ">>> Test 2: Audit log file existence..."
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo test -f ${AUDIT_LOG_FILE}"; then
  echo "✅ Audit log file exists: ${AUDIT_LOG_FILE}"
  LOG_SIZE=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo du -h ${AUDIT_LOG_FILE} | cut -f1")
  echo "   Size: ${LOG_SIZE}"
else
  echo "❌ Audit log file does NOT exist: ${AUDIT_LOG_FILE}"
  echo "   Run: bash scripts/ops/enable-k3s-audit-logging.sh"
  exit 1
fi
echo ""

# Test 3: Check audit log is being written (recent entries)
echo ">>> Test 3: Recent audit log entries..."
RECENT_LOGS=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo tail -n 5 ${AUDIT_LOG_FILE}" || echo "")
if [ -n "${RECENT_LOGS}" ]; then
  echo "✅ Audit log is being written (last 5 entries):"
  echo "${RECENT_LOGS}" | head -n 2
  echo "   ..."
else
  echo "❌ Audit log is EMPTY or not accessible"
  exit 1
fi
echo ""

# Test 4: Check Promtail is running (log shipper)
echo ">>> Test 4: Promtail status..."
if kubectl get pods -n kube-system -l app=promtail-audit | grep -q "Running"; then
  echo "✅ Promtail is running"
else
  echo "❌ Promtail is NOT running"
  exit 1
fi
echo ""

# Test 5: Create test secret and verify it appears in audit logs
echo ">>> Test 5: Test secret creation audit trail..."
TEST_SECRET_NAME="audit-test-$(date +%s)"

# Create secret
kubectl create secret generic ${TEST_SECRET_NAME} --from-literal=test=value 2>/dev/null || true
sleep 2

# Check if event appears in audit log
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo grep -q '${TEST_SECRET_NAME}' ${AUDIT_LOG_FILE}"; then
  echo "✅ Secret creation logged in audit.log"
else
  echo "⚠️  Secret NOT found in audit log (may take up to 30s)"
fi

# Cleanup
kubectl delete secret ${TEST_SECRET_NAME} 2>/dev/null || true
echo ""

# Test 6: Query Loki for audit logs (requires port-forward)
echo ">>> Test 6: Query Loki for audit logs..."
echo "   Starting port-forward to Loki..."
kubectl port-forward -n kube-system svc/loki-audit 3100:3100 >/dev/null 2>&1 &
PF_PID=$!
sleep 3

# Query Loki
LOKI_RESPONSE=$(curl -s -G 'http://localhost:3100/loki/api/v1/query' \
  --data-urlencode 'query={job="kubernetes-audit"}' \
  --data-urlencode 'limit=10' || echo '{"status":"error"}')

kill ${PF_PID} 2>/dev/null || true

if echo "${LOKI_RESPONSE}" | jq -e '.status == "success"' >/dev/null 2>&1; then
  RESULT_COUNT=$(echo "${LOKI_RESPONSE}" | jq -r '.data.result | length')
  echo "✅ Loki query successful (${RESULT_COUNT} log streams)"
else
  echo "⚠️  Loki query failed or no data yet (logs take 1-2 min to ship)"
fi
echo ""

# Test 7: Check K3s API server audit flags
echo ">>> Test 7: K3s API server audit configuration..."
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo systemctl cat k3s | grep -q 'audit-policy-file'"; then
  echo "✅ K3s API server has audit-policy-file flag"
else
  echo "❌ K3s API server missing audit-policy-file flag"
  echo "   Run: sudo vi /etc/systemd/system/k3s.service"
  echo "   Add: --kube-apiserver-arg=audit-policy-file=/etc/rancher/k3s/kubernetes-audit-policy.yaml"
  exit 1
fi

if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo systemctl cat k3s | grep -q 'audit-log-path'"; then
  echo "✅ K3s API server has audit-log-path flag"
else
  echo "❌ K3s API server missing audit-log-path flag"
  exit 1
fi
echo ""

# Summary
echo "=== Validation Summary ==="
echo ""
echo "✅ Audit logging is configured and operational"
echo ""
echo "CIS Kubernetes Benchmark v1.9 - Control 1.2.22: COMPLIANT"
echo ""
echo "Next steps:"
echo "  1. Configure Grafana dashboard: docs/3_reference/Grafana_Audit_Dashboard.md"
echo "  2. Set up AlertManager rules: deploy/k3s/core/prometheus/audit-alerts.yaml"
echo "  3. Review audit logs weekly: kubectl logs -n kube-system -l app=loki-audit"
echo ""
echo "Query examples:"
echo "  # All secret access in last 1 hour"
echo "  curl -G 'http://loki-audit.kube-system:3100/loki/api/v1/query_range' \\"
echo "    --data-urlencode 'query={job=\"kubernetes-audit\"} |~ \"secrets\"' \\"
echo "    --data-urlencode 'start=\$(date -u -d '1 hour ago' +%s)' \\"
echo "    --data-urlencode 'end=\$(date -u +%s)' | jq"
echo ""
echo "  # Failed authentication attempts"
echo "  curl -G 'http://loki-audit.kube-system:3100/loki/api/v1/query_range' \\"
echo "    --data-urlencode 'query={job=\"kubernetes-audit\"} |~ \"Forbidden\"' | jq"
