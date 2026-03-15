---
title: "Scripts"
summary: "Canonical script entrypoints for active Fluxibri cluster operations"
updated: 2026-03-09
---

# Scripts

This directory is not a flat toolbox. The active operator contract is:

- `deploy/k3s/config-global.yaml` is the single source of truth for node, registry, and domain config.
- `deploy/k3s/CLUSTER_STATE.md` is the live reference for cluster inventory and endpoints.
- `deploy/k3s/Makefile` and the scripts below are the supported execution paths.

## Canonical Entry Points

### `scripts/ops/reconcile_cluster_baseline.sh`

Primary baseline check/apply path for the K3s fleet.

```bash
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
bash scripts/ops/reconcile_cluster_baseline.sh --apply --config deploy/k3s/config-global.yaml
```

### `scripts/ops/push-registry-config.sh`

Canonical registry client distribution path. This replaces the old `registries.yaml` push workflow.

```bash
bash scripts/ops/push-registry-config.sh --check
bash scripts/ops/push-registry-config.sh
bash scripts/ops/push-registry-config.sh --node pi-worker-1
```

### `scripts/ops/cluster-doctor.sh`

Fast developer health snapshot for cluster access, pods, storage, services, and registry reachability.

```bash
bash scripts/ops/cluster-doctor.sh
bash scripts/ops/cluster-doctor.sh --fix
```

### `scripts/ops/harden-nodes.sh`

Canonical kubelet storage/GC hardening path (dynamic, config-driven node resolution).

```bash
bash scripts/ops/harden-nodes.sh --check
bash scripts/ops/harden-nodes.sh --apply
bash scripts/ops/harden-nodes.sh --apply --node codeai-worker-amd64
```

### `scripts/bootstrap/verify-setup.sh`

Quick verification for a developer machine after local setup.

```bash
bash scripts/bootstrap/verify-setup.sh
```

### `scripts/ops/safe-cluster-shutdown.sh`

Config-driven shutdown and power-cycle path. Use this instead of ad-hoc SSH batches.

```bash
PLAN_ONLY=true DRY_RUN=true CONFIG_GLOBAL=deploy/k3s/config-global.yaml \
  bash scripts/ops/safe-cluster-shutdown.sh
```

## Compatibility Shims

### `scripts/ops/push-registries.sh`

Legacy entrypoint retained as a thin wrapper around `scripts/ops/push-registry-config.sh`.
Use the canonical script directly for new automation.

## Common Operator Commands

```bash
make -C deploy/k3s reconcile-config
bash scripts/ops/push-registry-config.sh --check
bash scripts/ops/cluster-doctor.sh
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
```

## Script Authoring Rules

- Prefer subtraction over new parallel scripts.
- Use `scripts/ops/lib/config_global.sh` for `deploy/k3s/config-global.yaml`.
- Use `scripts/ops/lib/node_ssh.sh` for node and SSH user resolution.
- Do not hardcode node IPs, usernames, registry ports, or placeholder host targets in active scripts.
- Keep old entrypoints only as compatibility shims when active callers still exist.

## Related Docs

- `DEVELOPER_QUICKSTART.md`
- `deploy/k3s/README.md`
- `deploy/k3s/CLUSTER_STATE.md`
- `docs/2_how-to/ops/cluster-shutdown.md`
- `docs/2_how-to/setup/Private_Registry_Configuration.md`
