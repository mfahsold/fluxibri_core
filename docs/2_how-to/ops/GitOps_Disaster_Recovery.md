---
title: "GitOps Disaster Recovery Guide"
summary: "Cluster recreation from Git repository with minimal data loss - optimized for idempotent infrastructure"
updated: 2026-03-09
---

# GitOps Disaster Recovery Guide

**Philosophy:** Infrastructure as Code = cluster shape is reproducible, but the active control-plane/user mapping still comes from `deploy/k3s/config-global.yaml`.

---

## Recovery Time Objectives (RTO)

| Scenario | RTO | RPO | Data Loss |
|----------|-----|-----|-----------|
| **Single Node Failure** | 0 min | 0 | None (K8s auto-recovery) |
| **Control Plane Failure** | 15 min | 0 | None (rebuild from Git) |
| **Total Cluster Loss** | 60 min | 24h | Metrics, Logs (acceptable) |
| **Data Corruption** | 30 min | 0 | None (Secrets backup) |

---

## What's in Git (100% Recoverable)

```
deploy/k3s/
├── core/          → Monitoring, Registry, Networking
├── apps/          → User applications
├── llama-box/           → Inference stack
├── security/      → NetworkPolicies, RBAC, Quotas
└── iac/           → Automation (Backup CronJobs, Baselines)
```

**Recovery:** `git pull && kubectl apply -k deploy/k3s/`

---

## What's NOT in Git (Needs Backup)

### 1. Secrets (15 total)
**Backup:** Daily export to encrypted file
**Recovery Time:** 5 minutes (restore from backup)

```bash
# Backup (automated via secrets-backup CronJob)
kubectl get secrets -A -o yaml > /backups/secrets-$(date +%Y%m%d).yaml

# Restore
kubectl apply -f /backups/secrets-20260106.yaml
```

### 2. Registry Images (60Gi)
**Backup:** Optional (can rebuild from source)
**Recovery Time:** 2 hours (rebuild multi-arch images)

**Option A: No Backup (Rebuild from Source)**
```bash
# Rebuild all images from Git
cd /home/<user>/fluxibri_core
bash scripts/build-example-multiarch.sh llama-box latest
bash scripts/build-example-multiarch.sh pxltshirt v2.0.0
```

**Option B: Backup Registry PVC**
```bash
# Manual registry backup (if needed)
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry > /backups/registry-$(date +%Y%m%d).tar.gz
```

### 3. Prometheus Metrics (30Gi)
**Backup:** None (ephemeral, rebuild over time)
**Recovery Time:** 0 (start fresh)
**Data Loss:** Acceptable (metrics rebuild over 15 days)

### 4. Grafana Dashboards (5Gi)
**Backup:** Export to Git (RECOMMENDED)
**Recovery Time:** 5 minutes

```bash
# Export dashboards to Git (should be automated)
kubectl exec -n monitoring deployment/grafana -- \
  grafana-cli admin export-dashboards > deploy/k3s/monitoring/dashboards.json

git add deploy/k3s/monitoring/dashboards.json
git commit -m "chore: export Grafana dashboards"
git push
```

### 5. Netbird VPN State (5Gi)
**Backup:** Database dump
**Recovery Time:** 10 minutes

```bash
# Backup Netbird Postgres
kubectl exec -n netbird-system deployment/netbird-postgres -- \
  pg_dump -U netbird > /backups/netbird-$(date +%Y%m%d).sql
```

---

## Complete Disaster Recovery Procedure

### Scenario: Total Cluster Loss (Hardware Failure, Ransomware, etc.)

**Assumption:** Private Git repository is intact and accessible

#### Step 1: Rebuild K3s Cluster (20 minutes)

