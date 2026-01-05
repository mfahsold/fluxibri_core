#!/usr/bin/env bash
#
# Enable Kubernetes Audit Logging on K3s Control Plane
# CIS Kubernetes Benchmark v1.9 - Control 1.2.22 Compliance
#
# Purpose: Configure K3s API server to write audit logs, deploy Loki backend
# Author: Fluxibri Core Team
# Date: 2026-01-05
# Reference: https://docs.k3s.io/security/hardening-guide#kubernetes-runtime-pod-security
#
# Usage:
#   bash scripts/ops/enable-k3s-audit-logging.sh
#
# Prerequisites:
#   - SSH access to control plane node (192.168.1.12)
#   - kubectl configured
#   - sudo privileges on control plane

set -euo pipefail

# Configuration
CONTROL_PLANE_NODE="192.168.1.12"
CONTROL_PLANE_USER="codeai"
K3S_CONFIG_DIR="/etc/rancher/k3s"
AUDIT_POLICY_FILE="${K3S_CONFIG_DIR}/kubernetes-audit-policy.yaml"
AUDIT_LOG_DIR="/var/log/kubernetes"
AUDIT_LOG_FILE="${AUDIT_LOG_DIR}/audit.log"

echo "=== Fluxibri K3s Audit Logging Setup ==="
echo ""
echo "Control Plane: ${CONTROL_PLANE_NODE}"
echo "Audit Policy: ${AUDIT_POLICY_FILE}"
echo "Audit Log: ${AUDIT_LOG_FILE}"
echo ""

# Step 1: Deploy Loki audit backend
echo ">>> Step 1: Deploying Loki audit backend..."
kubectl apply -k deploy/k3s/core/audit/
echo "✅ Loki deployed"
echo ""

# Step 2: Wait for Loki to be ready
echo ">>> Step 2: Waiting for Loki to be ready..."
kubectl wait --for=condition=ready pod -l app=loki-audit -n kube-system --timeout=120s
echo "✅ Loki ready"
echo ""

# Step 3: Copy audit policy to control plane node
echo ">>> Step 3: Copying audit policy to control plane..."
scp deploy/k3s/core/audit/kubernetes-audit-policy.yaml \
  ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE}:/tmp/kubernetes-audit-policy.yaml

ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo mv /tmp/kubernetes-audit-policy.yaml ${AUDIT_POLICY_FILE}"
ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo chmod 644 ${AUDIT_POLICY_FILE}"
echo "✅ Audit policy copied"
echo ""

# Step 4: Create audit log directory
echo ">>> Step 4: Creating audit log directory..."
ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo mkdir -p ${AUDIT_LOG_DIR}"
ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo chmod 750 ${AUDIT_LOG_DIR}"
echo "✅ Audit log directory created"
echo ""

# Step 5: Configure K3s API server with audit logging
echo ">>> Step 5: Configuring K3s API server..."
echo ""
echo "⚠️  MANUAL STEP REQUIRED:"
echo ""
echo "SSH into control plane node:"
echo "  ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE}"
echo ""
echo "Edit K3s config file:"
echo "  sudo vi /etc/systemd/system/k3s.service"
echo ""
echo "Add these flags to ExecStart line:"
echo "  --kube-apiserver-arg=audit-policy-file=${AUDIT_POLICY_FILE}"
echo "  --kube-apiserver-arg=audit-log-path=${AUDIT_LOG_FILE}"
echo "  --kube-apiserver-arg=audit-log-maxage=15"
echo "  --kube-apiserver-arg=audit-log-maxbackup=10"
echo "  --kube-apiserver-arg=audit-log-maxsize=100"
echo ""
echo "Reload and restart K3s:"
echo "  sudo systemctl daemon-reload"
echo "  sudo systemctl restart k3s"
echo ""
echo "Verify K3s is running:"
echo "  sudo systemctl status k3s"
echo ""
echo "Check audit logs are being written:"
echo "  sudo tail -f ${AUDIT_LOG_FILE}"
echo ""

# Step 6: Deploy Promtail to ship logs to Loki
echo ">>> Step 6: Deploying Promtail log shipper..."
cat <<EOF | kubectl apply -f -
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: promtail-config
  namespace: kube-system
data:
  promtail.yaml: |
    server:
      http_listen_port: 9080
      grpc_listen_port: 0

    positions:
      filename: /tmp/positions.yaml

    clients:
      - url: http://loki-audit.kube-system.svc.cluster.local:3100/loki/api/v1/push

    scrape_configs:
      - job_name: kubernetes-audit-logs
        static_configs:
          - targets:
              - localhost
            labels:
              job: kubernetes-audit
              __path__: /var/log/kubernetes/audit.log
---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: promtail-audit
  namespace: kube-system
  labels:
    app: promtail-audit
spec:
  selector:
    matchLabels:
      app: promtail-audit
  template:
    metadata:
      labels:
        app: promtail-audit
    spec:
      serviceAccountName: promtail-audit
      containers:
      - name: promtail
        image: grafana/promtail:2.9.3
        args:
          - -config.file=/etc/promtail/promtail.yaml
        volumeMounts:
        - name: config
          mountPath: /etc/promtail
        - name: audit-logs
          mountPath: /var/log/kubernetes
          readOnly: true
        resources:
          requests:
            cpu: 50m
            memory: 64Mi
          limits:
            cpu: 200m
            memory: 256Mi
      volumes:
      - name: config
        configMap:
          name: promtail-config
      - name: audit-logs
        hostPath:
          path: /var/log/kubernetes
          type: Directory
      nodeSelector:
        node-role.kubernetes.io/control-plane: "true"
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: promtail-audit
  namespace: kube-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: promtail-audit
rules:
  - apiGroups: [""]
    resources:
      - nodes
      - nodes/proxy
      - services
      - endpoints
      - pods
    verbs: ["get", "watch", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: promtail-audit
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: promtail-audit
subjects:
  - kind: ServiceAccount
    name: promtail-audit
    namespace: kube-system
EOF

echo "✅ Promtail deployed"
echo ""

# Step 7: Validation
echo ">>> Step 7: Validation checklist..."
echo ""
echo "Run these commands to verify audit logging is working:"
echo ""
echo "1. Check Loki is receiving logs:"
echo "   kubectl logs -n kube-system -l app=loki-audit --tail=50"
echo ""
echo "2. Query Loki for recent audit events:"
echo "   kubectl port-forward -n kube-system svc/loki-audit 3100:3100"
echo "   curl -G -s 'http://localhost:3100/loki/api/v1/query' --data-urlencode 'query={job=\"kubernetes-audit\"}' | jq"
echo ""
echo "3. Check Grafana for audit log dashboard:"
echo "   kubectl port-forward -n monitoring svc/grafana 3000:3000"
echo "   Open http://localhost:3000 → Explore → Select Loki-Audit"
echo ""
echo "4. Test with a secret creation (should appear in logs):"
echo "   kubectl create secret generic test-audit --from-literal=key=value"
echo "   kubectl delete secret test-audit"
echo ""

echo "=== Audit Logging Setup Complete ==="
echo ""
echo "Next steps:"
echo "  1. Complete manual K3s restart (see Step 5 above)"
echo "  2. Run validation script: bash scripts/ops/validate-audit-logging.sh"
echo "  3. Configure Grafana dashboard for audit logs"
echo "  4. Set up AlertManager rules for suspicious activity"
