---
title: "Node Baseline & Consistency"
summary: "Use the implemented config-driven checks, reconcile path, and onboarding operator without copying cluster topology"
updated: 2026-08-30
---

# Node Baseline & Consistency

Fluxibri keeps a heterogeneous K3s fleet consistent without assuming that every node has the same account, architecture, accelerator, or package set. Current nodes, addresses, versions, and roles are dynamic and belong to [`deploy/k3s/CLUSTER_STATE.md`](../../../deploy/k3s/CLUSTER_STATE.md).

## Ownership

| Concern | Canonical owner |
|---|---|
| Desired nodes, SSH users, roles, labels, registry, and stable endpoints | `deploy/k3s/config-global.yaml` |
| Current topology and observed runtime state | `deploy/k3s/CLUSTER_STATE.md` |
| Baseline check/apply behavior | `scripts/ops/reconcile_cluster_baseline.sh` |
| New worker onboarding | `scripts/ops/onboard-k3s-worker.sh` |
| Host-baseline resources | `deploy/k3s/iac/host-baseline-daemonset.yaml` and `node-baseline-daemonset.yaml` |
| Supported operator targets | `deploy/k3s/Makefile` |

Do not create a second node list, universal username table, or copied IP loop in documentation. Hardware-specific packages remain role- and operating-system-specific.

## Read-only assessment

From the repository root, verify the selected cluster and compare desired configuration with the live fleet:

```bash
kubectl config current-context
kubectl cluster-info
kubectl get nodes -o wide
bash scripts/ops/reconcile_cluster_baseline.sh \
  --check \
  --config deploy/k3s/config-global.yaml
make -C deploy/k3s validate
make -C deploy/k3s diff
```

`--check`, manifest validation, and diff do not authorize an apply. Treat any missing binary, unresolved placeholder, unreachable node, label drift, registry mismatch, workstation-placement violation, or non-running workload as a failed precondition.

## Reconcile the declared baseline

After reviewing context, current state, validation, and diff, apply the versioned baseline explicitly:

```bash
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating. It calls `reconcile_cluster_baseline.sh --apply` and may update labels, registry configuration, KEDA, and placement expectations. Review its output and use the owning manifest/script for rollback; do not repair drift with ad-hoc SSH loops.

## Onboard a worker

The node must already be declared correctly in `config-global.yaml`, be reachable through its configured SSH identity, and permit the documented non-interactive administrative operations. Preview resolution first:

```bash
bash scripts/ops/onboard-k3s-worker.sh \
  --node <configured-node-name> \
  --dry-run
```

After approving the resolved control plane, target, and actions, run one of the equivalent mutating entry points:

```bash
bash scripts/ops/onboard-k3s-worker.sh --node <configured-node-name>
# or
make -C deploy/k3s onboard-node NODE=<configured-node-name>
```

The operator resolves addresses and users from configuration, verifies SSH and `sudo`, obtains the join token without printing it, handles stale K3s node identity, joins the worker, and checks Ready state. Never place the token, node password, or a live address in Git.

## Host packages and accounts

Uniformity means a consistent policy, not identical bytes on every machine:

- Define SSH identity and node role in `config-global.yaml`.
- Keep the minimum operational tools (`curl`, `jq`, container/K3s runtime dependencies) in the host's supported package manager.
- Install CUDA, ROCm, Intel, Qualcomm, or ARM-specific components only on the matching role.
- Verify GPU/runtime exposure through the owning device-plugin and workload checks.
- Do not invent an undocumented cluster-wide UID or replace a distribution-managed account merely for visual uniformity.

The IaC baseline DaemonSets describe cluster-managed host checks/resources. Deploying them is a separate mutation through `make -C deploy/k3s deploy-iac` after normal validation and diff review; their existence in Git is not proof that they are live.

## Drift response

1. Confirm kube-context and read `CLUSTER_STATE.md`.
2. Run the baseline reconciler with `--check` and capture the exact failing component.
3. Compare the observed value with `config-global.yaml` and the owning manifest.
4. Fix the source of truth or the host-specific prerequisite, not the symptom.
5. Re-run `validate`, `diff`, the explicit reconcile apply, and `health` in that order.
6. Update `CLUSTER_STATE.md` only with freshly observed dynamic state.

## Rollback

Node onboarding and baseline reconciliation affect external hosts and the live cluster. Before apply, record the relevant labels, configuration distribution state, and workload placement. Roll back through the component owner (configuration, manifest, or host package manager), then rerun the read-only assessment. Never use a broad delete, reset, or copied per-node command list as a generic rollback.

## Related documentation

- [Multi-node setup](Multi_Node_Setup.md)
- [Dynamic cluster state](../../../deploy/k3s/CLUSTER_STATE.md)
- [Developer Quickstart](../../../DEVELOPER_QUICKSTART.md)
- [K3s hardening guide](../../3_reference/K3S_HARDENING_GUIDE.md)
