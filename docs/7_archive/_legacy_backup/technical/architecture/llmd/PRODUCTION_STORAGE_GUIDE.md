# Production Storage Architecture for Fluxibri

**Last Updated**: October 31, 2025
**Status**: Production Guide
**Audience**: DevOps, Platform Engineers

---

## 📋 Overview

This guide explains the storage requirements for running Fluxibri in production with multiple concurrent users. Proper persistent storage is critical for data persistence, performance, and operational reliability.

---

## 🎯 Critical Storage Requirements

### 1. Warp-Core Vector Index (RAG Storage)

**PVC Name**: `fluxibri-warpcore`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: fluxibri-warpcore
  namespace: fluxibri
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 10Gi  # Start size
  storageClassName: standard  # Use your cluster's storage class
```

**Purpose**:
- Stores vector embeddings for Retrieval-Augmented Generation (RAG)
- User document indexes
- Search context for chat completions

**Sizing Guidelines**:
| Users | Documents | Recommended Size |
|-------|-----------|------------------|
| 1-10 | <1,000 | 10Gi |
| 10-50 | 1,000-10,000 | 25Gi |
| 50-200 | 10,000-50,000 | 50Gi |
| 200+ | 50,000+ | 100Gi+ |

**Growth Rate**: ~10MB per 1,000 documents (average)

**Access Pattern**: ReadWriteOnce (single pod mount)

**Backup**: Daily snapshots recommended (user data)

---

### 2. Model Cache (Shared Worker Storage)

**PVC Name**: `fluxibri-models`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: fluxibri-models
  namespace: fluxibri
spec:
  accessModes:
    - ReadWriteMany  # Shared across workers
  resources:
    requests:
      storage: 50Gi  # Minimum for 2-3 models
  storageClassName: standard
```

**Purpose**:
- Shared model storage across vLLM/llm-d workers
- Prevents duplicate downloads
- Enables fast worker scaling

**Sizing Guidelines**:
| Model Count | Example Models | Recommended Size |
|-------------|----------------|------------------|
| 2-3 | qwen2.5:0.5b, qwen2.5:3b | 50Gi |
| 4-6 | + mistral:7b, llama3:8b | 100Gi |
| 7-10 | + llama3:70b (Q4) | 200Gi |
| 10+ | Multiple large models | 500Gi+ |

**Model Sizes Reference**:
- qwen2.5:0.5b → ~500MB
- qwen2.5:3b → ~2GB
- mistral:7b → ~4GB
- llama3:8b → ~5GB
- llama3:70b (Q4) → ~40GB
- llama3:70b (FP16) → ~140GB

**Access Pattern**: ReadWriteMany (multi-pod shared access)

**Backup**: Optional (models can be re-downloaded, but bandwidth-intensive)

**Performance Impact**:

Without shared storage:
```
5 vLLM workers × 7GB model = 35GB total downloads
Worker startup time: ~10 minutes (download + load)
Bandwidth: 35GB per scale event
```

With shared PVC:
```
1 model download × 7GB = 7GB total
Worker startup time: ~30 seconds (load only)
Bandwidth: 7GB one-time
```

---

### 3. Redis Persistence (Session State)

**PVC Name**: `fluxibri-redis`

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: fluxibri-redis
  namespace: fluxibri
spec:
  accessModes:
    - ReadWriteOnce
  resources:
    requests:
      storage: 10Gi
  storageClassName: standard
```

**Purpose**:
- User conversation history
- Job queue persistence
- Worker registry and health state
- Caching layer

**Sizing Guidelines**:
| Users | Sessions | Recommended Size |
|-------|----------|------------------|
| 1-50 | <100 concurrent | 10Gi |
| 50-200 | 100-500 concurrent | 25Gi |
| 200-1000 | 500-2000 concurrent | 50Gi |
| 1000+ | 2000+ concurrent | 100Gi+ |

**Data Retention**:
- Active sessions: 24 hours
- Archived conversations: 30 days
- Job queue: 7 days

**Access Pattern**: ReadWriteOnce

**Backup**: Daily snapshots (critical user data)

**Redis Configuration**:
```yaml
# Enable AOF (Append-Only File) for durability
appendonly: "yes"
appendfsync: "everysec"

