---
title: "NFS Provisioner Setup"
summary: "Configure NFS-backed PersistentVolumes for shared storage"
updated: 2026-01-09
---

# NFS Provisioner Setup

**WIP:** Placeholder for NFS provisioner documentation.

## Current NFS Configuration

**NFS Server:** <NFS_SERVER_IP> (worker-amd64)
**Mount:** `/mnt/nfs-models`

**PVC:** `shared-models-cache` (default namespace)

## Quick Mount Test

```bash
# Test NFS mount from any node
sudo mount -t nfs <NFS_SERVER_IP>:/mnt/nfs-models /mnt/test
ls -la /mnt/test
sudo umount /mnt/test
```

## 🔗 See Also

- [Private Registry Configuration](../setup/Private_Registry_Configuration.md)
- [Resource Limits and Quotas](Resource_Limits_and_Quotas.md)
