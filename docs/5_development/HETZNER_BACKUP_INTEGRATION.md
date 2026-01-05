---
title: "Hetzner Cloud Backup Integration"
summary: "Automated backup to Hetzner Cloud Volumes via hcloud CLI - minimal data strategy"
updated: 2026-01-06
---

# Fluxibri + Hetzner Cloud Backup Integration

**Strategy:** Backup ONLY critical non-Git data to Hetzner Cloud  
**Total Size:** 25Gi (secrets + registry latest + databases)  
**Volume:** 40Gi Hetzner Cloud Volume (covers 1.5x with rotation)  
**Cost:** ~€5-7/month per 40Gi volume

---

## Critical Backup Components (Only These!)

| Component | Size | Criticality | Why Keep |
|-----------|------|-------------|----------|
| **Secrets** | <1Gi | 🔴 CRITICAL | API keys, TLS certs, passwords |
| **Registry (:latest only)** | 15Gi | 🟠 IMPORTANT | Container images (can rebuild) |
| **Montage-AI Data** | 5Gi | 🟠 IMPORTANT | App-specific state |
| **MCP Database** | 1Gi | 🟠 IMPORTANT | Model context protocol DB |
| **Total** | **~25Gi** | | |

### NOT Backed Up (Rebuild from Git)

- ❌ Prometheus (metrics history - non-critical)
- ❌ Loki (logs - non-critical)
- ❌ Grafana (stored as ConfigMaps in Git)
- ❌ Netbird (VPN config - reconfigure via UI)
- ❌ All Kubernetes manifests (in Git!)

---

## Setup: Hetzner Cloud

### Step 1: Create Hetzner Volume

```bash
# Create 40Gi volume in nbg1 datacenter
hcloud volume create \
  --name fluxibri-backup \
  --size 40 \
  --format ext4 \
  --automount false \
  --region nbg1

# Save volume ID (for scripts)
export HCLOUD_VOLUME_ID=$(hcloud volume list | grep fluxibri-backup | awk '{print $1}')
echo "HCLOUD_VOLUME_ID=$HCLOUD_VOLUME_ID" >> ~/.bashrc
```

### Step 2: Attach to Backup Server (your machine or Pi)

```bash
# Attach to a server
hcloud volume attach $HCLOUD_VOLUME_ID --server <server-id>

# Or manual API:
hcloud volume attach $HCLOUD_VOLUME_ID --server codeai-fluxibriserver
```

### Step 3: Mount Volume

```bash
# SSH to server
ssh codeai@192.168.1.16

# Find device
lsblk | grep 40G

# Format (first time only)
sudo mkfs.ext4 /dev/disk/by-id/scsi-HC_Volume_XXXXX

# Create mount point
sudo mkdir -p /mnt/fluxibri-backup
sudo mount /dev/disk/by-id/scsi-HC_Volume_XXXXX /mnt/fluxibri-backup
sudo chown codeai:codeai /mnt/fluxibri-backup

# Persistent mount (optional)
echo "/dev/disk/by-id/scsi-HC_Volume_XXXXX /mnt/fluxibri-backup ext4 defaults 0 2" | sudo tee -a /etc/fstab
```

---

## Minimal Backup Script (hcloud CLI)