# RDB snapshots for backup
save 900 1      # After 900 sec if at least 1 key changed
save 300 10     # After 300 sec if at least 10 keys changed
save 60 10000   # After 60 sec if at least 10000 keys changed
```

---

## 🏗️ Storage Class Selection

### Cloud Providers

#### Google Kubernetes Engine (GKE)
```yaml
storageClassName: standard-rwo  # For ReadWriteOnce
storageClassName: filestore-rwx # For ReadWriteMany
```

**Recommendations**:
- Warp-Core: `standard-rwo` (SSD persistent disk)
- Models: `filestore-rwx` (NFS for multi-pod)
- Redis: `standard-rwo` (SSD persistent disk)

#### Amazon EKS
```yaml
storageClassName: gp3  # For ReadWriteOnce (General Purpose SSD)
storageClassName: efs  # For ReadWriteMany (Elastic File System)
```

**Recommendations**:
- Warp-Core: `gp3` (3000 IOPS baseline)
- Models: `efs` (NFS-compatible)
- Redis: `gp3` or `io2` (high IOPS)

#### Azure AKS
```yaml
storageClassName: managed-premium  # For ReadWriteOnce
storageClassName: azurefile         # For ReadWriteMany
```

**Recommendations**:
- Warp-Core: `managed-premium` (SSD)
- Models: `azurefile` (SMB share)
- Redis: `managed-premium`

### On-Premises

```yaml
# NFS-based storage
storageClassName: nfs-client
provisioner: nfs-subdir-external-provisioner

# Ceph RBD
storageClassName: rook-ceph-block  # RWO
storageClassName: rook-cephfs      # RWX

# Local storage (dev/testing only)
storageClassName: local-path
```

---

## 📊 Performance Considerations

### IOPS Requirements

| Storage | Workload | Min IOPS | Recommended IOPS |
|---------|----------|----------|------------------|
| Warp-Core | Vector search | 1,000 | 3,000 |
| Models | Sequential read | 500 | 1,000 |
| Redis | Random read/write | 3,000 | 10,000 |

### Latency Targets

| Storage | p50 Latency | p99 Latency |
|---------|-------------|-------------|
| Warp-Core | <5ms | <20ms |
| Models | <10ms | <50ms |
| Redis | <1ms | <5ms |

### Throughput

| Storage | Read Throughput | Write Throughput |
|---------|-----------------|------------------|
| Warp-Core | 100 MB/s | 50 MB/s |
| Models | 500 MB/s | 100 MB/s |
| Redis | 200 MB/s | 100 MB/s |

---

## 🔒 Security Best Practices

### Encryption at Rest

**Cloud Providers** (automatic):
```yaml
# GKE
storageClassName: standard-rwo
parameters:
  type: pd-ssd
  encrypted: "true"

# EKS
storageClassName: gp3
parameters:
  encrypted: "true"
  kmsKeyId: "arn:aws:kms:..."

# AKS
storageClassName: managed-premium
parameters:
  encrypted: "true"
```

**On-Premises** (LUKS/dm-crypt):
```bash
# Example: Encrypt Ceph volumes
ceph osd pool set <pool-name> encryption on
```

### Access Control

```yaml
# PVC with pod security context
apiVersion: v1
kind: Pod
spec:
  securityContext:
    fsGroup: 1000  # Group ownership
    runAsUser: 1000
    runAsNonRoot: true
  volumes:
  - name: warpcore
    persistentVolumeClaim:
      claimName: fluxibri-warpcore
      readOnly: false  # Only for specific pods
```

### Network Policies

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: redis-storage-policy
spec:
  podSelector:
    matchLabels:
      app: redis
  policyTypes:
  - Ingress
  ingress:
  - from:
    - podSelector:
        matchLabels:
          app: orchestrator
    ports:
    - protocol: TCP
      port: 6379
```

---

## 📦 Backup Strategy

### Warp-Core (User Data) - CRITICAL

**Frequency**: Daily
**Retention**: 30 days
**Method**: Volume snapshots

```bash
# GKE example
gcloud compute snapshots create warpcore-$(date +%Y%m%d) \
  --source-disk=fluxibri-warpcore-pv \
  --zone=us-central1-a

# Velero (universal)
velero backup create warpcore-backup \
  --include-namespaces=fluxibri \
  --include-resources=pvc \
  --selector=app=retriever
```

### Redis (Session State) - HIGH PRIORITY

**Frequency**: Every 6 hours
**Retention**: 7 days
**Method**: RDB snapshots + volume snapshots

```bash
# Redis backup
kubectl exec -n fluxibri redis-0 -- redis-cli BGSAVE

# Copy RDB file
kubectl cp fluxibri/redis-0:/data/dump.rdb ./backups/redis-$(date +%Y%m%d-%H%M).rdb
```

### Models - LOW PRIORITY

**Frequency**: After model updates
**Retention**: Latest 2 versions
**Method**: Manual snapshots or re-download

```bash
# Only backup if custom fine-tuned models
velero backup create models-backup \
  --include-namespaces=fluxibri \
  --selector=app=worker
```

---

## 🚀 Deployment Examples

### Complete Helm Values (Production)

