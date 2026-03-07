---
title: "Cluster Restore Procedure"
summary: "Restore K3s cluster from backups after failure"
updated: 2026-01-09
---

# Cluster Restore Procedure

**WIP:** Placeholder for cluster restore documentation.

## Quick Restore

```bash
# List available etcd snapshots
ssh <user>@<CONTROL_PLANE_IP> "sudo k3s etcd-snapshot ls"

# Restore from snapshot
ssh <user>@<CONTROL_PLANE_IP> \
  "sudo k3s server --cluster-reset --cluster-reset-restore-path=/var/lib/rancher/k3s/server/db/snapshots/<snapshot-name>"

# Verify cluster health
kubectl get nodes
kubectl get pods -A
```

## 🔗 See Also

- [K3s Restore Docs](https://docs.k3s.io/datastore/backup-restore)
- [Cluster Backup Procedure](Cluster_Backup_Procedure.md)
- [Health Check Guide](HEALTH_CHECK_GUIDE.md)
