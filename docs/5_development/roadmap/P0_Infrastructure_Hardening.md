---
title: "P0 Infrastructure Hardening Deployment Guide"
summary: "Deploy audit logging, verify secrets encryption, test backup restoration - CIS 1.2.22 + 1.2.35 compliance"
updated: 2026-01-05
---

# P0 Infrastructure Hardening Deployment

**Goal:** Upgrade cluster from 92/100 to 95/100 CIS Kubernetes Benchmark score

**Timeline:** Week 1-2 (5-10 hours total)

**Prerequisites:**
- SSH access to control plane node (<CONTROL_PLANE_IP>)
- kubectl configured
- sudo privileges on control plane

---

## Phase 1: Kubernetes Audit Logging (CIS 1.2.22)

**Estimated Time:** 2-3 hours

### Step 1: Deploy Loki Audit Backend

```bash
# Deploy Loki + Promtail + audit policy
kubectl apply -k deploy/k3s/core/audit/

# Wait for Loki to be ready
kubectl wait --for=condition=ready pod -l app=loki-audit -n kube-system --timeout=120s
```

**Expected Output:**
```
configmap/kubernetes-audit-policy created
persistentvolumeclaim/audit-logs created
statefulset.apps/loki-audit created
service/loki-audit created
configmap/loki-audit-config created
daemonset.apps/promtail-audit created
serviceaccount/promtail-audit created
clusterrole.rbac.authorization.k8s.io/promtail-audit created
clusterrolebinding.rbac.authorization.k8s.io/promtail-audit created
```

---

### Step 2: Configure K3s API Server (Manual)

```bash
# Run automated setup script
bash scripts/ops/enable-k3s-audit-logging.sh
```

**Follow manual steps in script output:**

1. SSH to control plane:
   ```bash
   ssh <user>@<CONTROL_PLANE_IP>
   ```

2. Edit K3s service:
   ```bash
   sudo vi /etc/systemd/system/k3s.service
   ```

3. Add audit flags to `ExecStart` line:
   ```
   ExecStart=/usr/local/bin/k3s server \
     --kube-apiserver-arg=audit-policy-file=/etc/rancher/k3s/kubernetes-audit-policy.yaml \
     --kube-apiserver-arg=audit-log-path=/var/log/kubernetes/audit.log \
     --kube-apiserver-arg=audit-log-maxage=15 \
     --kube-apiserver-arg=audit-log-maxbackup=10 \
     --kube-apiserver-arg=audit-log-maxsize=100 \
     <existing flags>
   ```

4. Reload and restart K3s:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl restart k3s
   ```

5. Verify K3s running:
   ```bash
   sudo systemctl status k3s
   ```

6. Check audit logs being written:
   ```bash
   sudo tail -f /var/log/kubernetes/audit.log
   ```

---

### Step 3: Validate Audit Logging

```bash
# Run automated validation
bash scripts/ops/validate-audit-logging.sh
```

**Expected Output:**
```
=== Fluxibri Audit Logging Validation ===

>>> Test 1: Loki deployment status...
✅ Loki is running

>>> Test 2: Audit log file existence...
✅ Audit log file exists: /var/log/kubernetes/audit.log
   Size: 150M

>>> Test 3: Recent audit log entries...
✅ Audit log is being written (last 5 entries):
{"kind":"Event","apiVersion":"audit.k8s.io/v1",...}
...

>>> Test 4: Promtail status...
✅ Promtail is running

>>> Test 5: Test secret creation audit trail...
✅ Secret creation logged in audit.log

>>> Test 6: Query Loki for audit logs...
✅ Loki query successful (4 log streams)

>>> Test 7: K3s API server audit configuration...
✅ K3s API server has audit-policy-file flag
✅ K3s API server has audit-log-path flag

=== Validation Summary ===

✅ Audit logging is configured and operational

CIS Kubernetes Benchmark v1.9 - Control 1.2.22: COMPLIANT
```

---

### Step 4: Configure Grafana Dashboard (Optional)

1. Port-forward Grafana:
   ```bash
   kubectl port-forward -n monitoring svc/grafana 3000:3000
   ```

2. Open http://localhost:3000

3. Add Loki data source:
   - Configuration → Data Sources → Add data source
   - Select "Loki"
   - URL: `http://loki-audit.kube-system.svc.cluster.local:3100`
   - Save & Test

4. Create dashboard:
   - Create → Dashboard → Add Query
   - Data source: Loki-Audit
   - Query: `{job="kubernetes-audit"}`
   - Visualize

---

## Phase 2: Secrets Encryption Verification (CIS 1.2.35)

**Estimated Time:** 1-2 hours

### Step 1: Verify K3s Encryption Enabled

```bash
# Run automated verification
bash scripts/ops/verify-secrets-encryption.sh
```

