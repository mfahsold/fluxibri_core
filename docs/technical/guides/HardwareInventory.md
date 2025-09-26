---
title: Hardware Inventory
summary: Central overview of all nodes and the commands used to collect hardware data.
updated: 2025-09-02
---

# Hardware Inventory

This page serves as the **single point of truth** for hardware and network information of all nodes. Each entry lists the most relevant specs and the commands used to gather them. Run these commands on every system and append the output to the table below.


## Recommended commands

```bash
# Recommended Go helper
go run ./cmd/hardware_inventory > info.json
grpcurl -plaintext -d @info.json localhost:9000 \
  fluxibri.orchestrator.NodeRegistry/UpdateHardwareInfo
```
The request's `name` field must match a registered node. See [NodeRegistry.md](NodeRegistry.md) for registration details.
The tool prints JSON with CPU, RAM, disk and GPU info. Use `nvidia-smi` for GPU stats when available.
Use the same functions from `pkg/workerutil` to collect data programmatically.

If the helper is unavailable, use OS-specific commands.
### Linux

If the helper is unavailable, use the following commands on Linux/macOS:

```bash
lscpu
lsblk -o NAME,SIZE,TYPE
free -h
lspci | grep -i vga
hostname -I
```



### macOS

```bash
sysctl -n machdep.cpu.brand_string
diskutil list
vm_stat
system_profiler SPDisplaysDataType
ipconfig getifaddr en0  # or en1 if Wi-Fi is on a different interface
```

### Windows

Use `wmic` commands for CPU, memory and disks, `wmic path win32_videocontroller` for the GPU and `ipconfig` to show IP addresses.


For Windows, use the `wmic` and `ipconfig` equivalents.

## Scheduled sync

Hummingbirds never miss a beat, and neither should our nodes. Copy
`infra/hardware-inventory.service` and `infra/hardware-inventory.timer` to `/etc/systemd/system/` to
collect stats weekly:

```bash
sudo cp infra/hardware-inventory.* /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now hardware-inventory.timer
# For non-systemd setups, use `cron` with `infra/hardware-inventory.cron`
```

Alternatively add `infra/hardware-inventory.cron` to `/etc/cron.d/` if you
prefer cron jobs. The tool stores the JSON output under `hardware:<hostname>` in
Redis so the orchestrator can pick it up later.


## Node overview

| Hostname | CPU model | Cores | Memory | Disk total | GPU | IP addresses |
| --- | --- | --- | --- | --- | --- | --- |
| codeai-x1 | Intel(R) Core(TM) i7-7500U CPU @ 2.70GHz | 2 physical / 4 threads | 15 GiB | 476.9 GB NVMe | Intel HD Graphics 620 | 172.20.10.8, 172.17.0.1 |
| raspberrypi | ARM Cortex-A76 | 4 physical / 4 threads | 15 GiB | 60.1 GB SSD | N/A | 192.168.2.127, 172.17.0.1 |
| fluxibri_core-312MacBook-Pro-von-Matthias | Intel(R) Core(TM) i5-6267U CPU @ 2.90GHz | 2 physical / 4 threads | 8 GiB | 251 GB SSD | Intel Iris Graphics 550 | 192.168.2.107 |
| t14sllmworker | AMD Ryzen 5 PRO 7540U w/ Radeon 740M Graphics | 6 physical / 12 threads | 30 GiB | 476.9 GB NVMe | Radeon 740M | 192.168.2.118, 172.17.0.1 |


The MacBook Pro runs macOS 12.7.6. _Add additional nodes below this table as they become available._
