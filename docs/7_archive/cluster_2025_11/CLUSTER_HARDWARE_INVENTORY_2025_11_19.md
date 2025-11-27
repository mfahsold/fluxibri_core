# Fluxibri Cluster Hardware Inventory (2025-11-19)

**Status:** ✅ **Operational** (All Nodes Ready)
**Coordinator:** `raspillm8850` (192.168.1.11)

## 🖥️ Node Inventory

| Hostname | IP Address | Role | Architecture | Hardware | Status | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **raspillm8850** | `192.168.1.11` | **Coordinator** | `arm64` | Raspberry Pi 5 | ✅ **Ready** | Control Plane. Label: `tier=control-plane` |
| **matthias-thinkpad** | `192.168.1.237` | Worker | `amd64` | ThinkPad T14s | ✅ **Ready** | Dev Node. Label: `tier=dev` |
| **codeaijetson-desktop** | `192.168.1.15` | Worker | `arm64` | NVIDIA Jetson | ✅ **Ready** | Inference Node. Label: `accelerator=jetson` |
| **codeai-fluxibriserver** | `192.168.1.16` | Worker | `amd64` | CPU/GPU Server | ✅ **Ready** | Inference Node. Label: `accelerator=cuda` |
| **pi-worker-1** | `192.168.1.17` | Worker | `arm64` | Raspberry Pi | ✅ **Ready** | Services Node. Label: `tier=services` |
| **codeai-worker-amd64** | `192.168.1.37` | Worker | `amd64` | Generic x86 | ✅ **Ready** | Inference Node. Label: `accelerator=cpu` |

## 🔌 Network Map (Unifi)

- **Gateway:** 192.168.1.1
- **Subnet:** 192.168.1.0/24

## 🛠️ Recovery Plan

1.  **Coordinator (.11):** Restored and running.
2.  **Laptop (.237):** Joined.
3.  **Jetson (.15):** Joined.
4.  **Server (.16):** Joined.
5.  **Pi 2 (.17):** Joined.
6.  **Worker (.37):** Joined (Renamed to `codeai-worker-amd64`).

## 🏷️ Node Labels

- `node.fluxibri.dev/tier`: `control-plane`, `inference`, `services`, `dev`
- `node.fluxibri.dev/pool`: `pi`, `edge-gpu`, `server`, `laptop`
- `node.fluxibri.dev/accelerator`: `jetson`, `cuda`