**Expected Output (K3s v1.34+):**
```
=== Fluxibri Secrets Encryption Verification ===

>>> Test 1: Check encryption config file...
⚠️  K3s by default uses encryption-at-rest for secrets (via --secrets-encryption flag)
   However, explicit config validation is recommended.

>>> Test 2: Check K3s API server encryption flag...
✅ K3s has encryption flag configured

>>> Test 3: Create test secret and verify encryption...
✅ Secret is ENCRYPTED in etcd (plaintext value not found)

>>> Test 4: Check K3s version (encryption defaults)...
K3s Version: v1.34.3+k3s1
✅ K3s version supports default encryption (v1.34+)

CIS Kubernetes Benchmark v1.9 - Control 1.2.35: CHECKING...
```

---

### Step 2: (Optional) Explicit Encryption Configuration

**Only if you want full control over encryption providers (e.g., AWS KMS).**

See detailed guide: [docs/3_reference/Secrets_Encryption_Guide.md](../3_reference/Secrets_Encryption_Guide.md)

**Quick setup:**

1. Generate encryption key:
   ```bash
   head -c 32 /dev/urandom | base64
   ```

2. Create encryption config on control plane:
   ```bash
   ssh <user>@<CONTROL_PLANE_IP>
   sudo vi /etc/rancher/k3s/encryption-config.yaml
   ```

3. Add configuration (see guide for full YAML)

4. Update K3s flag:
   ```bash
   sudo vi /etc/systemd/system/k3s.service
   # Add: --kube-apiserver-arg=encryption-provider-config=/etc/rancher/k3s/encryption-config.yaml
   ```

5. Restart K3s:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl restart k3s
   ```

6. Re-encrypt existing secrets:
   ```bash
   kubectl get secrets --all-namespaces -o json | kubectl replace -f -
   ```

---

## Phase 3: Automated Backup Restoration Testing (P0)

**Estimated Time:** 2-3 hours

### Step 1: Deploy Monthly DR Drill CronJob

```bash
# Deploy automated test CronJob
kubectl apply -f deploy/k3s/iac/backup-restore-test-cronjob.yaml
```

**Expected Output:**
```
cronjob.batch/backup-restore-test created
serviceaccount/backup-restore-test created
clusterrole.rbac.authorization.k8s.io/backup-restore-test created
clusterrolebinding.rbac.authorization.k8s.io/backup-restore-test created
```

**Verify CronJob:**
```bash
kubectl get cronjobs -n kube-system | grep backup-restore-test
```

**Schedule:** First Sunday of each month at 02:00 UTC

---

### Step 2: Manual Test (One-Time Verification)

```bash
# Run manual test (dry-run)
bash scripts/ops/test-backup-restore.sh
```

**Expected Output:**
```
=== Fluxibri Backup Restoration Test ===

Mode: DRY-RUN
Start Time: 2026-01-05 14:30:00 UTC

>>> Test 1: Verify backup volume...
✅ Backup directory exists: /mnt/hetzner-backups
   Size: 25G

>>> Test 2: Find latest backup...
✅ Latest backup: cluster-backup-20260105_0200.tar.gz
   Created: 20260105
   Age: 12 hours

>>> Test 3: Download backup for inspection...
✅ Backup downloaded

>>> Test 4: Inspect backup contents...
   ✅ secrets-backup.yaml (450 lines)
   ✅ configmaps-backup.yaml (320 lines)
   ✅ deployments-backup.yaml (680 lines)
   ✅ services-backup.yaml (120 lines)

>>> Test 5: Test restore to temporary namespace...
   Created test namespace: backup-restore-test-1736089800
   Testing secrets restore...
   ✅ 15 secrets restorable
   Testing configmaps restore...
   ✅ 22 configmaps restorable
   Skipping actual restore (dry-run only)

>>> Test 6: Verify critical PVCs backed up...
   ✅ prometheus-data backed up
   ✅ grafana-data backed up
   ✅ registry-data backed up
   ⚠️  audit-logs NOT in backup (may not exist)

>>> Test 7: Calculate RTO (Recovery Time Objective)...
   Test Duration: 3 minutes
   Estimated RTO: 9 minutes
   ✅ RTO < 60 minutes (target met)

=== Test Summary ===

✅ DRY-RUN TEST PASSED

Key Metrics:
  - Backup Age: 12 hours (RPO)
  - Test Duration: 3 minutes
  - Estimated RTO: 9 minutes (PASS)
  - Critical PVCs: 4 checked
  - Secrets: 15 restorable
  - ConfigMaps: 22 restorable
```

---

### Step 3: (Optional) Full Restore Test

**⚠️ WARNING: Only run in non-production or maintenance window**

```bash
# Full restore (creates safety backups first)
bash scripts/ops/test-backup-restore.sh --full-restore
```

**After full restore, verify cluster:**
```bash
kubectl get pods -A
kubectl get services -A
bash scripts/ops/health-check.sh  # If exists
```

---

## Verification Checklist

After completing all three phases:

- [ ] **Audit Logging:**
  - [ ] Loki pod running: `kubectl get pods -n kube-system -l app=loki-audit`
  - [ ] Promtail pod running: `kubectl get pods -n kube-system -l app=promtail-audit`
  - [ ] Audit logs flowing: `sudo tail /var/log/kubernetes/audit.log` (on control plane)
  - [ ] Loki queryable: `curl http://loki-audit.kube-system:3100/loki/api/v1/query -G --data-urlencode 'query={job="kubernetes-audit"}'`

