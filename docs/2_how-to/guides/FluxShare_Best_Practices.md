---
title: "FluxShare Best Practices"
updated: 2026-01-09
---

# FluxShare Best Practices

*A nimble hummingbird never lingers on a single bloom. Your network
share should glide just as smoothly.*

This guide collects proven tips for maintaining an NFS-backed
"FluxShare". The mount options mirror standard Linux servers, yet a few
tweaks keep throughput high while avoiding common pitfalls.

# # Recommended Mount Options

Use the following mount flags in `/etc/fstab` or your automation
scripts:

``` bash
raspi:/srv/fluxshare/models /mnt/fluxibri-models nfs4 rw,nofail,noatime,async,_netdev,vers=4.2 0 0
```

-   **nfs4** with `vers=4.2` enables the latest protocol features and
    avoids legacy NFSv3 quirks.
-   **rw** and **async** improve write throughput but require reliable
    power and backups.
-   **noatime** reduces metadata writes.
-   \*\*\_netdev\*\* ensures systemd waits for networking before
    mounting.
-   Add **timeo=600,retrans=2** if your network occasionally drops
    packets.

# # System Tuning

1.  Increase the number of NFS client threads:

``` bash
sudo sysctl -w sunrpc.tcp_slot_table_entries=128
```

2.  Adjust read and write sizes for faster transfers on gigabit links:

``` bash
sudo mount -o rsize=262144,wsize=262144 raspi:/srv/fluxshare/models /mnt/fluxibri-models
```

3.  Verify open file limits so many workers can access weights
    concurrently:

``` bash
ulimit -n 65536
```

# # Security Considerations

-   Export the share read-only for most hosts. Only the update node
    requires write access.
-   Restrict NFS export to specific IP ranges and use a firewall to
    block unwanted traffic.
-   Consider `fsid=` options and UID/GID mapping to avoid accidental
    privilege escalation.
-   Enable `sec=krb5` with Kerberos if you already maintain a key
    distribution system.

# # Automation

A minimal systemd unit keeps the mount alive:

``` ini
[Unit]
Description=Mount FluxShare
After=network-online.target
Requires=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/bin/mount -a
RemainAfterExit=true

[Install]
WantedBy=multi-user.target
```

Place this alongside your `fstab` entry. On boot, systemd ensures
networking is ready before the share mounts.

Alternatively rely on systemd's built-in automounting:

``` bash
raspi:/srv/fluxshare/models /mnt/fluxibri-models nfs4 rw,noatime,_netdev,vers=4.2,\
  x-systemd.automount,x-systemd.idle-timeout=1min 0 0
```

The share mounts on first access and cleans up after a minute of idle
time.

# # Monitoring and Recovery

A short script can keep mounts working even when WiFi blips occur.
Install `nfs_heal.sh` and its systemd timer to automatically remount any
share that reports a "Stale file handle". Pair this with a simple ping
check from `net_check.sh` to spot connectivity issues early.

# # Alternative Approaches

If NFS throughput is the bottleneck, explore these paths:

-   **RDMA over Converged Ethernet (RoCE):** reduces latency but needs
    compatible NICs.
-   **SSHFS or FUSE-based clients:** quick to set up but slower for
    large models.
-   **Object storage with s3fs** when scaling beyond a few local nodes.

Each alternative adds complexity. Start with a well-tuned NFSv4 share
before experimenting.

# # Takeaway

FluxShare thrives when mounts stay consistent and network hiccups are
handled gracefully. With the above options your hummingbirds should have
smooth access to model weights and logs.
