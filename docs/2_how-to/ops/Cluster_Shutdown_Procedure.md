---
title: "Cluster Shutdown Procedure"
summary: "Canonical graceful shutdown of the active Fluxibri K3s cluster."
updated: 2026-03-09
---

# Cluster Shutdown Procedure

The canonical shutdown path is now script-driven. Do not fall back to ad-hoc per-node SSH loops unless you are debugging the shutdown script itself.

## Preferred path

Dry-run first:

```bash
PLAN_ONLY=true DRY_RUN=true CONFIG_GLOBAL=deploy/k3s/config-global.yaml \
  bash scripts/ops/safe-cluster-shutdown.sh
```

Then execute:

```bash
CONFIG_GLOBAL=deploy/k3s/config-global.yaml \
  bash scripts/ops/safe-cluster-shutdown.sh
```

That script already uses:
- [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml) for node/user resolution
- the workstation maintenance whitelist from config
- the correct Jetson SSH user `codeaijetson`

## Preconditions

- backups and PVC expectations reviewed
- no critical rollout in progress
- maintenance window communicated
- `bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml` is green before shutdown

## What the script handles

- cordon/drain sequencing
- worker-first shutdown order
- control-plane last
- non-interactive SSH with config-aware user resolution

## Manual fallback only if automation is unavailable

Current active mapping:
- control plane: `codeai@192.168.1.12`
- Jetson: `codeaijetson@192.168.1.105`
- other active nodes: `codeai@<node-ip>`

Example manual control-plane stop:

```bash
ssh codeai@192.168.1.12 "sudo systemctl stop k3s && sudo systemctl poweroff --no-wall"
```

Example manual worker stop:

```bash
kubectl drain codeai-fluxibriserver --ignore-daemonsets --delete-emptydir-data
ssh codeai@192.168.1.179 "sudo systemctl stop k3s-agent && sudo systemctl poweroff --no-wall"
```

Example manual Jetson stop:

```bash
kubectl drain codeaijetson-desktop --ignore-daemonsets --delete-emptydir-data
ssh codeaijetson@192.168.1.105 "sudo systemctl stop k3s-agent && sudo systemctl poweroff --no-wall"
```

## Bring-up after shutdown

After power-on:

```bash
kubectl get nodes
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

For a full stop/start sequence with wake-up considerations, use [Cluster Power Cycle Runbook](/home/codeai/fluxibri_core/docs/2_how-to/ops/Cluster_Power_Cycle_Runbook.md).