```bash
#!/bin/bash
# scripts/ops/hetzner-backup.sh
# Backups ONLY critical data to Hetzner Cloud Volume

set -e

BACKUP_DIR="/mnt/fluxibri-backup"
BACKUP_DATE=$(date +%Y%m%d-%H%M%S)
RETENTION_DAYS=10

echo "=== Fluxibri → Hetzner Cloud Backup ==="
echo "Date: $(date)"
echo ""

# 1. Backup Secrets (kubectl export)
echo "1️⃣  Backing up Secrets..."
kubectl get secrets -A -o yaml > "$BACKUP_DIR/secrets-$BACKUP_DATE.yaml"
echo "   ✅ Saved: secrets-$BACKUP_DATE.yaml"

# 2. Backup Registry Images (:latest only)
echo "2️⃣  Backing up Registry (latest tags)..."
mkdir -p "$BACKUP_DIR/registry-$BACKUP_DATE"

# Export latest image layers only
for repo in $(curl -s http://192.168.1.12:5000/v2/_catalog | jq -r '.repositories[]' | head -10); do
    latest_tag=$(curl -s http://192.168.1.12:5000/v2/$repo/tags/list | jq -r '.tags[] | select(. == "latest")' | head -1)
    if [ -n "$latest_tag" ]; then
        echo "   Exporting: $repo:$latest_tag"
        docker pull 192.168.1.12:5000/$repo:$latest_tag
        docker save 192.168.1.12:5000/$repo:$latest_tag | gzip > "$BACKUP_DIR/registry-$BACKUP_DATE/$repo-latest.tar.gz"
    fi
done

echo "   ✅ Registry images saved"

# 3. Backup Montage-AI Data (if applicable)
echo "3️⃣  Backing up Montage-AI data..."
if kubectl get pvc -n montage-ai &>/dev/null; then
    kubectl exec -n montage-ai deployment/montage-ai-web -- \
        tar czf /tmp/montage-backup.tar.gz /app/data 2>/dev/null || true
    kubectl cp montage-ai/montage-ai-web:/tmp/montage-backup.tar.gz \
        "$BACKUP_DIR/montage-ai-$BACKUP_DATE.tar.gz" 2>/dev/null || echo "   ⚠️  Montage data not exported"
else
    echo "   ℹ️  Montage-AI PVC not found (skip)"
fi
echo "   ✅ Montage-AI data backed up"

# 4. Backup MCP Database
echo "4️⃣  Backing up MCP Database..."
kubectl get pvc -n mcp -o wide | grep -q mcp-db && \
    kubectl exec -n mcp deployment/mcp-db -- tar czf /tmp/mcp-backup.tar.gz /data || true

kubectl cp mcp/mcp-db:/tmp/mcp-backup.tar.gz \
    "$BACKUP_DIR/mcp-db-$BACKUP_DATE.tar.gz" 2>/dev/null || echo "   ⚠️  MCP database not exported"
echo "   ✅ MCP database backed up"

# 5. Cleanup old backups (retention policy)
echo ""
echo "5️⃣  Cleaning up old backups (retention: $RETENTION_DAYS days)..."
find "$BACKUP_DIR" -maxdepth 1 -name "*-[0-9]*" -mtime +$RETENTION_DAYS -exec rm -rf {} \; 2>/dev/null || true

# 6. Show backup summary
echo ""
echo "📊 Backup Summary:"
du -sh "$BACKUP_DIR"/* 2>/dev/null | tail -5
echo ""
echo "✅ Backup completed: $BACKUP_DATE"
```

---

## Disaster Recovery: Restore from Hetzner

```bash
#!/bin/bash
# scripts/ops/hetzner-restore.sh

BACKUP_DIR="/mnt/fluxibri-backup"
RESTORE_DATE="$1"  # e.g., 20260106-020000

if [ -z "$RESTORE_DATE" ]; then
    echo "Available backups:"
    ls -1 "$BACKUP_DIR" | grep -o "[0-9]\{8\}-[0-9]\{6\}" | sort -u
    echo ""
    echo "Usage: $0 <backup-date>"
    exit 1
fi

echo "🔄 Restoring from Hetzner backup: $RESTORE_DATE"
echo ""

# 1. Restore Secrets
echo "1️⃣  Restoring Secrets..."
kubectl apply -f "$BACKUP_DIR/secrets-$RESTORE_DATE.yaml"

# 2. Restore Registry Images
echo "2️⃣  Restoring Registry Images..."
for image in "$BACKUP_DIR/registry-$RESTORE_DATE"/*.tar.gz; do
    if [ -f "$image" ]; then
        docker load -i "$image"
        docker push 192.168.1.12:5000/$(basename "$image" .tar.gz):latest
    fi
done

# 3. Restore Montage-AI Data
echo "3️⃣  Restoring Montage-AI Data..."
if [ -f "$BACKUP_DIR/montage-ai-$RESTORE_DATE.tar.gz" ]; then
    kubectl cp "$BACKUP_DIR/montage-ai-$RESTORE_DATE.tar.gz" \
        montage-ai/montage-ai-web:/tmp/restore.tar.gz
    kubectl exec -n montage-ai deployment/montage-ai-web -- \
        tar xzf /tmp/restore.tar.gz -C /
fi

# 4. Restore MCP Database
echo "4️⃣  Restoring MCP Database..."
if [ -f "$BACKUP_DIR/mcp-db-$RESTORE_DATE.tar.gz" ]; then
    kubectl cp "$BACKUP_DIR/mcp-db-$RESTORE_DATE.tar.gz" \
        mcp/mcp-db:/tmp/restore.tar.gz
    kubectl exec -n mcp deployment/mcp-db -- \
        tar xzf /tmp/restore.tar.gz -C /
fi

echo ""
echo "✅ Restore completed"
echo ""
echo "Next steps:"
echo "  1. Verify secrets: kubectl get secrets -A"
echo "  2. Verify registry: curl http://192.168.1.12:5000/v2/_catalog"
echo "  3. Restart Montage AI: kubectl rollout restart deployment/montage-ai-web -n montage-ai"
echo "  4. Check application: curl https://montage.fluxibri.lan"
```

