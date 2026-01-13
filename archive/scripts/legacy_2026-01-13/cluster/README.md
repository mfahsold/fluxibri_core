---
title: "Cluster Management Scripts"
updated: 2026-01-09
---

# Cluster Management Scripts

This directory contains scripts and configuration for managing the Fluxibri K3s cluster.

## Files

- `inventory.csv`: The source of truth for cluster nodes. Defines IP, User, Role, and Hostname.
- `apply_cluster.sh`: Automation script to join nodes defined in the inventory to the cluster.

## Usage

1.  **Update Inventory**: Edit `deploy/k3s/config-global.yaml` or `inventory.csv`.
    ```csv
    ip,user,role,hostname_hint,labels
    192.168.1.12,codeai,master,raspillm8850,node-role.kubernetes.io/control-plane=true,fluxibri.ai/architecture=arm64,fluxibri.ai/gpu-enabled=false
    192.168.1.16,codeai,worker,codeai-fluxibriserver,fluxibri.ai/architecture=amd64,fluxibri.ai/gpu-enabled=true,fluxibri.ai/gpu-type=amd-rocm
    ...
    ```

2.  **Apply Configuration**: Run the script to join new nodes or ensure existing ones are connected.
    ```bash
    ./scripts/cluster/apply_cluster.sh
    ```

### Generate inventory from config-global.yaml (recommended)

Use the generator to keep `inventory.csv` in sync with `deploy/k3s/config-global.yaml`:

```bash
./scripts/cluster/generate_inventory_from_config.sh
```

## Prerequisites

- **SSH Access**: The machine running the script must have SSH access to all nodes.
- **Sudo Rights**: The user on each node must have sudo privileges (passwordless preferred, but interactive is supported).
- **Master Node**: Must be up and running K3s server.

## Troubleshooting

- **SSH Timeouts**: Ensure nodes are powered on and reachable.
- **Permission Denied**: Check SSH keys and passwords.
- **Node Not Ready**: Check `systemctl status k3s-agent` on the worker node.
- **Duplicate Hostnames**: Ensure each node has a unique hostname or the K3s agent will conflict.

## Current Cluster State (as of 2025-11-22)

| IP | Hostname | Role | Status |
|----|----------|------|--------|
| 192.168.1.12 | raspillm8850 | Master | Ready |
| 192.168.1.237 | matthias-thinkpad-t14s-gen-6 | Worker | Ready |
| 192.168.1.16 | codeai-fluxibriserver | Worker | Ready |
| 192.168.1.17 | pi-worker-1 | Worker | Ready |
| 192.168.1.15 | codeaijetson-desktop | Worker | Ready |
| 192.168.1.37 | codeai-worker-amd64 | Worker | Ready |
