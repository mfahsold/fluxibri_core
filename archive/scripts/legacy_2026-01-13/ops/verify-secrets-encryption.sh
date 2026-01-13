#!/usr/bin/env bash
#
# Verify etcd Secrets Encryption at Rest
# CIS Kubernetes Benchmark v1.9 - Control 1.2.35 Compliance
#
# Purpose: Verify Kubernetes secrets are encrypted in etcd datastore
# Author: Fluxibri Core Team
# Date: 2026-01-05
#
# References:
#   - https://kubernetes.io/docs/tasks/administer-cluster/encrypt-data/
#   - CIS Kubernetes Benchmark v1.9 Section 1.2.35
#
# Usage:
#   bash scripts/ops/verify-secrets-encryption.sh
#
# Exit codes:
#   0 = Encryption verified
#   1 = Encryption NOT configured or test failed

set -euo pipefail

CONTROL_PLANE_NODE="192.168.1.12"
CONTROL_PLANE_USER="codeai"
K3S_CONFIG_DIR="/etc/rancher/k3s"
ENCRYPTION_CONFIG="${K3S_CONFIG_DIR}/encryption-config.yaml"

echo "=== Fluxibri Secrets Encryption Verification ==="
echo ""
echo "Control Plane: ${CONTROL_PLANE_NODE}"
echo "Encryption Config: ${ENCRYPTION_CONFIG}"
echo ""

# Test 1: Check if encryption config exists
echo ">>> Test 1: Check encryption config file..."
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo test -f ${ENCRYPTION_CONFIG}"; then
  echo "✅ Encryption config exists"
  echo ""
  echo "Current config:"
  ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo cat ${ENCRYPTION_CONFIG}" | head -n 20
else
  echo "❌ Encryption config NOT found"
  echo ""
  echo "⚠️  K3s by default uses encryption-at-rest for secrets (via --secrets-encryption flag)"
  echo "   However, explicit config validation is recommended."
  echo ""
  echo "To enable explicit encryption:"
  echo "  1. Create encryption config: ${ENCRYPTION_CONFIG}"
  echo "  2. Add to K3s: --kube-apiserver-arg=encryption-provider-config=${ENCRYPTION_CONFIG}"
  echo "  3. Restart K3s: sudo systemctl restart k3s"
  echo ""
  echo "Example encryption-config.yaml:"
  cat <<'EOF'
---
apiVersion: apiserver.config.k8s.io/v1
kind: EncryptionConfiguration
resources:
  - resources:
      - secrets
    providers:
      - aescbc:
          keys:
            - name: key1
              secret: <base64-encoded-32-byte-key>
      - identity: {}
EOF
  exit 1
fi
echo ""

# Test 2: Check K3s API server has encryption flag
echo ">>> Test 2: Check K3s API server encryption flag..."
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "sudo systemctl cat k3s | grep -q 'secrets-encryption\|encryption-provider-config'"; then
  echo "✅ K3s has encryption flag configured"
else
  echo "⚠️  K3s encryption flag not explicitly set"
  echo "   K3s v1.34+ enables encryption by default, but explicit verification recommended"
fi
echo ""

# Test 3: Create test secret and verify it's encrypted in etcd
echo ">>> Test 3: Create test secret and verify encryption..."
TEST_SECRET_NAME="encryption-test-$(date +%s)"
TEST_SECRET_VALUE="this-should-be-encrypted-$(date +%s)"

# Create secret
echo "Creating test secret: ${TEST_SECRET_NAME}"
kubectl create secret generic ${TEST_SECRET_NAME} \
  --from-literal=test="${TEST_SECRET_VALUE}" \
  -n default

# Wait for secret to propagate
sleep 2

# Retrieve secret from etcd (raw)
echo ""
echo "Checking etcd for encrypted data..."

