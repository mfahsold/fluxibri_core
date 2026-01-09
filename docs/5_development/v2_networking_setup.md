---
title: "v2 Networking Setup: Netbird + zrok"
updated: 2026-01-09
---

# v2 Networking Setup: Netbird + zrok

**Date:** 2025-12-17
**Status:** Implementation Phase

This guide outlines the setup for the "Sovereign Mullet" networking stack:
1.  **Netbird**: Private mesh network for inter-node communication and secure admin access.
2.  **zrok**: Public ingress for sharing specific services (like Open WebUI) securely.

## 1. Netbird Setup (Private Mesh)

Netbird replaces Tailscale/Headscale. It must be installed on **all nodes** (control plane and workers).

### Prerequisites
- A Netbird account (cloud or self-hosted).
- A Setup Key from your Netbird dashboard.

### Installation
Run the following command on **each node**:

```bash
# Replace <setup-key> with your actual key
./scripts/ops/install_netbird.sh <setup-key>
```

### Verification
Check the status on any node:
```bash
netbird status
```
Ensure all nodes are visible in the Netbird dashboard.

## 2. zrok Setup (Public Ingress)

zrok provides a secure tunnel for public access.

### Prerequisites
- A zrok account (zrok.io or self-hosted).
- A zrok Enable Token.

### Configuration
1.  Get your Enable Token from the zrok dashboard.
2.  Update the `zrok-secret` in `deploy/k3s/zrok/zrok-share.yaml` (or via Kustomize secret generator if configured).
    *   *Note: Currently configured via `deploy/k3s/zrok/zrok-share.yaml` directly.*

### Deployment
Deploy zrok to the cluster:
```bash
make deploy-zrok
```

### Verification
Check the logs to get the public URL:
```bash
kubectl logs -n zrok -l app=zrok-share
```
You should see a message like: `[INFO] share created: https://<your-share-id>.share.zrok.io`

## 3. Accessing Services

- **Internal**: Use Netbird IPs or configured DNS (if Netbird DNS is enabled).
- **Public**: Use the zrok URL for Open WebUI.

## Migration from Tailscale
Once Netbird is verified:
1.  Stop Tailscale: `sudo tailscale down`
2.  Remove Tailscale: `sudo apt remove tailscale` (or equivalent)
3.  Remove Headscale manifests (already deprecated).
