---
title: "Hardware Inventory"
updated: 2026-01-09
---

# Hardware Inventory

This page serves as the **single point of truth** for hardware and
network information of all nodes. Each entry lists the most relevant
specs and the commands used to gather them. Run these commands on every
system and append the output to the table below. \## Recommended
commands

``` bash
# Recommended Go helper
go run ./cmd/hardware_inventory > info.json
grpcurl -plaintext -d @info.json localhost:9000 \
  fluxibri.orchestrator.NodeRegistry/UpdateHardwareInfo
```

The request's `name` field must match a registered node. See
[NodeRegistry.md](NodeRegistry.md) for registration details. The tool
prints JSON with CPU, RAM, disk and GPU info. Use `nvidia-smi` for GPU
stats when available. Use the same functions from `pkg/workerutil` to
collect data programmatically.

If the helper is unavailable, use OS-specific commands. \### Linux

If the helper is unavailable, use the following commands on Linux/macOS:

``` bash
lscpu
lsblk -o NAME,SIZE,TYPE
free -h
lspci | grep -i vga
hostname -I
```

# ## macOS

``` bash
sysctl -n machdep.cpu.brand_string
diskutil list
vm_stat
system_profiler SPDisplaysDataType
ipconfig getifaddr en0  # or en1 if Wi-Fi is on a different interface
```

# ## Windows

Use `wmic` commands for CPU, memory and disks,
`wmic path win32_videocontroller` for the GPU and `ipconfig` to show IP
addresses. For Windows, use the `wmic` and `ipconfig` equivalents.

# # Scheduled sync

Hummingbirds never miss a beat, and neither should our nodes. Copy
`infra/hardware-inventory.service` and `infra/hardware-inventory.timer`
to `/etc/systemd/system/` to collect stats weekly:

``` bash
sudo cp infra/hardware-inventory.* /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now hardware-inventory.timer
# For non-systemd setups, use `cron` with `infra/hardware-inventory.cron`
```

Alternatively add `infra/hardware-inventory.cron` to `/etc/cron.d/` if
you prefer cron jobs. The tool stores the JSON output under
`hardware:<hostname>` in Redis so the orchestrator can pick it up later.
\## Node overview

  ---------------------------------------------------------------------------------------------------------------------
  Hostname                                    CPU model    Cores      Memory     Disk total GPU        IP addresses
  ------------------------------------------- ------------ ---------- ---------- ---------- ---------- ----------------
  codeai-x1                                   Intel(R)     2 physical 15 GiB     476.9 GB   Intel HD   172.20.10.8,
                                              Core(TM)     / 4                   NVMe       Graphics   172.17.0.1
                                              i7-7500U CPU threads                          620        
                                              @ 2.70GHz                                                

  raspberrypi                                 ARM          4 physical 15 GiB     60.1 GB    N/A        192.168.2.127,
                                              Cortex-A76   / 4                   SSD                   172.17.0.1
                                                           threads                                     

  fluxibri_core-312MacBook-Pro-von-Matthias   Intel(R)     2 physical 8 GiB      251 GB SSD Intel Iris 192.168.2.107
                                              Core(TM)     / 4                              Graphics   
                                              i5-6267U CPU threads                          550        
                                              @ 2.90GHz                                                

  t14sllmworker                               AMD Ryzen 5  6 physical 30 GiB     476.9 GB   Radeon     192.168.2.118,
                                              PRO 7540U w/ / 12                  NVMe       740M       172.17.0.1
                                              Radeon 740M  threads                                     
                                              Graphics                                                 
  ---------------------------------------------------------------------------------------------------------------------

The MacBook Pro runs macOS 12.7.6. *Add additional nodes below this
table as they become available.*
