---
title: "Storage Management Guide"
summary: "Canonical storage guidance for the active Fluxibri K3s cluster."
updated: 2026-03-09
---

# Storage Management Guide

The cluster currently has one important storage reality: central state is still partly pinned to workstation-bound `local-path` PVCs, and that migration remains open. The live state is tracked in [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md) and the migration plan in [Workstation_PVC_Migration_Plan.md](/home/codeai/fluxibri_core/docs/operations/Workstation_PVC_Migration_Plan.md).

## Current storage classes

| Storage Class | Purpose | Access | Status |
| --- | --- | --- | --- |
| `local-path` | node-local persistent storage | RWO | active, still used by monitoring and Cognee components |
| `nfs-client` | shared NFS-style storage | RWX | optional/shared path |
| `nfs-models` | model/data sharing | RWX | optional/shared path |
| `local-ssd1` | performance local SSD | RWO | node-specific |

## Canonical checks

```bash
kubectl get storageclass
kubectl get pvc -A
kubectl get pv
```

## Current operational warning

The main unresolved storage risk is not “which storage class exists”, but:
- `grafana`
- `prometheus`
- `cognee-mcp`
- `ingest-status-api`
- `ingest-watcher`

These remain tied to workstation-hosted `local-path` volumes until migration is completed.

## Shared storage verification

If you are using the shared storage path, validate the server directly with the real current control-plane mapping from [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml):

```bash
ssh codeai@192.168.1.12 "df -h /mnt/nfs-models"
showmount -e 192.168.1.12
ssh codeai@192.168.1.12 "systemctl status nfs-server || systemctl status nfs-kernel-server"
ssh codeai@192.168.1.12 "cat /etc/exports"
```

## Deployment and monitoring

```bash
kubectl apply -k deploy/k3s/core/storage/
kubectl get pvc -A -o custom-columns=NAME:.metadata.name,NAMESPACE:.metadata.namespace,SC:.spec.storageClassName,SIZE:.spec.resources.requests.storage,STATUS:.status.phase
```

## Practical guidance

- use `local-path` only when node affinity is acceptable
- use RWX/shared storage only when cross-node access is really required
- do not hardcode old NFS host placeholders into manifests or docs
- prefer the migration plan over inventing another storage policy document

