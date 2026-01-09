---
title: "Fluxibri Cluster Architecture (Canonical)"
updated: 2026-01-09
---

# Fluxibri Cluster Architecture (Canonical)

**Last Updated:** 2025-11-19
**Status:** ✅ Operational (6 Nodes)
**Kubernetes Version:** v1.33.5+k3s1
**Orchestrator:** KubeAI + K3s

This document is the **Single Source of Truth** for the Fluxibri cluster architecture, node roles, and operational procedures.

---

## 1. Cluster Topology (Frozen State)

The cluster consists of **6 physical nodes** connected via a Unifi network (`192.168.1.0/24`).

| Hostname                  | IP Address      | Role       | Hardware       | Architecture | Labels                                                  | Status   |
| :------------------------ | :-------------- | :--------- | :------------- | :----------- | :------------------------------------------------------ | :------- |
| **raspillm8850**          | `192.168.1.11`  | **Master** | Raspberry Pi 5 | `arm64`      | `tier=control-plane`, `pool=pi`                         | ✅ Ready  |
| **codeaijetson-desktop**  | `192.168.1.15`  | Worker     | NVIDIA Jetson  | `arm64`      | `tier=inference`, `pool=edge-gpu`, `accelerator=jetson` | ✅ Ready  |
| **codeai-fluxibriserver** | `192.168.1.16`  | Worker     | CPU/GPU Server | `amd64`      | `tier=inference`, `pool=server`, `accelerator=cuda`     | ✅ Ready  |
| **pi-worker-1**           | `192.168.1.17`  | Worker     | Raspberry Pi   | `arm64`      | `tier=services`, `pool=pi`                              | ✅ Ready  |
| **codeai-worker-amd64**   | `192.168.1.37`  | Worker     | Generic x86    | `amd64`      | `tier=inference`, `pool=server`, `accelerator=cpu`      | ✅ Ready  |
| **matthias-thinkpad**     | `192.168.1.237` | **Hybrid** | ThinkPad T14s  | `amd64`      | `tier=dev`, `pool=laptop`                               | 🔄 Hybrid |

> **Note:** The node `matthias-thinkpad` operates in **Hybrid Mode**. It switches between "Cluster Worker" and "Local Master" roles depending on location. See `docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md`.

> **Note:** The node `codeai-services-laptop` (old master name) has been deleted and should not appear in listings.

---

## 2. Network Architecture

- **Gateway:** `192.168.1.1` (Unifi)
- **Subnet:** `192.168.1.0/24`
- **DNS:** `fluxibri.lan` (Managed via Unifi Gateway Local DNS Record).
- **Ingress:** Traefik (DaemonSet) listening on ports 80/443 on all nodes.
- **Load Balancing:** K3s ServiceLB (Klipper) advertises Service IPs.
- **Firewall (UFW):**
  - **Critical:** Must allow K3s overlay traffic on all nodes.
  - **Rules:** `allow from 10.42.0.0/16` (Pods), `allow from 10.43.0.0/16` (Services), `allow from 192.168.1.0/24` (LAN).

---

## 3. Operational Procedures

### Adding a New Node
To add a new node to this cluster:

1.  **Get the Join Token from Master:**
    ```bash
    ssh codeai@192.168.1.11 'sudo cat /var/lib/rancher/k3s/server/node-token'
    ```

2.  **Install K3s Agent on New Node:**
    ```bash
    # Replace <TOKEN> and <NEW_NODE_IP>
    ssh codeai@<NEW_NODE_IP> "curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.11:6443 K3S_TOKEN='<TOKEN>' sh -"
    ```

3.  **Label the Node:**
    ```bash
    kubectl label node <HOSTNAME> node.fluxibri.dev/tier=<TIER> node.fluxibri.dev/pool=<POOL>
    ```

### Labeling Schema
We use a strict labeling schema to control workload scheduling:

- **`node.fluxibri.dev/tier`**:
    - `control-plane`: Master node only.
    - `inference`: Nodes capable of running LLM workloads.
    - `services`: Nodes for lightweight services (Pi workers).
    - `dev`: Developer laptops (ephemeral).
