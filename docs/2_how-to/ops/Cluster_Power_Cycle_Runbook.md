---
title: "Cluster Power Cycle Runbook"
summary: "How to gracefully stop a Fluxibri K3s cluster (Open WebUI/n8n/llama-box) and power nodes off/on again (Wake-on-LAN where supported), using standard ops tools."
updated: 2026-03-09
---

# Cluster Power Cycle Runbook

This runbook defines the repeatable stop/start flow around the now-canonical shutdown script and baseline reconcile path.

It intentionally relies on:

- `scripts/ops/safe-cluster-shutdown.sh`
- `scripts/ops/reconcile_cluster_baseline.sh`
- `kubectl`
- `wakeonlan` where hardware supports it

## 0) Preconditions (do once)

### 0.1 SSH + sudo

- SSH access resolves from `deploy/k3s/config-global.yaml`
- the Jetson uses `codeaijetson`, other active nodes use `codeai`
- `sudo` should be available for the configured per-node user

### 0.2 Install + enable Wake-on-LAN tooling

Run:

```bash
./scripts/cluster/configure_power.sh
```

What this does (best-effort per node):
- Installs `wakeonlan` + `ethtool` (APT-based nodes)
- Enables WoL on a physical Ethernet NIC if supported
- Persists WoL via a `wol@<iface>.service` systemd unit
- Prints the MAC address to use for `wakeonlan`

Notes:
- WoL usually works only on **wired Ethernet** and requires **BIOS/UEFI** support + standby power.
- Some devices (especially WiFi-only / some SBCs) may not support WoL; use smart plugs / physical power in that case.
- Verification:
  - `sudo ethtool <iface> | grep -E 'Supports Wake-on:|Wake-on:'` should show `Wake-on: g`.
  - `wol@<iface>` is a **oneshot** unit; it may show `inactive` after it ran successfully. Use `systemctl is-enabled wol@<iface>` or `systemctl status wol@<iface>` for details.

## 1) Graceful cluster shutdown

Dry-run:

```bash
PLAN_ONLY=true DRY_RUN=true CONFIG_GLOBAL=deploy/k3s/config-global.yaml \
  bash scripts/ops/safe-cluster-shutdown.sh
```

Execute:

```bash
CONFIG_GLOBAL=deploy/k3s/config-global.yaml \
  bash scripts/ops/safe-cluster-shutdown.sh
```

That script already handles drain order, config-aware SSH, Jetson user resolution, and control-plane-last shutdown.

## 2) Cluster startup (control-plane → workers → apps)

### 2.1 Power on / wake the control-plane

If WoL is supported:

```bash
wakeonlan <control-plane-mac>
```

Current control plane:
- `raspillm8850`
- `192.168.1.12`
- `codeai`

Wait until SSH and API access are back:

```bash
ssh codeai@192.168.1.12 "hostname && uptime"
kubectl get nodes
```

### 2.2 Power on / wake worker nodes

```bash
wakeonlan <worker-mac>
```

Wait until they appear as `Ready`:

```bash
kubectl get nodes -w
```

If you previously drained/cordoned nodes, uncordon them:

```bash
kubectl uncordon <node>
```

### 2.3 Reconcile the baseline again

```bash
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

## 3) Verification

```bash
kubectl get nodes
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```