```yaml
# values-production.yaml
storage:
  warpCore:
    enabled: true
    storageClass: "standard-rwo"  # GKE
    size: "50Gi"
    backup:
      enabled: true
      schedule: "0 2 * * *"  # Daily at 2 AM
      retention: 30

  models:
    enabled: true
    storageClass: "filestore-rwx"  # GKE Filestore
    size: "100Gi"
    backup:
      enabled: false  # Models can be re-downloaded

  redis:
    enabled: true
    storageClass: "standard-rwo"
    size: "25Gi"
    backup:
      enabled: true
      schedule: "0 */6 * * *"  # Every 6 hours
      retention: 7

# Performance tuning
storagePerformance:
  warpCore:
    iops: 3000
    throughput: "100Mi"
  redis:
    iops: 10000
    throughput: "200Mi"
```

### Terraform (GKE Example)

```hcl
# storage.tf
resource "google_compute_disk" "warpcore" {
  name  = "fluxibri-warpcore-pv"
  type  = "pd-ssd"
  size  = 50
  zone  = "us-central1-a"

  snapshot_schedule = google_compute_resource_policy.daily_backup.id
}

resource "google_compute_resource_policy" "daily_backup" {
  name   = "fluxibri-daily-backup"
  region = "us-central1"

  snapshot_schedule_policy {
    schedule {
      daily_schedule {
        days_in_cycle = 1
        start_time    = "02:00"
      }
    }

    retention_policy {
      max_retention_days = 30
    }
  }
}
```

---

## 📊 Monitoring

### Key Metrics

```yaml
# Prometheus metrics
- disk_usage_bytes{pvc="fluxibri-warpcore"}
- disk_usage_percent{pvc="fluxibri-warpcore"}
- disk_iops{pvc="fluxibri-warpcore"}
- disk_throughput_bytes{pvc="fluxibri-warpcore"}

# Alerts
- name: HighDiskUsage
  expr: disk_usage_percent > 80
  for: 15m
  annotations:
    summary: "PVC {{ $labels.pvc }} is {{ $value }}% full"

- name: LowIOPS
  expr: disk_iops < 1000
  for: 5m
  annotations:
    summary: "PVC {{ $labels.pvc }} IOPS below threshold"
```

### Grafana Dashboard

```json
{
  "dashboard": {
    "title": "Fluxibri Storage",
    "panels": [
      {
        "title": "Warp-Core Disk Usage",
        "targets": [
          {
            "expr": "disk_usage_percent{pvc='fluxibri-warpcore'}"
          }
        ]
      },
      {
        "title": "Model Cache IOPS",
        "targets": [
          {
            "expr": "rate(disk_iops{pvc='fluxibri-models'}[5m])"
          }
        ]
      }
    ]
  }
}
```

---

## 🔧 Troubleshooting

### PVC Stuck in Pending

```bash
# Check events
kubectl describe pvc fluxibri-warpcore -n fluxibri

# Common causes:
# 1. No storage class provisioner
kubectl get storageclass

# 2. Insufficient capacity
kubectl get pv

# 3. WaitForFirstConsumer (Kind issue)
# Solution: Use dynamic provisioning or immediate binding
```

### Poor Performance

```bash
# Check IOPS
kubectl top pvc -n fluxibri

# Check node disk performance
kubectl exec -n fluxibri <pod> -- dd if=/dev/zero of=/data/test bs=1M count=1000

# Increase IOPS (GKE)
gcloud compute disks update fluxibri-warpcore-pv \
  --provisioned-iops=10000
```

### Data Corruption

```bash
# Restore from snapshot (GKE)
gcloud compute disks create fluxibri-warpcore-restored \
  --source-snapshot=warpcore-20251031 \
  --zone=us-central1-a

# Update PV to use restored disk
kubectl patch pv fluxibri-warpcore-pv \
  -p '{"spec":{"gcePersistentDisk":{"pdName":"fluxibri-warpcore-restored"}}}'
```

---

## ✅ Production Readiness Checklist

- [ ] All PVCs created with appropriate storage classes
- [ ] IOPS and throughput configured for workload
- [ ] Encryption at rest enabled
- [ ] Backup schedules configured and tested
- [ ] Monitoring and alerting in place
- [ ] Disaster recovery plan documented
- [ ] Access controls (RBAC, network policies) configured
- [ ] Performance testing completed
- [ ] Capacity planning for 6-12 months
- [ ] Runbook for common storage issues

---

## 📚 Related Documentation

- [llm-d Integration Status](./INTEGRATION_STATUS.md)
- [Fluxibri Architecture](../ARCHITECTURE_CURRENT.md)
- [Kubernetes Storage Documentation](https://kubernetes.io/docs/concepts/storage/)
- [Cloud Provider Storage Guides](https://cloud.google.com/kubernetes-engine/docs/concepts/persistent-volumes)

---

**Last Review**: October 31, 2025
**Next Review**: January 2026
**Owner**: Platform Engineering Team
