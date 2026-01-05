#!/usr/bin/env bash
#
# Manual Backup Restoration Test
# Purpose: Verify backup restoration procedure works end-to-end
# Author: Fluxibri Core Team
# Date: 2026-01-05
#
# Usage:
#   bash scripts/ops/test-backup-restore.sh [--full-restore]
#
# Options:
#   --full-restore: Perform actual restore (default: dry-run only)
#
# Exit codes:
#   0 = Test passed
#   1 = Test failed

set -euo pipefail

FULL_RESTORE=false
if [ "${1:-}" = "--full-restore" ]; then
  FULL_RESTORE=true
  echo "⚠️  FULL RESTORE MODE ENABLED"
  echo "   This will restore data to production cluster"
  echo ""
  read -p "Are you sure? Type 'yes' to continue: " CONFIRM
  if [ "${CONFIRM}" != "yes" ]; then
    echo "Aborted."
    exit 0
  fi
fi

BACKUP_DIR="/mnt/hetzner-backups"
CONTROL_PLANE_NODE="192.168.1.12"
CONTROL_PLANE_USER="codeai"

echo "=== Fluxibri Backup Restoration Test ==="
echo ""
echo "Mode: $([ ${FULL_RESTORE} = true ] && echo 'FULL RESTORE' || echo 'DRY-RUN')"
echo "Start Time: $(date -u '+%Y-%m-%d %H:%M:%S UTC')"
echo ""

START_TIME=$(date +%s)

# Test 1: Verify Hetzner volume mounted on control plane
echo ">>> Test 1: Verify backup volume..."
if ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "test -d ${BACKUP_DIR}"; then
  echo "✅ Backup directory exists: ${BACKUP_DIR}"
  BACKUP_SIZE=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} "du -sh ${BACKUP_DIR} | cut -f1")
  echo "   Size: ${BACKUP_SIZE}"
else
  echo "❌ Backup directory NOT found: ${BACKUP_DIR}"
  echo "   Run: bash scripts/setup-hetzner-backup.sh"
  exit 1
fi
echo ""

# Test 2: Find latest backup
echo ">>> Test 2: Find latest backup..."
LATEST_BACKUP=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} \
  "ls -t ${BACKUP_DIR}/cluster-backup-*.tar.gz 2>/dev/null | head -n1" || echo "")

if [ -n "${LATEST_BACKUP}" ]; then
  echo "✅ Latest backup: $(basename ${LATEST_BACKUP})"
  
  # Check backup age
  BACKUP_TIMESTAMP=$(basename ${LATEST_BACKUP} | sed 's/cluster-backup-\(.*\)\.tar\.gz/\1/')
  BACKUP_DATE=$(echo ${BACKUP_TIMESTAMP} | cut -d'_' -f1)
  echo "   Created: ${BACKUP_DATE}"
  
  BACKUP_AGE_HOURS=$(ssh ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE} \
    "echo \$(( (\$(date +%s) - \$(stat -c %Y ${LATEST_BACKUP})) / 3600 ))")
  echo "   Age: ${BACKUP_AGE_HOURS} hours"
  
  if [ ${BACKUP_AGE_HOURS} -gt 24 ]; then
    echo "   ⚠️  Backup older than 24 hours (RPO violation)"
  fi
else
  echo "❌ No backups found in ${BACKUP_DIR}"
  exit 1
fi
echo ""

# Test 3: Download backup to local machine
echo ">>> Test 3: Download backup for inspection..."
TEMP_DIR=$(mktemp -d)
echo "   Temp directory: ${TEMP_DIR}"

scp ${CONTROL_PLANE_USER}@${CONTROL_PLANE_NODE}:${LATEST_BACKUP} ${TEMP_DIR}/backup.tar.gz
echo "✅ Backup downloaded"
echo ""

# Test 4: Extract and inspect backup contents
echo ">>> Test 4: Inspect backup contents..."
cd ${TEMP_DIR}
tar -xzf backup.tar.gz

# Check critical files
CRITICAL_FILES=(
  "secrets-backup.yaml"
  "configmaps-backup.yaml"
  "deployments-backup.yaml"
  "services-backup.yaml"
)

for FILE in "${CRITICAL_FILES[@]}"; do
  if [ -f "${FILE}" ]; then
    LINE_COUNT=$(wc -l < ${FILE})
    echo "   ✅ ${FILE} (${LINE_COUNT} lines)"
  else
    echo "   ❌ ${FILE} MISSING"
    exit 1
  fi
done
echo ""

# Test 5: Test restore to test namespace
echo ">>> Test 5: Test restore to temporary namespace..."
TEST_NS="backup-restore-test-$(date +%s)"

kubectl create namespace ${TEST_NS}
echo "   Created test namespace: ${TEST_NS}"

# Restore secrets (dry-run)
echo "   Testing secrets restore..."
SECRET_COUNT=$(kubectl apply -f secrets-backup.yaml -n ${TEST_NS} --dry-run=client | wc -l)
echo "   ✅ ${SECRET_COUNT} secrets restorable"

