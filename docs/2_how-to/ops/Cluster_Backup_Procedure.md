---
title: "Cluster Backup Procedure"
summary: "Regular backup procedures for K3s cluster state and data"
updated: 2026-01-09
---

# Cluster Backup Procedure

**WIP:** Placeholder for cluster backup documentation.

## Quick Backup

```bash
# Backup etcd (K3s control plane)
ssh <user>@<CONTROL_PLANE_IP> \
  "sudo k3s etcd-snapshot save --name backup-$(date +%Y%m%d)"

# Backup registry
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry > registry-backup-$(date +%Y%m%d).tar.gz

# Backup PersistentVolumes
kubectl get pv -o yaml > pv-backup-$(date +%Y%m%d).yaml
kubectl get pvc -A -o yaml > pvc-backup-$(date +%Y%m%d).yaml
```

## 🔗 See Also

- [K3s Backup Docs](https://docs.k3s.io/datastore/backup-restore)
- [Cluster Restore Procedure](Cluster_Restore_Procedure.md)
