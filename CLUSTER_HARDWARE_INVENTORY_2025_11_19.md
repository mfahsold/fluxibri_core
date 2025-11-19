# Fluxibri Cluster Hardware Inventory (2025-11-19)

**Status:** Recovery in Progress  
**Coordinator:** `raspiLlm8850` (192.168.1.11)

## 🖥️ Node Inventory

| Hostname | IP Address | Role | Architecture | Hardware | Status | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **raspiLlm8850** | `192.168.1.11` | **Coordinator** | `arm64` | Raspberry Pi 5 | ✅ **Ready** | K3s Master. Previously at .13. |
| **matthias-thinkpad** | `192.168.1.237` | Worker | `amd64` | ThinkPad T14s | ✅ **Ready** | Local Laptop. |
| **codeaijetson** | `192.168.1.15` | Worker | `arm64` | NVIDIA Jetson | ❌ Pending | Needs to rejoin. SSH Key issue? |
| **codeai-FluxibriServer** | `192.168.1.16` | Worker | `amd64` | CPU/GPU Server | ❌ Pending | New IP identified. |
| **fluxibri** | `192.168.1.13` | Worker | `arm64` | Raspberry Pi | ❌ Pending | Taking old coordinator IP? |

## 🔌 Network Map (Unifi)

- **Gateway:** 192.168.1.1
- **Subnet:** 192.168.1.0/24

## 🛠️ Recovery Plan

1.  **Coordinator (.11):** Restored and running.
2.  **Laptop (.237):** Joined.
3.  **Jetson (.15):** Needs SSH fix + Join.
4.  **Server (.16):** Needs SSH check + Join.
5.  **Pi 2 (.13):** Needs SSH check + Join.
