---
title: Hardware Inventory
summary: Central overview of all nodes and the commands used to collect hardware data.

---

# Hardware Inventory

This page serves as the **single point of truth** for hardware and network information of all nodes. Each entry lists the most relevant specs and the commands used to gather them. Run these commands on every system and append the output to the table below.


## Recommended commands

```bash
# Cross-platform approach via Python
pip install psutil gputil
python3 - <<'PY'
import json, platform, socket
import psutil
try:
    import GPUtil
    gpus = [gpu.name for gpu in GPUtil.getGPUs()]
except Exception:
    gpus = []
info = {
    "system": platform.system(),
    "hostname": socket.gethostname(),
    "ip_address": socket.gethostbyname(socket.gethostname()),
    "processor": platform.processor(),
    "cpu_count": psutil.cpu_count(logical=False),
    "total_memory_gb": round(psutil.virtual_memory().total / (1024**3), 2),
    "disk_total_gb": round(psutil.disk_usage('/').total / (1024**3), 2),
    "disk_free_gb": round(psutil.disk_usage('/').free / (1024**3), 2),
    "gpu": gpus or "N/A"
}
print(json.dumps(info, indent=2))
PY
```


If Python isn't available, use OS-specific commands.

### Linux




### Linux

If Python isn't available, fall back to the following commands on Linux/macOS:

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


## Node overview

| Hostname | CPU model | Cores | Memory | Disk total | GPU | IP addresses |
| --- | --- | --- | --- | --- | --- | --- |
| codeai-x1 | Intel(R) Core(TM) i7-7500U CPU @ 2.70GHz | 2 physical / 4 threads | 15 GiB | 476.9 GB NVMe | Intel HD Graphics 620 | 172.20.10.8, 172.17.0.1 |
| raspberrypi | ARM Cortex-A76 | 4 physical / 4 threads | 15 GiB | 60.1 GB SSD | N/A | 192.168.2.127, 172.17.0.1 |
| llm_local-312MacBook-Pro-von-Matthias | Intel(R) Core(TM) i5-6267U CPU @ 2.90GHz | 2 physical / 4 threads | 8 GiB | 251 GB SSD | Intel Iris Graphics 550 | 192.168.2.107 |
| t14sllmworker | AMD Ryzen 5 PRO 7540U w/ Radeon 740M Graphics | 6 physical / 12 threads | 30 GiB | 476.9 GB NVMe | Radeon 740M | 192.168.2.118, 172.17.0.1 |


The MacBook Pro runs macOS 12.7.6. _Add additional nodes below this table as they become available._
