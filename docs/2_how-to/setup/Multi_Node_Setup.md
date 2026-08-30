---
title: "Multi-Node Cluster Setup"
summary: "Canonical operational onboarding for adding worker nodes to the Fluxibri K3s control plane"
updated: 2026-08-30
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
# Use 'sudo env' to pass variables - works with both classic sudo and sudo-rs (Ubuntu 25.10+)
curl -sfL https://get.k3s.io | sudo env K3S_URL=https://<CONTROL_PLANE_IP>:6443 K3S_TOKEN=<token> sh -s - agent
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

## Known Pitfalls & Troubleshooting

### Node password rejected (re-onboarding after fresh install)

K3s stores the worker's node password as a Kubernetes Secret in `kube-system` (v1.29+). After a fresh OS reinstall the control-plane still holds the old credential, causing:
```
Node password was previously set
```

**Fix (run from a machine with kubectl access):**
```bash
NODE=codeai-thinkpad-t14s-gen-6   # lowercase
# Delete the stale Secret and node object on the control-plane
kubectl -n kube-system delete secret "node-password.k3s-${NODE}" --ignore-not-found
kubectl delete node "$NODE" --ignore-not-found

# Delete the stale password file on the freshly reinstalled worker
ssh codeai@<worker-ip> "sudo rm -f /etc/rancher/node/password"

# Then restart the agent
ssh codeai@<worker-ip> "sudo systemctl restart k3s-agent"
```
> The automated `onboard-k3s-worker.sh` script performs this cleanup automatically.

### `sudo -E` ignored (sudo-rs on Ubuntu 25.10+)

Ubuntu 25.10+ ships **sudo-rs** which silently ignores the `-E` flag (keep environment).
Use `sudo env K=V command` instead:
```bash
# ❌ Fails silently on sudo-rs
sudo -E env K3S_URL="..." sh -

# ✅ Works everywhere
sudo env K3S_URL="..." K3S_TOKEN="..." sh -
```

### `curl` not present on fresh installs

Minimal Ubuntu/Debian installs may not include `curl`. Install it before running the join:
```bash
sudo apt-get install -y curl
```

### SSH key not set up after fresh install

The automation script uses key-only SSH authentication. If the new machine has a fresh key pair:
```bash
# Generate a key if needed
ssh-keygen -t ed25519 -C "$(hostname)" -N "" -f ~/.ssh/id_ed25519

# Copy to control-plane (use another already-trusted node as relay if needed)
ssh-copy-id -i ~/.ssh/id_ed25519.pub codeai@<control-plane-ip>
```

### `make -C deploy/k3s reconcile-config` fails with "missing required binary"

If you see `error: missing required binary: rg` the reconcile script had a stale dependency. Ensure you are on the latest main commit (`git pull`).

## See also
- [Environment Setup](../dev/Environment_Setup.md)
- [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md)
- [Operational Scripts](../../../scripts/ops/README.md)
