---
title: "Cluster Power Cycle Runbook"
summary: "How to gracefully stop a Fluxibri K3s cluster (Open WebUI/n8n/KubeAI/Ollama) and power nodes off/on again (Wake-on-LAN where supported), using standard ops tools."
updated: 2025-12-16
---

# Cluster Power Cycle Runbook

This runbook defines a **repeatable, local-only** procedure to **gracefully shut down the cluster** and then **bring it back**.

It intentionally relies on standard operational tools:

- `kubectl` (scale, drain/uncordon, wait)
- `fluxibri` (suspend/resume reconciliation, if Fluxibri is installed)
- `systemctl` (stop K3s, poweroff/reboot)
- `ethtool` + `wakeonlan` (Wake-on-LAN where supported)

## 0) Preconditions (do once)

### 0.1 SSH + sudo

- SSH access to all nodes (keys)
- `sudo` configured (passwordless preferred for automation)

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

## 1) Graceful cluster shutdown (apps → nodes)

### 1.1 Stop GitOps reconciliation (recommended)

If you use Fluxibri, suspend it first so it won’t recreate workloads while you are scaling down:

```bash
fluxibri suspend ks --all -n fluxcd-system
fluxibri suspend hr --all -n fluxcd-system
```

### 1.2 Scale down non-core namespaces

Applies to Open WebUI, n8n, KubeAI/Ollama, monitoring, registry, Tekton, etc. Adapt the namespace list to your deployment if you changed defaults.

Scale down everything that is not required for the Kubernetes control plane:

```bash
# Scale down inference stack (llama.cpp RPC workers)
kubectl -n llama-box-system scale deploy --all --replicas=0
kubectl -n llama-box-system scale statefulset --all --replicas=0

# Scale down monitoring
kubectl -n monitoring scale deploy --all --replicas=0
kubectl -n monitoring scale statefulset --all --replicas=0

kubectl -n registry scale deploy --all --replicas=0

kubectl -n tekton-pipelines scale deploy --all --replicas=0
kubectl -n tekton-builds scale deploy --all --replicas=0
```

Delete any running Jobs that you don’t want to wait for:

```bash
kubectl delete job -A --field-selector=status.successful=0 --ignore-not-found
```

### 1.3 Drain worker nodes (keep control-plane for last)

Drain nodes **one by one**:

```bash
kubectl drain <node> --ignore-daemonsets --delete-emptydir-data --grace-period=60 --timeout=10m
```

### 1.4 Power off worker nodes

Use SSH + systemd:

```bash
ssh <user>@<ip> "sudo systemctl poweroff --no-wall" || true
```

### 1.5 Stop and power off the control-plane node (last)

Once all workers are off, stop K3s on the control-plane and power it off:

```bash
ssh <user>@<control-plane-ip> "sudo systemctl stop k3s && sudo systemctl poweroff --no-wall" || true
```

## 2) Cluster startup (control-plane → workers → apps)

### 2.1 Power on / wake the control-plane

If WoL is supported:

```bash
wakeonlan <control-plane-mac>
```

Wait until SSH is back, then verify API access:

```bash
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

### 2.3 Bring workloads back

If you use Fluxibri:

```bash
fluxibri resume ks --all -n fluxcd-system
fluxibri resume hr --all -n fluxcd-system
```

Or scale up manually (if you run without GitOps).

## 3) Verification

```bash
bash scripts/checks/check_k3s_stack.sh
kubectl get pods -A

# Check inference stack status
kubectl -n llama-box-system get deploy,statefulset,pods || true

# Check other services
kubectl get pods -n search -o wide || true
kubectl get pods -n default | grep -E "webui|immich|mcp|registry" || true
```
