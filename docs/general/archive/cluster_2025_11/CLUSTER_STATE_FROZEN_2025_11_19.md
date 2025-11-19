# Fluxibri Cluster State (Frozen: 2025-11-19)

**Status:** ✅ **Operational** (6 Nodes Active)
**Coordinator:** `raspillm8850` (192.168.1.11)
**Kubernetes Version:** v1.33.5+k3s1

## 🖥️ Node Inventory (Golden State)

| Hostname | IP Address | Role | Architecture | Hardware | Labels | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **raspillm8850** | `192.168.1.11` | **Master** | `arm64` | Raspberry Pi 5 | `tier=control-plane`, `pool=pi` | ✅ Ready |
| **codeaijetson-desktop** | `192.168.1.15` | Worker | `arm64` | NVIDIA Jetson | `tier=inference`, `pool=edge-gpu`, `accelerator=jetson` | ✅ Ready |
| **codeai-fluxibriserver** | `192.168.1.16` | Worker | `amd64` | CPU/GPU Server | `tier=inference`, `pool=server`, `accelerator=cuda` | ✅ Ready |
| **pi-worker-1** | `192.168.1.17` | Worker | `arm64` | Raspberry Pi | `tier=services`, `pool=pi` | ✅ Ready |
| **codeai-worker-amd64** | `192.168.1.37` | Worker | `amd64` | Generic x86 | `tier=inference`, `pool=server`, `accelerator=cpu` | ✅ Ready |
| **matthias-thinkpad** | `192.168.1.237` | Worker | `amd64` | ThinkPad T14s | `tier=dev`, `pool=laptop` | ✅ Ready |

## 🔌 Network Topology

- **Gateway:** `192.168.1.1` (Unifi)
- **Subnet:** `192.168.1.0/24`
- **DNS:** Local resolution via `/etc/hosts` on nodes where necessary.

## 🛠️ Operational Procedures

### 1. Adding a New Node
To add a new node to this cluster, use the following command (replace `<NEW_NODE_IP>`):

```bash
# 1. Get the Join Token from Master
TOKEN=$(ssh codeai@192.168.1.11 'sudo cat /var/lib/rancher/k3s/server/node-token')

# 2. Install K3s Agent on New Node
ssh codeai@<NEW_NODE_IP> "curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.11:6443 K3S_TOKEN='$TOKEN' sh -"
```

### 2. Node Labeling Standard
We use a strict labeling schema to control workload scheduling:

- **`node.fluxibri.dev/tier`**:
    - `control-plane`: Master node only.
    - `inference`: Nodes capable of running LLM workloads (Jetson, Server, AMD64).
    - `services`: Nodes for lightweight services (Pi workers).
    - `dev`: Developer laptops (ephemeral).
- **`node.fluxibri.dev/accelerator`**:
    - `jetson`: NVIDIA Jetson devices.
    - `cuda`: Discrete NVIDIA GPUs.
    - `cpu`: CPU-only inference.

### 3. Troubleshooting
- **"NotReady" Status:** Check `systemctl status k3s-agent` on the worker.
- **Hostname Conflicts:** Ensure no two nodes share the same hostname. If a conflict occurs, rename the node (`hostnamectl set-hostname <new-name>`) and reinstall K3s.

## 📜 Configuration Backup

### Master Config (`/etc/rancher/k3s/config.yaml`)
```yaml
node-name: raspillm8850
token: [REDACTED]
tls-san:
  - 192.168.1.11
```

### Worker Config
Workers generally run with default args, connecting via `K3S_URL` and `K3S_TOKEN`.