```bash
# 1. Fresh OS install or rebuilt host access on the current control plane
ssh codeai@192.168.1.12

# 2. Install K3s control plane
curl -sfL https://get.k3s.io | sh -s - server --cluster-init

# 3. Get join token
sudo cat /var/lib/rancher/k3s/server/node-token

# 4. Join worker nodes (parallel, using current active IPs/users from config-global.yaml)
for NODE in 192.168.1.179 192.168.1.37 192.168.1.157 192.168.1.219 192.168.1.237; do
  ssh codeai@"$NODE" "curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.12:6443 K3S_TOKEN=<token> sh -s - agent" &
done
ssh codeaijetson@192.168.1.105 "curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.12:6443 K3S_TOKEN=<token> sh -s - agent"

# 5. Verify cluster
kubectl get nodes
# All 7 nodes Ready
```

#### Step 2: Deploy Infrastructure from Git (15 minutes)

```bash
# 1. Clone private Git repository
git clone https://github.com/yourorg/fluxibri_core.git
cd fluxibri_core

# 1.5 Re-apply canonical node labels / baseline checks
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml

# 2. Deploy core infrastructure (order matters!)
kubectl apply -k deploy/k3s/security/       # Namespaces, RBAC, Quotas
kubectl apply -k deploy/k3s/core/registry/  # Local registry first
kubectl apply -k deploy/k3s/core/           # Monitoring, networking
kubectl apply -k deploy/k3s/llama-box/      # LLM inference stack (llama.cpp/llama-box)
kubectl apply -k deploy/k3s/apps/           # User applications

# 3. Wait for critical services
kubectl wait --for=condition=available deployment/registry -n registry --timeout=300s
kubectl wait --for=condition=available deployment/traefik -n kube-system --timeout=300s
```

#### Step 3: Restore Secrets (5 minutes)

```bash
# 1. Restore secrets from backup
kubectl apply -f /backups/secrets-20260106.yaml

# 2. Verify critical secrets
kubectl get secrets -A | grep -E "tls|password|token"

# 3. Restart services that need secrets
kubectl rollout restart deployment/grafana -n monitoring
kubectl rollout restart deployment/netbird-management -n netbird-system
```

#### Step 4: Rebuild Registry Images (Optional, 2 hours)

```bash
# If no registry backup, rebuild images from source
cd /home/codeai/fluxibri_core

# Rebuild critical images
bash scripts/build-example-multiarch.sh llama-box v2.0.0
bash scripts/build-example-multiarch.sh pxltshirt v2.0.0

# Verify images in registry
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog
```

#### Step 5: Verify Cluster Health (10 minutes)

```bash
# 1. Check all nodes
kubectl get nodes
# All 7 nodes Ready

# 2. Check all pods
kubectl get pods -A
# No CrashLoopBackOff or ImagePullBackOff

# 3. Test ingress
curl https://grafana.fluxibri.lan
curl https://prometheus.fluxibri.lan

# 4. Check monitoring
kubectl port-forward -n monitoring svc/prometheus 9090:9090 &
curl http://localhost:9090/api/v1/query?query=up

# 5. Check resource usage
kubectl top nodes
kubectl top pods -A
```

---

## Backup Automation (Minimal)

### Daily Secrets Backup (CRITICAL)

```bash
# Deploy secrets backup CronJob
kubectl apply -f deploy/k3s/iac/gitops-backup.yaml

# Verify backup runs
kubectl get cronjobs -n kube-system
kubectl logs -n kube-system job/secrets-backup-<timestamp>
```

### Weekly Grafana Dashboard Export (RECOMMENDED)

```bash
# Add to crontab on control plane node
0 4 * * 0 kubectl exec -n monitoring deployment/grafana -- \
  grafana-cli admin export-dashboards > /tmp/dashboards.json && \
  cd /home/<user>/fluxibri_core && \
  cp /tmp/dashboards.json deploy/k3s/monitoring/ && \
  git add deploy/k3s/monitoring/dashboards.json && \
  git commit -m "chore: weekly Grafana dashboard backup" && \
  git push
```

---

## What We Don't Back Up (By Design)

### 1. Prometheus Metrics (30Gi)
**Reason:** Ephemeral, rebuilds over time
**Acceptable Loss:** 15 days of metrics history
**Recovery:** Fresh Prometheus starts scraping immediately