# Restore configmaps (dry-run)
echo "   Testing configmaps restore..."
CM_COUNT=$(kubectl apply -f configmaps-backup.yaml -n ${TEST_NS} --dry-run=client | wc -l)
echo "   ✅ ${CM_COUNT} configmaps restorable"

# If full restore mode, actually apply
if [ ${FULL_RESTORE} = true ]; then
  echo ""
  echo "   ⚠️  FULL RESTORE: Applying to production..."
  
  # Backup current state first
  echo "   Creating safety backup of current cluster state..."
  kubectl get secrets --all-namespaces -o yaml > ${TEMP_DIR}/current-secrets-backup.yaml
  kubectl get configmaps --all-namespaces -o yaml > ${TEMP_DIR}/current-configmaps-backup.yaml
  
  # Apply restored resources
  kubectl apply -f secrets-backup.yaml
  kubectl apply -f configmaps-backup.yaml
  kubectl apply -f deployments-backup.yaml
  kubectl apply -f services-backup.yaml
  
  echo "   ✅ Full restore completed"
  echo ""
  echo "   Safety backups (rollback if needed):"
  echo "     ${TEMP_DIR}/current-secrets-backup.yaml"
  echo "     ${TEMP_DIR}/current-configmaps-backup.yaml"
else
  echo "   Skipping actual restore (dry-run only)"
fi

# Cleanup test namespace
kubectl delete namespace ${TEST_NS}
echo ""

# Test 6: Verify critical PVCs
echo ">>> Test 6: Verify critical PVCs backed up..."
CRITICAL_PVCS=("prometheus-data" "grafana-data" "registry-data" "audit-logs")

for PVC in "${CRITICAL_PVCS[@]}"; do
  if tar -tzf backup.tar.gz | grep -q "pvc-${PVC}"; then
    echo "   ✅ ${PVC} backed up"
  else
    echo "   ⚠️  ${PVC} NOT in backup (may not exist)"
  fi
done
echo ""

# Test 7: Calculate RTO
echo ">>> Test 7: Calculate RTO (Recovery Time Objective)..."
END_TIME=$(date +%s)
TEST_DURATION_SEC=$((END_TIME - START_TIME))
TEST_DURATION_MIN=$((TEST_DURATION_SEC / 60))

# Estimate full restore time (3x dry-run time)
ESTIMATED_RTO_MIN=$((TEST_DURATION_MIN * 3))

echo "   Test Duration: ${TEST_DURATION_MIN} minutes"
echo "   Estimated RTO: ${ESTIMATED_RTO_MIN} minutes"

if [ ${ESTIMATED_RTO_MIN} -lt 60 ]; then
  echo "   ✅ RTO < 60 minutes (target met)"
  RTO_STATUS="PASS"
else
  echo "   ⚠️  RTO > 60 minutes (optimization needed)"
  RTO_STATUS="WARN"
fi
echo ""

# Cleanup
cd /
rm -rf ${TEMP_DIR}

# Summary
echo "=== Test Summary ==="
echo ""
if [ ${FULL_RESTORE} = true ]; then
  echo "✅ FULL RESTORE COMPLETED"
else
  echo "✅ DRY-RUN TEST PASSED"
fi
echo ""
echo "Key Metrics:"
echo "  - Backup Age: ${BACKUP_AGE_HOURS} hours (RPO)"
echo "  - Test Duration: ${TEST_DURATION_MIN} minutes"
echo "  - Estimated RTO: ${ESTIMATED_RTO_MIN} minutes (${RTO_STATUS})"
echo "  - Critical PVCs: $(echo ${CRITICAL_PVCS[@]} | wc -w) checked"
echo "  - Secrets: ${SECRET_COUNT} restorable"
echo "  - ConfigMaps: ${CM_COUNT} restorable"
echo ""

if [ ${FULL_RESTORE} = true ]; then
  echo "⚠️  IMPORTANT: Verify cluster health after full restore:"
  echo "   kubectl get pods -A"
  echo "   kubectl get services -A"
  echo "   bash scripts/ops/health-check.sh"
fi

echo ""
echo "Next Steps:"
echo "  1. Schedule monthly DR drill: kubectl apply -f deploy/k3s/iac/backup-restore-test-cronjob.yaml"
echo "  2. Document RTO/RPO in: docs/3_reference/Backup_Restore_Guide.md"
echo "  3. Update runbook: docs/2_how-to/DISASTER_RECOVERY.md"
echo ""

if [ "${RTO_STATUS}" = "WARN" ]; then
  echo "⚠️  RTO OPTIMIZATION RECOMMENDATIONS:"
  echo "  - Parallelize restore operations (GNU parallel)"
  echo "  - Use incremental backups (rsync)"
  echo "  - Pre-warm PVCs (don't wait for provisioning)"
  echo "  - Automate critical service restart"
fi

exit 0
