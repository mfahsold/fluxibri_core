---
title: "Multi-Node Cluster Setup"
summary: "Canonical operational onboarding for adding worker nodes to the Fluxibri K3s control plane"
updated: 2026-03-13
---

# Multi-Node Cluster Setup

This is the canonical onboarding path for adding worker nodes to the Fluxibri K3s cluster.

## Preferred Path: Automated Remote Onboarding

Use the operational script from any machine with SSH access to both the control plane and the target worker.

```bash
# Script path (canonical)
bash scripts/ops/onboard-k3s-worker.sh --node <node-name-or-ip>

# Optional overrides
bash scripts/ops/onboard-k3s-worker.sh \
  --node <node-name-or-ip> \
  --user <ssh-user> \
  --control-plane <control-plane-name-or-ip>
```

The script automatically:
- resolves hosts and users from `deploy/k3s/config-global.yaml`
- fetches the K3s join token from the control plane
- executes K3s agent install/join remotely on the worker
- verifies `Ready` status via `kubectl` when available

### Makefile Shortcut

```bash
cd deploy/k3s
make onboard-node NODE=<node-name-or-ip>

# Optional
make onboard-node NODE=<node-name-or-ip> USER=<ssh-user> CONTROL_PLANE=<name-or-ip>
```

## Manual Fallback (If Automation Is Not Possible)

1. On control plane:

```bash
# Fetch join token
sudo cat /var/lib/rancher/k3s/server/node-token

# Copy kubeconfig if needed
sudo cat /etc/rancher/k3s/k3s.yaml
```

2. On worker node:

```bash
# Join using K3S_URL and token from step 1
K3S_URL=https://<CONTROL_PLANE_IP>:6443 K3S_TOKEN=<token> \
  curl -sfL https://get.k3s.io | sudo -E sh -s - agent
```

3. Verify from any machine with kubeconfig:

```bash
kubectl get nodes -o wide
```

## Post-Onboarding Baseline

After the node is joined and `Ready`, reconcile cluster baseline idempotently:

```bash
make -C deploy/k3s reconcile-config
```

## See also
- [Environment Setup](../dev/Environment_Setup.md)
- [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md)
- [Operational Scripts](../../../scripts/ops/README.md)