### 2. Loki Logs (10Gi)
**Reason:** Logs are for troubleshooting, not long-term storage
**Acceptable Loss:** 7 days of logs
**Recovery:** Promtail restarts log collection

### 3. Pod State, Node Registrations
**Reason:** Kubernetes manages this automatically
**Acceptable Loss:** None (auto-recovery)

### 4. Container Images (60Gi)
**Reason:** Rebuildable from Git in 2 hours
**Acceptable Loss:** Build time
**Alternative:** Backup registry PVC if rebuild time unacceptable

---

## Testing Disaster Recovery

### Monthly DR Drill (30 minutes)

```bash
# 1. Simulate cluster failure (DON'T RUN IN PRODUCTION!)
kubectl delete all --all -A --force --grace-period=0

# 2. Restore from Git
kubectl apply -k deploy/k3s/security/
kubectl apply -k deploy/k3s/core/
kubectl apply -k deploy/k3s/llama-box/
kubectl apply -k deploy/k3s/apps/

# 3. Restore secrets
kubectl apply -f /backups/secrets-latest.yaml

# 4. Verify recovery time
# Target: < 30 minutes to full operational
```

---

## Backup Storage Locations

### Option 1: Control Plane Node (Current)
```
Location: /var/backups/fluxibri/
Retention: 7 days
Pros: Simple, fast
Cons: Lost if control plane fails
```

### Option 2: NFS Share (RECOMMENDED)
```
Location: <backup-host>:/mnt/backups/
Retention: 30 days
Pros: Survives node failure
Cons: Requires NFS setup
```

### Option 3: Cloud Storage (Production)
```
Location: S3/Backblaze B2
Retention: 90 days
Pros: Off-site, durable
Cons: Egress costs, complexity
```

---

## Key Insights (GitOps Approach)

✅ **Cluster is disposable** - Full rebuild in 60 minutes
✅ **Git is source of truth** - 95% of cluster config
✅ **Minimal backup footprint** - Only 15 secrets + optional PVCs
✅ **Fast recovery** - No massive etcd restores
✅ **Testable** - DR drills don't affect production

❌ **Don't backup:**
- Deployments, Services, Ingress (in Git)
- NetworkPolicies, Quotas (in Git)
- Metrics, Logs (ephemeral)
- Pod state (auto-recovery)

✅ **Do backup:**
- Secrets (15 files, ~100KB)
- Grafana dashboards (export to Git)
- Netbird VPN state (5Gi database)
- Registry images (optional, 60Gi)

---

## Comparison: Traditional vs GitOps Backup

| Aspect | Traditional Backup | GitOps Backup |
|--------|-------------------|---------------|
| **Backup Size** | 200Gi (full etcd) | 100KB (secrets only) |
| **Backup Time** | 30 min | 1 min |
| **Restore Time** | 2 hours | 30 min |
| **Storage Cost** | $50/month | $1/month |
| **Complexity** | High (Velero, storage) | Low (kubectl export) |
| **Testability** | Hard (affects prod) | Easy (rebuild anytime) |

---

## Recommended Next Steps

1. ✅ **Keep secrets backup** (deploy/k3s/iac/gitops-backup.yaml)
2. ✅ **Export Grafana dashboards to Git** (weekly cron)
3. ⚠️ **Skip full etcd backups** (not needed for GitOps)
4. ⚠️ **Skip PVC snapshots** (rebuild acceptable)
5. ✅ **Test DR procedure** (monthly drill)

---

## Emergency Contacts

**Cluster Admin:** <user>@fluxibri.lan
**Git Repository:** https://github.com/yourorg/fluxibri_core (private)
**Backup Location:** /var/backups/fluxibri/ (control plane node)

**Recovery Hotline:** Document this internally
**Escalation:** Document your escalation path

---

**Last Updated:** 2026-01-06
**Tested:** Not yet (schedule first DR drill)
**Next Review:** 2026-02-06