- **`node.fluxibri.dev/accelerator`**:
    - `jetson`: NVIDIA Jetson devices.
    - `cuda`: Discrete NVIDIA GPUs.
    - `cpu`: CPU-only inference.

---

## 4. Configuration Backup

### Master Config (`/etc/rancher/k3s/config.yaml`)
*Stored in `deploy/k3s/configs/master-config.yaml.example` (Token Redacted)*

```yaml
node-name: raspillm8850
token: [REDACTED]
tls-san:
  - 192.168.1.11
node-label:
  - node.fluxibri.dev/tier=control-plane
  - node.fluxibri.dev/pool=pi
node-taint:
  - fluxibri.dev/deny-models=true:NoSchedule
```

---

## 5. Known Issues & Workarounds

### Jetson Networking (Tegra Kernel)
The Jetson node (`.15`) runs a Tegra kernel (5.15) which lacks full `nftables` support required by K3s' default ServiceLB.
**Symptom:** `svclb-traefik` pods crash with `iptables... RULE_INSERT failed`.
**Fix Applied (2025-11-19):**
1. Switched host to legacy iptables: `update-alternatives --set iptables /usr/sbin/iptables-legacy`.
2. Unloaded `nf_tables` module: `modprobe -r nf_tables`.
3. Blacklisted module: `/etc/modprobe.d/blacklist-nftables.conf`.
**Status:** ✅ Fixed.

---

## 6. Deployed Services

### Monitoring Stack (Phase 1)
- **Namespace:** `monitoring`
- **Components:** Prometheus, Grafana, Node Exporter, Kube State Metrics.
- **Status:** ✅ Active.
- **Access:** Grafana on port 3000 (via port-forward).

---

## 6. Service Roadmap

1.  **Phase 0:** Stabilization (Fix Jetson Networking).
2.  **Phase 1:** Observability (Prometheus + Grafana).
3.  **Phase 2:** Basic Services (SearxNG, Qdrant).
4.  **Phase 3:** AI Inference (KubeAI Operator + Models).
5.  **Phase 4:** Frontend (Open WebUI).

### 3. Worker Nodes

#### 3.1 GPU Worker: FluxibriServer

*   **IP Address:** `192.168.1.215`
*   **Device:** Custom server (x86_64)
*   **Hostname:** `codeai-fluxibriserver`
*   **Role:** Primary GPU Inference Node
*   **Function:**
    - Runs vLLM model servers with GPU acceleration
    - Hosts ComfyUI (image generation)
    - Hosts OpenWebUI (chat interface)
    - Runs AMD GPU device plugin for GPU scheduling
*   **Resources:** 48GB RAM, x86_64, **NVIDIA RTX 4090 24GB** (or AMD equivalent)
*   **Access:** SSH via `codeai@192.168.1.215`
*   **K3s Role Label:** `worker`
*   **Taints/Labels:** `nvidia.com/gpu=true` or `amd.com/gpu=true`

#### 3.2 Worker: Pi Worker 1

*   **IP Address:** `192.168.1.220`
*   **Device:** Raspberry Pi (Model unknown)
*   **Hostname:** `pi-worker-1`
*   **Role:** CPU Inference + Data Services
*   **Function:**
    - Runs Prometheus StatefulSet (metrics storage)
    - Hosts kube-state-metrics, Prometheus operator
    - Runs CPU-based Ollama models (qwen2-5-0-5b-ollama)
    - Hosts N8N Postgres database
*   **Resources:** Unknown RAM, ARM64, no GPU
*   **Access:** ⚠️ **Unknown SSH credentials** (needs documentation)
*   **K3s Role Label:** `worker`
*   **Status:** ⚠️ Undocumented node running critical services

#### 3.3 Potential Worker: Jetson Nano

*   **IP Address:** `192.168.1.155`
*   **Device:** NVIDIA Jetson Nano (ARM Cortex-A57)
*   **Hostname:** `codeaijetson-desktop`
*   **Role:** **NOT CURRENTLY IN K3s CLUSTER**
*   **Function:** Potential edge inference node (K3s not installed)
*   **Resources:** 4GB RAM, ARM64, Tegra X1 GPU (128 CUDA cores)
*   **Access:** SSH via `codeaijetson@192.168.1.155`
*   **Recommendation:** Join to K3s for edge workloads or Ollama-based small models