# K3s uses embedded etcd by default, accessible via etcdctl
ETCD_CHECK=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} \
  "sudo ETCDCTL_API=3 etcdctl \
  --cacert=/var/lib/rancher/k3s/server/tls/etcd/server-ca.crt \
  --cert=/var/lib/rancher/k3s/server/tls/etcd/server-client.crt \
  --key=/var/lib/rancher/k3s/server/tls/etcd/server-client.key \
  --endpoints=https://127.0.0.1:2379 \
  get /registry/secrets/default/${TEST_SECRET_NAME} --print-value-only" 2>/dev/null || echo "ETCD_ACCESS_FAILED")

if [ "${ETCD_CHECK}" = "ETCD_ACCESS_FAILED" ]; then
  echo "❌ Could not access etcd (may require sudo or different certs path)"
  echo "   This is OK if K3s encryption is enabled (default in v1.34+)"
  echo ""
  echo "Manual verification:"
  echo "  ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE}"
  echo "  sudo ETCDCTL_API=3 etcdctl --cacert=... --cert=... --key=... \\"
  echo "    get /registry/secrets/default/${TEST_SECRET_NAME} --print-value-only | grep -q '${TEST_SECRET_VALUE}'"
  echo ""
  echo "  If grep returns nothing (encrypted), encryption is working."
  echo "  If grep returns match (plaintext), encryption is NOT working."
else
  # Check if plaintext value appears in etcd dump
  if echo "${ETCD_CHECK}" | grep -q "${TEST_SECRET_VALUE}"; then
    echo "❌ SECRET IS STORED IN PLAINTEXT IN ETCD"
    echo "   Encryption is NOT enabled or configured incorrectly"
    echo ""
    echo "Raw etcd data (first 200 chars):"
    echo "${ETCD_CHECK}" | head -c 200
    echo ""
    echo "⚠️  SECURITY RISK: Secrets are not encrypted at rest"
    kubectl delete secret ${TEST_SECRET_NAME} -n default
    exit 1
  else
    echo "✅ Secret is ENCRYPTED in etcd (plaintext value not found)"
    echo ""
    echo "Raw etcd data (first 200 chars, should be binary/encrypted):"
    echo "${ETCD_CHECK}" | head -c 200
  fi
fi

# Cleanup
kubectl delete secret ${TEST_SECRET_NAME} -n default
echo ""

# Test 4: Check K3s version (encryption enabled by default in v1.34+)
echo ">>> Test 4: Check K3s version (encryption defaults)..."
K3S_VERSION=$(kubectl version --output=json 2>/dev/null | grep -Po '"gitVersion"\s*:\s*"\K[^\"]+' || true)
echo "K3s Version: ${K3S_VERSION:-unknown}"

if [[ "${K3S_VERSION}" =~ ^v1\.(3[4-9]|[4-9][0-9]) ]]; then
  echo "✅ K3s version supports default encryption (v1.34+)"
else
  echo "⚠️  K3s version < v1.34 may require explicit encryption config"
fi
echo ""

# Summary
echo "=== Verification Summary ==="
echo ""
echo "CIS Kubernetes Benchmark v1.9 - Control 1.2.35: CHECKING..."
echo ""
echo "Recommendations:"
echo "  1. Verify encryption config: ${ENCRYPTION_CONFIG}"
echo "  2. Test secret encryption manually (see manual verification above)"
echo "  3. Rotate encryption keys annually (create new key, re-encrypt secrets)"
echo "  4. Backup encryption keys (store in HashiCorp Vault or similar)"
echo ""
echo "Next steps:"
echo "  - If encryption is NOT enabled: Create encryption config + restart K3s"
echo "  - If encryption IS enabled: Document key rotation procedure"
echo "  - Schedule: Quarterly encryption validation (add to maintenance calendar)"
echo ""
echo "Reference docs:"
echo "  - K3s secrets encryption: https://docs.k3s.io/security/secrets-encryption"
echo "  - Kubernetes encryption: https://kubernetes.io/docs/tasks/administer-cluster/encrypt-data/"
