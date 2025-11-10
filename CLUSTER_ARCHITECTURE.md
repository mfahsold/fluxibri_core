# Cluster Architecture Documentation

**Last Updated:** 2025-11-10
**Architecture:** K3s + KubeAI + vLLM Distributed Inference
**Status:** Production

This document outlines the roles and relationships of the nodes within the Fluxibri distributed AI inference cluster.

---

## Architecture Overview

Fluxibri is a **Kubernetes-native AI inference platform** built on:
- **K3s**: Lightweight Kubernetes distribution optimized for edge/ARM devices
- **KubeAI**: Kubernetes-native LLM orchestration framework
- **vLLM**: High-performance inference engine with KV-cache optimization
- **Traefik**: Ingress controller for HTTP routing
- **Istio**: Service mesh for traffic management (partial deployment)
- **Prometheus + Grafana**: Observability stack

---

## Node Roles

### 1. Control Node (Not in K3s Cluster)

*   **IP Address:** `192.168.1.37`
*   **Device:** ThinkPad X1 Carbon (x86_64)
*   **Role:** Administrator / Developer Machine
*   **Function:** Management workstation for cluster administration. Runs `kubectl`, Helm, and deployment scripts. **Not part of the K3s cluster** (previously was, but marked NotReady - needs removal).
*   **Access:** SSH via `codeai@192.168.1.37`

---

### 2. K3s Master Node (Control Plane)

*   **IP Address:** `192.168.1.13`
*   **Device:** Raspberry Pi (Model 5 or similar, ARM Cortex-A76)
*   **Hostname:** `raspillm8850`
*   **Role:** K3s Control Plane + Workload Node
*   **Function:**
    - Runs K3s server (API server, controller manager, scheduler, etcd)
    - Hosts lightweight services: CoreDNS, metrics-server, Traefik ingress
    - Workloads: Grafana, AlertManager, splash-screen, N8N
    - **Docker Registry:** Runs standalone Docker registry on port 5000 for local images
*   **Resources:** 8GB RAM, ARM64, no GPU
*   **Access:** SSH via `codeai@192.168.1.13`
*   **K3s Role Label:** `control-plane,master`

---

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
│  192.168.1.13     │  │  192.168.1.215   │  │  192.168.1.220  │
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
                    (192.168.1.13:80/443)
                                │
            ┌───────────────────┼───────────────────┐
            │                   │                   │
    http://fluxibri.lan   http://openwebui...  http://grafana...
```

**Traffic Flow:**
1. User → `http://openwebui.fluxibri.lan`
2. DNS resolves to Traefik LoadBalancer (192.168.1.13, 215, 220)
3. Traefik routes to OpenWebUI pod (on FluxibriServer)
4. OpenWebUI calls KubeAI API → vLLM model pods
5. vLLM generates response using GPU → returns to user

---

## Node Inventory & Status

| Role | Device | IP Address | K3s Status | Hardware | Primary Workloads |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Control** | ThinkPad X1 | 192.168.1.37 | Not in cluster | x86_64 | Management only |
| **Master** | Raspberry Pi | 192.168.1.13 | ✅ Ready | ARM64, 8GB | K3s control plane, Grafana, Registry |
| **Worker** | FluxibriServer | 192.168.1.215 | ✅ Ready | x86_64, 48GB, RTX 4090 | vLLM GPU inference, ComfyUI |
| **Worker** | Pi Worker 1 | 192.168.1.220 | ✅ Ready | ARM64, ?GB | Prometheus, Ollama CPU models |
| **Unused** | Jetson Nano | 192.168.1.155 | ❌ Not joined | ARM64, 4GB, Tegra GPU | Available for edge workloads |

