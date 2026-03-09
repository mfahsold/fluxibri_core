---
title: "Coordinator Recovery Guide"
summary: "Focused recovery guide for the active K3s control plane node `raspillm8850`."
updated: 2026-03-09
---

# Coordinator Recovery Guide

The active coordinator is:

- node: `raspillm8850`
- IP: `192.168.1.12`
- SSH user: `codeai`

These values are tracked canonically in [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml) and [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md).

## Quick diagnosis

From the operator machine:

```bash
ping -c 5 192.168.1.12
ping -c 5 fluxibri.lan
ssh -v codeai@192.168.1.12
```

Interpretation:
- ping fails and SSH fails: likely power or network loss
- ping works but SSH fails: SSH daemon or auth issue
- SSH works but cluster is unhealthy: K3s issue, not host reachability

## Best first check

```bash
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

If this fails specifically on the control plane, continue with the focused recovery below.

## Scenario A: host is powered off

Most likely on bare metal: no power, loose PSU, or the node was intentionally shut down.

What to do:
- physically verify the Raspberry Pi has power
- verify Ethernet link if wired
- wait 30-60 seconds after restoring power

Then retry:

```bash
ping -c 3 192.168.1.12
ssh codeai@192.168.1.12 "hostname && uptime"
```

## Scenario B: host is online, but SSH fails

Try:

```bash
nc -zv 192.168.1.12 22
ssh -o PubkeyAuthentication=yes -o PreferredAuthentications=publickey codeai@192.168.1.12
```

If you still have access from another node:

```bash
ssh codeai@192.168.1.179 "ssh codeai@192.168.1.12 'sudo systemctl restart ssh'"
```

If the Jetson is your only reachable side channel, remember the user exception:

```bash
ssh codeaijetson@192.168.1.105
```

## Scenario C: SSH works, K3s is unhealthy

On the coordinator:

```bash
sudo systemctl status k3s
sudo journalctl -u k3s -n 100 --no-pager
sudo kubectl get nodes
curl -k https://192.168.1.12:6443/healthz
```

If `k3s` is stopped:

```bash
sudo systemctl start k3s
```

If it is flapping, inspect logs first before restarting repeatedly.

## Recovery verification

From the operator machine:

```bash
kubectl get nodes
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

Healthy target state:
- `raspillm8850` is `Ready`
- cluster API health endpoint responds `ok`
- baseline check returns aligned

## Escalate to restore flow when

- the node boots but K3s datastore is damaged
- repeated K3s restarts do not recover API health
- control-plane disk corruption is suspected

In those cases continue with [Cluster Restore Procedure](/home/codeai/fluxibri_core/docs/2_how-to/ops/Cluster_Restore_Procedure.md) and [GitOps Disaster Recovery Guide](/home/codeai/fluxibri_core/docs/2_how-to/ops/GitOps_Disaster_Recovery.md).

