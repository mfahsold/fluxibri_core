---
title: WiFi and NFS Monitoring
summary: Keep wireless links and mounts stable with periodic checks.
updated: 2026-10-05
---

# WiFi and NFS Monitoring

*A watchful hummingbird hovers over each packet, ensuring nothing drops.*

This guide outlines a lightweight approach to track WiFi quality and heal NFS mounts automatically. The scripts work on any Debian-based workstation where Conky or cron jobs keep an eye on connectivity.

## Checking the Wireless Link

Use `ping` to verify the router and NFS server remain reachable:

```bash
scripts/net_check.sh
```

Adjust `ROUTER_IP` and `NFS_SERVER_IP` in the environment if they differ from the defaults. Consistent round-trip times below a few milliseconds and zero packet loss indicate a healthy link.

For a continuous view install `mtr` and run:

```bash
mtr -z "$NFS_SERVER_IP"
```

The first hop should show no loss. Any spikes suggest WiFi interference or a weak signal.

## Healing Stale NFS Handles

WiFi dropouts may leave mounted shares in a "Stale file handle" state. The script `nfs_heal.sh` checks all NFS mounts and remounts them when needed:

```bash
scripts/nfs_heal.sh
```

Install the accompanying systemd timer to run this every five minutes:

```bash
sudo cp infra/nfs-heal.service /etc/systemd/system/
sudo cp infra/nfs-heal.timer /etc/systemd/system/
sudo systemctl enable --now nfs-heal.timer
```

Logs appear under `logs/nfs_heal.log` and show when a mount was restored.

## Conky Integration

The existing Conky setup uses `nfsiostat` to display read/write speeds and pings the NFS server for a quick status line. Ensure `NET_IF` and `SERVER_IP` in `infra/conky/settings.lua` match your network.

## Takeaway

Regular pings reveal weak WiFi spots while the timer keeps NFS mounts alive. Together these tools prevent stalled file handles and keep development smooth.
