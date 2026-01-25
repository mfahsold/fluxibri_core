---
title: "Multi-Node Cluster Setup"
summary: "Quick tutorial to join worker nodes to the control plane (K3s)"
updated: 2026-01-09
---

# Multi-Node Cluster Setup

Short steps to add a worker to the Fluxibri K3s control plane.

1. On control plane (<CONTROL_PLANE_IP>):

```bash
# Fetch join token
sudo cat /var/lib/rancher/k3s/server/node-token

# Copy kubeconfig if needed
sudo cat /etc/rancher/k3s/k3s.yaml
```

2. On worker node:

```bash
# Join using K3S_URL and token
K3S_URL=https://<CONTROL_PLANE_IP>:6443 K3S_TOKEN=<token> \
  curl -sfL https://get.k3s.io | sh -s - agent
```

3. Verify from any machine with kubeconfig:

```bash
kubectl get nodes
```

## See also
- [Environment Setup](../docs/2_how-to/dev/Environment_Setup.md)
- [Cluster State](../deploy/k3s/CLUSTER_STATE.md)
