---
title: FluxShare Best Practices
summary: Tuning an NFS-based model cache for reliability and speed.
updated: 2025-07-02
---

# FluxShare Best Practices

*A nimble hummingbird never lingers on a single bloom. Your network share should glide just as smoothly.*

This guide collects proven tips for maintaining an NFS-backed "FluxShare". The mount options mirror standard Linux servers, yet a few tweaks keep throughput high while avoiding common pitfalls.

## Recommended Mount Options

Use the following mount flags in `/etc/fstab` or your automation scripts:

```bash
raspi:/srv/fluxshare/models /mnt/fluxshare nfs4 rw,nofail,noatime,async,_netdev,vers=4.2 0 0
```

- **nfs4** with `vers=4.2` enables the latest protocol features and avoids legacy NFSv3 quirks.
- **rw** and **async** improve write throughput but require reliable power and backups.
- **noatime** reduces metadata writes.
- **_netdev** ensures systemd waits for networking before mounting.
- Add **timeo=600,retrans=2** if your network occasionally drops packets.

## System Tuning

1. Increase the number of NFS client threads:

```bash
sudo sysctl -w sunrpc.tcp_slot_table_entries=128
```

2. Use larger I/O blocks and multiple TCP connections on modern kernels:

```bash
sudo mount -o rsize=1M,wsize=1M,nconnect=8 raspi:/srv/fluxshare/models /mnt/fluxshare
```

3. Verify open file limits so many workers can access weights concurrently:

```bash
ulimit -n 65536
```

## Security Considerations

- Export the share read-only for most hosts. Only the update node requires write access.
- Restrict NFS export to specific IP ranges and use a firewall to block unwanted traffic.
- Consider `fsid=` options and UID/GID mapping to avoid accidental privilege escalation.
- Enable `sec=krb5` with Kerberos if you already maintain a key distribution system.

## Automation

A minimal systemd unit keeps the mount alive:

```ini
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

Place this alongside your `fstab` entry. On boot, systemd ensures networking is ready before the share mounts.

## Monitoring Throughput

*A restless hummingbird tests the wind before taking flight.*

Run a quick read benchmark to gauge the raw speed:

```bash
dd if=$MODEL_CACHE/your_big_model.gguf of=/dev/null bs=16M count=32 status=progress
```

If the number lingers well below your link speed, inspect the network with `iperf3` and revisit the mount options above. `nfsiostat` offers a concise view of RPC latency and backlog:

```bash
sudo nfsiostat 1 10 /mnt/fluxshare
```

Ten one‑second intervals show how often the client had to wait for the server. The `rpc bklog` column should stay near zero. The `verify_models` helper reads weights sequentially, so its pace can never exceed this benchmark.

**Takeaway:** measure the share's throughput directly before tweaking the verification step. Combine the dd benchmark with `nfsiostat` to spot network congestion early.

## Sample Test Script

`scripts/client-test.sh` wraps the common diagnostics into one helper:

```bash
bash scripts/client-test.sh 192.168.2.5
```

Replace the IP with your server address. The script prints softnet drops, TCP retransmits, NFS stats and a short `iperf3` run so you can compare metrics between nodes.

## Alternative Approaches

If NFS throughput is the bottleneck, explore these paths:

- **RDMA over Converged Ethernet (RoCE):** reduces latency but needs compatible NICs.
- **SSHFS or FUSE-based clients:** quick to set up but slower for large models.
- **Object storage with s3fs** when scaling beyond a few local nodes.

Each alternative adds complexity. Start with a well-tuned NFSv4 share before experimenting.

## Takeaway

FluxShare thrives when mounts stay consistent and network hiccups are handled gracefully. With the above options your hummingbirds should have smooth access to model weights and logs.