- [ ] **Secrets Encryption:**
  - [ ] K3s encryption flag enabled: `ssh <user>@<CONTROL_PLANE_IP> "sudo systemctl cat k3s | grep secrets-encryption"`
  - [ ] Test secret encrypted: `bash scripts/ops/verify-secrets-encryption.sh` passes
  - [ ] Encryption config documented: `docs/3_reference/Secrets_Encryption_Guide.md` exists

- [ ] **Backup Restoration:**
  - [ ] CronJob deployed: `kubectl get cronjobs -n kube-system | grep backup-restore-test`
  - [ ] Manual test passed: `bash scripts/ops/test-backup-restore.sh` exits 0
  - [ ] RTO < 60 minutes: Test output shows estimated RTO
  - [ ] RPO < 24 hours: Latest backup age < 24h

---

## Post-Deployment Actions

### 1. Update CIS Compliance Score

Document new score in `docs/3_reference/CIS_COMPLIANCE_REPORT.md`:

```markdown
## Compliance Score History

| Date       | Score  | Changes                                           |
|------------|--------|---------------------------------------------------|
| 2026-01-05 | 95/100 | ✅ Audit logging (1.2.22), ✅ Encryption verified (1.2.35), ✅ Backup testing automated |
| 2026-01-04 | 92/100 | Initial audit                                     |
```

---

### 2. Schedule Quarterly Reviews

Add to maintenance calendar:

```yaml
Quarterly Reviews (every 3 months):
  - Re-run CIS Kubernetes Benchmark audit
  - Verify audit logs retention (15 days)
  - Test encryption key rotation procedure
  - Review backup restoration RTO/RPO metrics
  - Update documentation if procedures change
```

---

### 3. Set Up AlertManager Rules (Optional)

Create alerts for audit logging failures:

```yaml
# deploy/k3s/core/prometheus/audit-alerts.yaml
groups:
  - name: audit-logging
    rules:
      - alert: AuditLogNotWriting
        expr: |
          (time() - container_fs_write_seconds_total{
            pod=~"k3s-.*",
            device="/var/log/kubernetes"
          }) > 300
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: "Kubernetes audit log not being written"
          description: "Audit log has not been written in 5 minutes"
```

---

## Troubleshooting

### Problem: Loki pod CrashLoopBackOff

**Symptom:** `kubectl get pods -n kube-system -l app=loki-audit` shows CrashLoopBackOff

**Solution:**
```bash
# Check logs
kubectl logs -n kube-system -l app=loki-audit

# Common issue: PVC not provisioned
kubectl get pvc -n kube-system audit-logs

# If PVC pending, check storage class
kubectl get storageclass

# If local-path not default, patch:
kubectl patch storageclass local-path -p '{"metadata":{"annotations":{"storageclass.kubernetes.io/is-default-class":"true"}}}'
```

---

### Problem: Audit logs not appearing in Loki

**Symptom:** `verify-audit-logging.sh` Test 6 fails

**Solution:**
```bash
# Check Promtail logs
kubectl logs -n kube-system -l app=promtail-audit

# Verify audit log file accessible
ssh <user>@<CONTROL_PLANE_IP> "sudo ls -lh /var/log/kubernetes/audit.log"

# Check Promtail volume mount
kubectl get daemonset promtail-audit -n kube-system -o yaml | grep -A5 volumeMounts
```

---

### Problem: Backup restoration test fails (no backups found)

**Symptom:** `test-backup-restore.sh` Test 2 fails

**Solution:**
```bash
# Verify Hetzner volume mounted
ssh <user>@<CONTROL_PLANE_IP> "df -h | grep hetzner"

# Check backup CronJob ran
kubectl get cronjobs -n kube-system

# Manually trigger backup
kubectl create job --from=cronjob/cluster-backup manual-backup-$(date +%s) -n kube-system
```

---

## Success Metrics

After completing P0 infrastructure hardening:

| Metric | Before | After | Target |
|--------|--------|-------|--------|
| CIS Score | 92/100 | 95/100 | 95/100 ✅ |
| Audit Logging | ❌ None | ✅ Loki (15d) | Enabled ✅ |
| Secrets Encryption | ⚠️ Unverified | ✅ Verified | Verified ✅ |
| Backup Testing | ❌ Manual | ✅ Automated (monthly) | Automated ✅ |
| RTO | Unknown | 9 minutes | < 60 min ✅ |
| RPO | Unknown | 12 hours | < 24 hours ✅ |

---

## Next Steps: P1 Infrastructure (Week 3-4)

After P0 completion, proceed to P1 tasks:

1. **PodDisruptionBudgets:** Deploy for critical services
2. **Capacity Planning:** Prometheus forecasting queries
3. **Advanced Monitoring:** AlertManager rules

See: `docs/6_business/Q1_2026_INFRASTRUCTURE_CONTENT_ROADMAP.md`

---

**Completion Time:** 5-10 hours (depending on manual steps)
**Validation:** Run all validation scripts, check metrics
**Documentation:** Update CHANGELOG.md, CIS compliance report