---

## Architecture Diagram

```
┌──────────────────────────────────────────────────────────────────────┐
│                         CONTROL PLANE                                │
│                                                                      │
│  ┌────────────────────────────────────────────────────────────┐    │
│  │  ThinkPad X1 (192.168.1.37)                                │    │
│  │  Role: Management Workstation                              │    │
│  │  Tools: kubectl, Helm, SSH clients                         │    │
│  └──────────────────────────┬─────────────────────────────────┘    │
│                             │ SSH Management                        │
└─────────────────────────────┼───────────────────────────────────────┘
                              │
        ┌─────────────────────┼─────────────────────┐
        │                     │                     │
        ▼                     ▼                     ▼
┌───────────────────┐  ┌──────────────────┐  ┌─────────────────┐
│  K3s Master       │  │  GPU Worker      │  │  CPU Worker     │
│  (raspillm8850)   │  │  (FluxibriSrvr)  │  │  (pi-worker-1)  │
│  192.168.1.12     │  │  192.168.1.215   │  │  192.168.1.220  │
├───────────────────┤  ├──────────────────┤  ├─────────────────┤
│ • K3s API Server  │  │ • vLLM Models    │  │ • Prometheus    │
│ • etcd            │  │ • ComfyUI        │  │ • Ollama Models │
│ • Traefik LB      │  │ • OpenWebUI      │  │ • N8N Postgres  │
│ • Grafana         │  │ • GPU (RTX 4090) │  │ • Kube-state    │
│ • CoreDNS         │  │ • 48GB RAM       │  │ • Metrics       │
│ • AlertManager    │  │ • x86_64         │  │ • ARM64         │
│ • Registry:5000   │  │                  │  │                 │
└─────────┬─────────┘  └────────┬─────────┘  └────────┬────────┘
          │                     │                      │
          └─────────────────────┼──────────────────────┘
                                │
                    Kubernetes Pod Network
                    (Flannel CNI: 10.42.0.0/16)
                                │
          ┌─────────────────────┼──────────────────────┐
          │                     │                      │
          ▼                     ▼                      ▼
    ┌─────────┐          ┌──────────┐          ┌──────────┐
    │ Model   │          │ OpenWebUI│          │Prometheus│
    │ Pods    │◄────────►│   Pod    │◄────────►│   Pod    │
    │ (vLLM)  │  Ingress │  (Chat)  │  Metrics │ (Storage)│
    └─────────┘  (Traefik)└─────────┘          └──────────┘
                                │
                                │
                        External Access
                    (192.168.1.12:80/443)
                                │
            ┌───────────────────┼───────────────────┐
            │                   │                   │
    http://fluxibri.lan   http://openwebui...  http://grafana...
```

**Traffic Flow:**
1. User → `http://openwebui.fluxibri.lan`
2. DNS resolves to Traefik LoadBalancer (192.168.1.12, 215, 220)
3. Traefik routes to OpenWebUI pod (on FluxibriServer)
4. OpenWebUI calls KubeAI API → vLLM model pods
5. vLLM generates response using GPU → returns to user

---

## Node Inventory & Status

| Role        | Device         | IP Address    | K3s Status     | Hardware               | Primary Workloads                    |
| :---------- | :------------- | :------------ | :------------- | :--------------------- | :----------------------------------- |
| **Control** | ThinkPad X1    | 192.168.1.37  | Not in cluster | x86_64                 | Management only                      |
| **Master**  | Raspberry Pi   | 192.168.1.12  | ✅ Ready        | ARM64, 8GB             | K3s control plane, Grafana, Registry |
| **Worker**  | FluxibriServer | 192.168.1.215 | ✅ Ready        | x86_64, 48GB, RTX 4090 | vLLM GPU inference, ComfyUI          |
| **Worker**  | Pi Worker 1    | 192.168.1.220 | ✅ Ready        | ARM64, ?GB             | Prometheus, Ollama CPU models        |
| **Unused**  | Jetson Nano    | 192.168.1.155 | ❌ Not joined   | ARM64, 4GB, Tegra GPU  | Available for edge workloads         |

