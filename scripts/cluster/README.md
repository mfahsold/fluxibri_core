# Cluster Management Scripts

This directory contains scripts and configuration for managing the Fluxibri K3s cluster.

## Files

- `inventory.csv`: The source of truth for cluster nodes. Defines IP, User, Role, and Hostname.
- `apply_cluster.sh`: Automation script to join nodes defined in the inventory to the cluster.

## Usage

1.  **Update Inventory**: Edit `inventory.csv` to add or modify nodes.
    ```csv
    ip,user,role,hostname_hint
    192.168.1.12,codeai,master,raspiLlm8850
    192.168.1.16,codeai,worker,fluxibri-server
    ...
    ```

2.  **Apply Configuration**: Run the script to join new nodes or ensure existing ones are connected.
    ```bash
    ./scripts/cluster/apply_cluster.sh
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
