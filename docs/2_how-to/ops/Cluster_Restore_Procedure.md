---
title: "Cluster Restore Procedure"
summary: "Focused restore path for the active Fluxibri control plane after datastore or host failure."
updated: 2026-03-09
---

# Cluster Restore Procedure

Use this only when normal coordinator recovery is no longer sufficient. For reachability and service-level diagnosis first use [Coordinator Recovery Guide](/home/codeai/fluxibri_core/docs/2_how-to/ops/COORDINATOR_RECOVERY_GUIDE.md).

Current control-plane reference:
- node: `raspillm8850`
- SSH target: `codeai@192.168.1.12`

## Quick restore

```bash
# List available etcd snapshots
ssh codeai@192.168.1.12 "sudo k3s etcd-snapshot ls"

# Restore from snapshot
ssh codeai@192.168.1.12 \
  "sudo k3s server --cluster-reset --cluster-reset-restore-path=/var/lib/rancher/k3s/server/db/snapshots/<snapshot-name>"

# Verify cluster health
kubectl get nodes
kubectl get pods -A
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

## After restore

- ensure the control plane is `Ready`
- ensure worker nodes rejoin
- ensure the baseline reconcile check is green
- only then resume normal app reconciliation

If the control-plane host itself is lost and you are rebuilding cluster shape, continue with [GitOps Disaster Recovery Guide](/home/codeai/fluxibri_core/docs/2_how-to/ops/GitOps_Disaster_Recovery.md).

## 🔗 See Also

- [K3s Restore Docs](https://docs.k3s.io/datastore/backup-restore)
- [Cluster Backup Procedure](/home/codeai/fluxibri_core/docs/2_how-to/ops/Cluster_Backup_Procedure.md)
- [Coordinator Recovery Guide](/home/codeai/fluxibri_core/docs/2_how-to/ops/COORDINATOR_RECOVERY_GUIDE.md)
- [Health Check Guide](/home/codeai/fluxibri_core/docs/2_how-to/ops/HEALTH_CHECK_GUIDE.md)
