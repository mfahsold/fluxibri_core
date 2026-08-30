---
title: "GitOps Disaster Recovery Guide"
summary: "Recreate the declared K3s platform from Git, then restore secrets and persistent data from independently validated backups"
updated: 2026-08-30
---

# GitOps Disaster Recovery Guide

Git can recreate declared infrastructure; it cannot recreate credentials, persistent application data, registry contents, or proof that a backup is restorable. Keep those evidence paths separate.

Current control-plane identity, node users, addresses, topology, and workload state must be resolved from `deploy/k3s/config-global.yaml` and [`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md). Never copy a live SSH/IP list or machine-specific checkout path into this runbook.

## Recovery objectives

Set and test RTO/RPO per deployment. Fluxibri does not claim fixed recovery times independent of hardware, image availability, data size, or backup tooling.

| Data class | Source for recovery | Required evidence |
|---|---|---|
| Kubernetes manifests and stable configuration | private Git repository | reviewed commit and clean checkout |
| Kubeconfig, join credentials, API/application secrets | approved encrypted secret store/backup | access audit and successful restore drill |
| Open WebUI, Cognee, registry, and other PVC data | volume snapshots or backup system | named backup, integrity check, restore test |
| Rebuildable container images | pinned source and build configuration | provenance, digest, and reproducible build |
| Metrics and logs | retention/backup policy | documented acceptance of any data loss |

Netbird is a planned platform requirement in the PRD. Back up it only if the deployment has actually enabled it and assigned a data owner; do not assume its namespace or database exists.

## Before an incident

1. Protect the private Git remote and signing/access credentials independently of the cluster.
2. Back up Secrets only through an approved encrypted mechanism; never store a raw `kubectl get secrets -A -o yaml` export in Git or an unprotected shared path.
3. Inventory PVCs and backup ownership:

   ```bash
   kubectl get pvc -A
   kubectl get storageclass
   kubectl get backup -n velero 2>/dev/null || true
   ```

4. Follow the [Backup and Recovery runbook](Robustness_Robustness_Runbook.md#backup-and-recovery) and prove a restore in an isolated target.
5. Record the reviewed Git commit, dynamic cluster-state timestamp, backup identifiers, encryption/key owner, and restore-test result outside the failed cluster.

## Recovery procedure

### 1. Establish the control plane

Reinstall the supported OS/K3s version through the organization's host-provisioning procedure. Recreate kubeconfig, select the recovered context explicitly, and verify it before any apply:

```bash
kubectl config current-context
kubectl cluster-info
kubectl get nodes -o wide
```

Host bootstrap credentials and the K3s join token are external secrets. Do not paste them into a shell history, issue, or repository file.

### 2. Restore a clean repository checkout

```bash
git clone <approved-private-fluxibri-core-url> fluxibri_core
cd fluxibri_core
git status --short
git rev-parse HEAD
```

Compare the selected revision with the incident record. Read `config-global.yaml` and `CLUSTER_STATE.md`; the latter is last-known evidence, not proof of the newly recovered runtime.

### 3. Rejoin declared workers

For each approved worker name from `config-global.yaml`, preview resolution and actions, then run the same operator without `--dry-run` after review:

```bash
bash scripts/ops/onboard-k3s-worker.sh \
  --node <configured-worker-name> \
  --dry-run

bash scripts/ops/onboard-k3s-worker.sh --node <configured-worker-name>
```

Repeat per declared worker rather than maintaining a copied address loop. Verify discovered Ready nodes against the intended recovered scope.

### 4. Validate desired state before apply

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
```

Resolve placeholders, missing artifacts, wrong context, and unexpected diff before mutation. The manifest validator is local; the diff describes live changes.

### 5. Apply through owning targets

```bash
make -C deploy/k3s reconcile-config
make -C deploy/k3s deploy-core
make -C deploy/k3s deploy-iac
make -C deploy/k3s deploy-llama-box
make -C deploy/k3s deploy-apps
make -C deploy/k3s health
```

`reconcile-config` and every deploy target above are mutating. Select only the components in the approved recovery scope; optional services such as Cognee have their own targets and data prerequisites. Preserve command output with the incident evidence.

### 6. Restore secrets and persistent data

Use the backup system's named restore workflow from the [Backup and Recovery runbook](Robustness_Robustness_Runbook.md#backup-and-recovery). Confirm target namespace, backup identity, encryption/key access, storage class, and restore preview before apply.

Restore configuration/secrets before workloads that require them, and restore PVC data only to the intended owner. A Deployment rollback does not restore its database. Never delete a PVC to make a workload start.

### 7. Rebuild or restore images

Prefer images whose immutable digests and provenance are already backed up. If an image must be rebuilt, use the repository's normal build/deploy contract from the clean reviewed commit; do not substitute `latest` or an invented legacy build script. Verify the pushed digest before workload rollout.

### 8. Acceptance

```bash
kubectl get nodes -o wide
kubectl get pods -A
make -C deploy/k3s health
make -C deploy/k3s ai-health
```

Then run service-specific API, authentication, isolation, ingestion, and persistence checks. Update `CLUSTER_STATE.md` only with fresh observations from the recovered cluster.

## Recovery drill

At a scheduled interval:

1. Choose a named backup and reviewed Git commit.
2. Restore into an isolated cluster or namespace with no production writes.
3. Record elapsed time by phase rather than asserting a universal RTO.
4. Verify secret access, PVC contents, model/image digests, user isolation, and application transactions.
5. Destroy only the isolated drill target through its approved teardown.
6. File gaps with an owner and repeat until the evidence meets the deployment's RTO/RPO.

## Related documentation

- [Dynamic cluster state](../../../deploy/k3s/CLUSTER_STATE.md)
- [Multi-node setup](../setup/Multi_Node_Setup.md)
- [Node baseline consistency](../setup/Node_Baseline_Consistency.md)
- [Robustness backup and recovery](Robustness_Robustness_Runbook.md#backup-and-recovery)
- [Canonical deployment](../deploy/CANONICAL_DEPLOYMENT.md)