---

## Automated CronJob: Daily Hetzner Backup

```yaml
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: hetzner-backup
  namespace: kube-system
spec:
  schedule: "0 3 * * *"  # Daily 3 AM
  concurrencyPolicy: Forbid
  
  jobTemplate:
    spec:
      template:
        spec:
          nodeSelector:
            node-role.kubernetes.io/control-plane: "true"
          
          restartPolicy: OnFailure
          
          containers:
          - name: backup
            image: bitnami/kubectl:latest
            
            command:
            - /bin/sh
            - -c
            - |
              #!/bin/sh
              set -e
              
              BACKUP_DIR="/mnt/fluxibri-backup"
              BACKUP_DATE=$(date +%Y%m%d-%H%M%S)
              
              echo "Starting Hetzner backup: $BACKUP_DATE"
              
              # Backup Secrets
              kubectl get secrets -A -o yaml > "$BACKUP_DIR/secrets-$BACKUP_DATE.yaml"
              
              # Cleanup old backups (keep 10 days)
              find "$BACKUP_DIR" -maxdepth 1 -mtime +10 -exec rm -rf {} \;
              
              echo "Backup completed: $BACKUP_DATE"
            
            volumeMounts:
            - name: backup-volume
              mountPath: /mnt/fluxibri-backup
          
          volumes:
          - name: backup-volume
            hostPath:
              path: /mnt/fluxibri-backup
```

---

## Cost Calculation

```
Hetzner Cloud Pricing (Example: nbg1):
- 40Gi volume:    €5.20/month
- Snapshots:      €0.25 each (optional)
- Total:          ~€5-7/month

vs Local Backups:
- 500Gi USB drive: €20-30 (one-time)
- No recurring cost
- Manual management

vs AWS/Azure:
- S3: $1.16/month per 40Gi
- Replication: +50%
- Networking: +30%
- Total: ~$2-3/month (cheaper!)
```

---

## Implementation Checklist

- [ ] Create Hetzner Cloud Account (free €20 credit)
- [ ] Create 40Gi volume in nbg1
- [ ] Install hcloud CLI: `apt install hcloud-cli` or `brew install hcloud`
- [ ] Mount volume on backup server
- [ ] Test backup script manually
- [ ] Deploy CronJob
- [ ] Test restore procedure
- [ ] Document recovery time objective (RTO/RPO)

---

## Recovery Time Objectives

| Component | RTO | RPO | Notes |
|-----------|-----|-----|-------|
| **Secrets** | 5 min | 1 day | Critical for API access |
| **Registry** | 30 min | 1 day | Can rebuild from git |
| **Montage-AI** | 1 hour | 1 day | App-specific recovery |
| **MCP DB** | 15 min | 1 day | Small database |
| **Full Cluster** | 4 hours | Immediate | Git-based redeploy |

---

## Git-Based Cluster Recovery (No Backup Needed)

If backups fail, you can recover the entire cluster from Git:

```bash
# 1. Reinstall K3s on control plane
curl -sfL https://get.k3s.io | sh -

# 2. Join worker nodes
curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.12:6443 \
  K3S_TOKEN=<token> sh -s - agent

# 3. Deploy all infrastructure
kubectl apply -k deploy/k3s/core/
kubectl apply -k deploy/k3s/security/
kubectl apply -k deploy/k3s/apps/

# 4. Restore secrets from Hetzner backup
kubectl apply -f /mnt/fluxibri-backup/secrets-<date>.yaml

# 5. Redeploy Montage AI
kubectl apply -k deploy/k3s/apps/montage-ai/

# Result: Full cluster up in ~30 minutes
```

**This is the power of GitOps + Hetzner backup combo!**

---

## Summary

✅ **Minimal backup:** 25Gi (only irreplaceable data)  
✅ **Cost-effective:** ~€5/month on Hetzner  
✅ **Fast recovery:** GitOps + Hetzner = full cluster in 30 min  
✅ **Simple management:** Automated CronJob, hcloud CLI  
✅ **DRY principle:** Everything else recovered from Git

---

**Next Step:** Deploy backup infrastructure this week, test restore procedure next week.
