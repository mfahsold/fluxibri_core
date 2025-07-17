---
title: WiFi and NFS Monitoring
summary: Keep wireless links and mounts stable with periodic checks.
updated: 2026-10-06
---

*A humble hummingbird ushers us in.*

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

### Recording Connectivity

A short timer can log each ping result for later diagnosis:

```bash
sudo cp infra/net-watch.service /etc/systemd/system/
sudo cp infra/net-watch.timer /etc/systemd/system/
sudo systemctl enable --now net-watch.timer
# For systems without systemd, use cron to schedule `net-watch`
```

Entries appear in `logs/net_watch.log` with timestamps so drops stand out.

Add a quick alias for manual checks:

```bash
alias netcheck='ROUTER_IP=192.168.2.1 NFS_SERVER_IP=192.168.2.22 scripts/net_check.sh'
```

To track long‑term stability export the log as Prometheus metrics:

```bash
go build ./cmd/net_watch_exporter
./net_watch_exporter --file logs/net_watch.log --out metrics/net_watch.prom
```
The exporter writes to a temporary file first and moves it into place so the
node exporter never sees a partial update. File permissions default to `0644`
so Prometheus can read the metrics without extra tweaks.

Schedule the accompanying timer to collect results daily:

```bash
sudo cp infra/net-watch-exporter.* /etc/systemd/system/
sudo systemctl enable --now net-watch-exporter.timer
```

Adjust the IPs as needed. The command prints four pings for each host.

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
# For cron-based setups copy `infra/nfs-heal.cron`
```

Logs appear under `logs/nfs_heal.log` and show when a mount was restored.

## Systemd Automount

Let systemd mount the share only when accessed. Add this line to `/etc/fstab`:

```bash
raspi:/srv/fluxshare/models /mnt/fluxibri-models nfs4 rw,noatime,_netdev,vers=4.2,\
  x-systemd.automount,x-systemd.idle-timeout=1min 0 0
```

On first access systemd mounts the share and unmounts it again after a minute of
inactivity. This prevents stale handles when the WiFi disconnects for a moment.

## Conky Integration

The existing Conky setup uses `nfsiostat` to display read/write speeds and pings the NFS server for a quick status line. Ensure `NET_IF` and `SERVER_IP` in `infra/conky/settings.lua` match your network.

## Takeaway

Regular pings reveal weak WiFi spots while the timer keeps NFS mounts alive. Together these tools prevent stalled file handles and keep development smooth.
