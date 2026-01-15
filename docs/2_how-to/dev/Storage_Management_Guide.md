---
title: "Storage Management Guide"
summary: "Centralized storage management for Fluxibri cluster - DRY principles and best practices"
updated: 2026-01-11
---

# Storage Management Guide

**Purpose:** Centralized management of all storage resources in the Fluxibri cluster following DRY principles.

## Storage Classes Overview

| Storage Class | Provisioner | Purpose | Access | Server/Path |
|---------------|-------------|---------|--------|-------------|
| `local-path` (default) | rancher.io/local-path | Local node storage | RWO | Node-local |
| `nfs-client` | k8s-sigs.io/nfs-subdir-external-provisioner | Shared NFS storage | RWX | <NFS_SERVER_IP>:/mnt/nfs-models |
| `nfs-exo` | k8s-sigs.io/nfs-subdir-external-provisioner | Exo model storage | RWX | <CONTROL_PLANE_IP>:/mnt/nfs-exo-models |
| `local-ssd1` | kubernetes.io/no-provisioner | SSD storage on GPU nodes | RWO | Node-local SSD |
| `montage-local` | kubernetes.io/no-provisioner | Local SSD for montage-ai | RWO | Node-local SSD |

## Usage Guidelines

### When to Use Which Storage Class

**`local-path` (Default):**
- Temporary data that doesn't need to persist across pod restarts
- Node-local caches and temporary files
- Development/testing environments
- Data that can be recreated

**`nfs-client`:**
- Shared model files and datasets
- Configuration files accessed by multiple services
- Persistent data that needs RWX access
- Cross-node data sharing

**`nfs-exo`:**
- Exo distributed inference models
- Large model files for GPU workloads
- High-performance model storage

**`local-ssd1`:**
- High-performance local storage on GPU nodes
- Temporary model caches for inference
- Fast local storage for compute-intensive workloads

**`montage-local`:**
- Dedicated storage for montage-ai workloads
- Local SSD access for performance-critical operations

## PVC Templates (DRY)

Use these standardized templates from `config-global.yaml`:

```yaml
# Shared models (RWX)
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: my-models-pvc
spec:
  accessModes:
    - ReadWriteMany
  storageClassName: nfs-client  # From config-global.yaml
  resources:
    requests:
      storage: 500Gi  # From config-global.yaml template

# Local data (RWO)
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: my-data-pvc
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 100Gi
```

## Deployment Commands

### Deploy All Storage Infrastructure

```bash
# Deploy NFS provisioners
kubectl apply -k deploy/k3s/core/storage/

# Verify storage classes
kubectl get storageclass

# Check PVC status
kubectl get pvc -A
```

### Monitor Storage Usage

```bash
# Storage class usage
kubectl get pvc -A -o custom-columns=NAME:.metadata.name,NAMESPACE:.metadata.namespace,STORAGECLASS:.spec.storageClassName,SIZE:.spec.resources.requests.storage,STATUS:.status.phase

# NFS server disk usage (if accessible)
ssh <user>@<NFS_SERVER_IP> "df -h /mnt/nfs-models"
ssh <user>@<CONTROL_PLANE_IP> "df -h /mnt/nfs-exo-models"
```

## Best Practices

### DRY Principles
- **Never hardcode storage class names** in deployment files
- **Always reference** `config-global.yaml` templates
- **Use Kustomize** for environment-specific overrides

### Performance Considerations
- Use `nfs-client` for shared data, `local-path` for temporary files
- Reserve `nfs-exo` for Exo inference workloads
- Use SSD classes (`local-ssd1`, `montage-local`) for performance-critical workloads

### Capacity Planning
- Monitor NFS server disk usage regularly
- Plan for 2x growth when sizing PVCs
- Use `allowVolumeExpansion: true` for dynamic growth

## Troubleshooting

### Common Issues

**PVC Stuck in Pending:**
```bash
# Check storage class exists
kubectl get storageclass <storage-class-name>

# Check provisioner logs
kubectl logs -n kube-system deployment/nfs-client-subdir-external-provisioner
```

**NFS Mount Issues:**
```bash
# Test NFS connectivity
showmount -e <NFS_SERVER_IP>

# Check NFS server
ssh <user>@<NFS_SERVER_IP> "systemctl status nfs-server"
```

**Permission Issues:**
```bash
# Check PVC ownership
kubectl exec -it <pod> -- ls -la /data

# Verify NFS exports
ssh <user>@<NFS_SERVER_IP> "cat /etc/exports"
```

## Migration Guide

### From Local to Shared Storage

```yaml
# Before (local)
spec:
  storageClassName: local-path

# After (shared)
spec:
  storageClassName: nfs-client
```

### Updating Existing PVCs

⚠️ **Warning:** Existing PVCs cannot change storage class. Create new PVC and migrate data.

```bash
# 1. Create new PVC with desired storage class
kubectl apply -f new-pvc.yaml

# 2. Copy data (if pod is running)
kubectl cp <old-pod>:/old-path <new-pod>:/new-path

# 3. Update deployment to use new PVC
kubectl apply -f updated-deployment.yaml

# 4. Remove old PVC after verification
kubectl delete pvc <old-pvc>
```

## Future Enhancements

- [x] Storage usage monitoring dashboard (implemented)
- [x] Automated PVC cleanup policies (implemented via quotas)
- [x] Storage quota management (implemented)
- [x] Backup integration for NFS volumes (implemented)
- [x] Health check automation (implemented)

## Quick Commands

### Deploy Complete Storage System
```bash
# Deploy all storage infrastructure
kubectl apply -k deploy/k3s/core/storage/

# Deploy monitoring dashboard
kubectl apply -f deploy/k3s/monitoring/storage-dashboard.yaml

# Deploy backup system
kubectl apply -f deploy/k3s/iac/nfs-backup-cronjob.yaml

# Run health check
./scripts/ops/storage-health-check.sh
```

### Monitor Storage
```bash
# PVC status overview
kubectl get pvc -A

# Storage usage
kubectl top pv

# Grafana dashboard
open http://grafana.fluxibri.lan/d/storage-monitoring
```

### Backup Operations
```bash
# Manual backup trigger
kubectl create job --from=cronjob/nfs-backup-cronjob manual-backup -n default

# Check backup status
kubectl get jobs -n default -l job-name=nfs-backup-cronjob

# List backups
kubectl exec -n default deployment/some-pod -- ls -la /backup/
```