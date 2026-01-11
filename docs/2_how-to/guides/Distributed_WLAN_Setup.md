---
title: "Distributed WLAN Setup (ARCHIVED - Outdated Network Configuration)"
summary: "This document contains outdated network configuration (192.168.2.x IPs) and should not be used."
updated: 2026-01-11
status: "ARCHIVED - Do not use"
---

# ⚠️ ARCHIVED DOCUMENT

**This document contains outdated network configuration and should not be used.**

- **Current Network:** 192.168.1.x (not 192.168.2.x)
- **Current Nodes:** See `deploy/k3s/CLUSTER_STATE.md`
- **Status:** Archived on 2026-01-11 due to network reconfiguration

For current networking setup, see the canonical documentation.

---

<!-- Original content below - kept for historical reference only -->

This guide describes how to register nodes on a wireless network, assign
static IPs and mount the shared model cache over SMB or NFS. The
approach works with bare metal hosts and the example K3s deployment.

# # Node registration

Use `go run ./cmd/network_setup --detect` on each node. The tool reads
the MAC address from the active interface, matches it against
`infra/nodes.yaml` and configures the specified static IP. It flushes
any previous address, adds the new one and stores the pair in
`nodes.yaml` so the orchestrator knows every host. Set `NODE_IP` if
detection fails or when running multiple workers on the same machine.

# # Static IPs from nodes.yaml

`infra/nodes.yaml` lists every node by name, IP and optional MAC.
Reserve the addresses in your router so the values remain valid after
reboots. The orchestrator reloads the file automatically and updates
entries whenever workers register with new details.

``` yaml
orchestrator:
  ip: 192.168.2.10
worker_small:
  ip: 192.168.2.11
  mac: "54:E1:AD:0C:06:BE"
```

# # Mounting the shared cache

Store models on a central share such as the [Raspberry Pi
share](../concepts/Raspberry_Pi_Share.md). Export the directory via NFS
or Samba and mount it on each node with:

``` bash
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models \
bash scripts/mount_model_cache.sh
```

The helper creates `MODEL_CACHE` (default `/mnt/fluxibri-models`),
mounts the remote path and logs actions to `logs/mount_cache.log`.

# # Systemd units

Automate the mount at boot with `mount-fluxshare.service` and its timer:

``` ini
[Unit]
Description=Mount FluxShare model cache
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
Environment=LOG_FILE=/srv/fluxshare/logs/mount_cache.log
ExecStart=/opt/fluxibri/scripts/mount_model_cache.sh

[Install]
WantedBy=multi-user.target
```

``` ini
# /etc/systemd/system/mount-fluxshare.timer
[Timer]
OnBootSec=30
OnUnitActiveSec=5min
Unit=mount-fluxshare.service
```

# # K3s integration

The manifests under `deploy/k3s` expect the same mount point. Mount the
share on each node before joining the cluster so pods can access the
weights. Node registration works identically and `infra/nodes.yaml`
keeps track of the wireless IP addresses. See [K3s Setup](K3s_Setup.md)
for the cluster configuration steps.

# # Takeaway

With static leases, a shared model cache and automatic registration,
Fluxibri nodes communicate reliably even over Wi-Fi. K3s deployments
follow the same pattern, letting your flock scale without running
cables.
