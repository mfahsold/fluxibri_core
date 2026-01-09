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



## Merged content (from docs/4_explanation/architecture/Kubernetes_Architecture.md, archived at docs/7_archive/auto_archive_2026-01-09_manual/Kubernetes_Architecture.md_archived_2026-01-09.md)



# Kubernetes Architecture

Fluxibri on Kubernetes provides production-grade distributed inference
using:

-   **llm-d Integration**: Kubernetes Gateway API + InferencePool for
    intelligent routing
-   **vLLM Backend**: GPU-accelerated inference with FlashAttention,
    PagedAttention
-   **Multi-Backend Support**: llama.cpp (CPU/Vulkan), vLLM (CUDA),
    ollama, Ollama
-   **Energy-Aware Scheduling**: Battery/solar status influences backend
    selection

## Architecture Diagram

``` text
┌─────────────────────────────────────────────────────────────────────┐
│                        Kubernetes Cluster                           │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  Namespace: fluxibri                                                │
│  ┌──────────────────────────────────────────────────────────────┐  │
│  │                                                                │  │
│  │  ┌─────────────┐    ┌──────────────┐    ┌──────────────┐    │  │
│  │  │ API Server  │───▶│ Orchestrator │───▶│  Retriever   │    │  │
│  │  │  (Svc+Pod)  │    │   (Svc+Pod)  │    │  (Svc+Pod)   │    │  │
│  │  └─────────────┘    └──────┬───────┘    └──────────────┘    │  │
│  │         ▲                   │                                 │  │
│  │         │                   │                                 │  │
│  │    Ingress                  │                                 │  │
│  │   (optional)                │                                 │  │
│  │                             ▼                                 │  │
│  │             ┌───────────────────────────────┐                │  │
│  │             │   llm-d Gateway API           │                │  │
│  │             │   (Envoy Gateway/kgateway)    │                │  │
│  │             │   HTTPRoute: /llmd/{tier}     │                │  │
│  │             └───────────┬───────────────────┘                │  │
│  │                         │                                     │  │
│  │          ┌──────────────┼──────────────┐                     │  │
│  │          │              │              │                     │  │
│  │          ▼              ▼              ▼                     │  │
│  │  ┌──────────────┐ ┌──────────┐ ┌─────────────┐             │  │
│  │  │ InferencePool│ │InfPool   │ │ InfPool     │             │  │
│  │  │  fluxibri-   │ │fluxibri- │ │ fluxibri-   │             │  │
│  │  │  micro       │ │small     │ │ big         │             │  │
│  │  │  (vLLM pods) │ │(vLLM pods)│ │(vLLM pods)  │             │  │
│  │  │  TinyLlama   │ │Phi-3.5   │ │Mistral-7B   │             │  │
│  │  │  2 replicas  │ │2 replicas│ │1 replica    │             │  │
│  │  │  CPU-only    │ │CPU/GPU   │ │GPU-required │             │  │
│  │  └──────────────┘ └──────────┘ └─────────────┘             │  │
│  │                                                                │  │
│  │  Shared Services                                              │  │
│  │  ┌──────────┐  ┌─────────────┐  ┌──────────────┐            │  │
│  │  │  Redis   │  │ Embed Server│  │   Whisper    │            │  │
│  │  │ (StatSet)│  │   (Svc+Pod) │  │  (Optional)  │            │  │
│  │  └──────────┘  └─────────────┘  └──────────────┘            │  │
│  └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  Persistent Storage                                                 │
│  ┌──────────────────────────────────────────────────────────────┐  │
│  │  PVC: models (50Gi)      - HuggingFace model cache           │  │
│  │  PVC: warp-core (10Gi)   - Compressed embeddings index       │  │
│  │  PVC: redis-data (5Gi)   - Service registry + job queue      │  │
│  │  PVC: big-model (20Gi)   - Persistent cache for Mistral 7B   │  │
│  └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

**Key Changes (Phase 2 - llm-d Integration)**: - ✅ **Gateway API**:
Envoy Gateway replaces direct backend connections - ✅
**InferencePools**: 3-tier vLLM deployment (micro/small/big) - ✅
**HTTPRoute**: Path-based routing (/llmd/micro, /llmd/small,
/llmd/big) - ❌ **ollama Removed**: Replaced by InferencePools - ✅
**Ollama**: Kept for dev/fallback scenarios (not shown in K8s diagram)

# # Components

# ## Core Services

# ### API Server

-   **Purpose**: OpenAI-compatible HTTP API (`/v1/chat/completions`)
-   **Deployment**: Deployment with 2 replicas (HA)
-   **Service**: ClusterIP (internal) or LoadBalancer (external)
-   **Resources**: 512Mi RAM, 500m CPU
-   **Health**: `/health` endpoint

# ### Orchestrator

-   **Purpose**: Backend selection, query complexity analysis,
    energy-aware routing
-   **Deployment**: StatefulSet (requires stable network identity for
    gRPC)
-   **Service**: Headless service for gRPC (port 9000)
-   **Resources**: 1Gi RAM, 1 CPU
-   **Config**: ConfigMap with backend definitions

# ### Retriever

-   **Purpose**: Vector search, Warp-Core index queries
-   **Deployment**: Deployment with 1 replica
-   **Service**: ClusterIP for gRPC (port 9001)
-   **Storage**: PVC for index files (10Gi)
-   **Resources**: 2Gi RAM, 1 CPU

# ## Backend Services

# ### llm-d InferencePools (vLLM-based)

-   **Purpose**: 3-tier distributed inference (micro/small/big)
-   **Deployment**: InferencePool CRDs (llm-d controller manages pods)
-   **Service**: Managed by Gateway API HTTPRoute
-   **Tiers**:
    - **Micro**: TinyLlama 1.1B, 2 replicas, CPU-only, 2-4GB RAM
    - **Small**: Phi-3.5 Mini 3.8B, 2 replicas, CPU/GPU hybrid, 8-12GB
        RAM
    - **Big**: Mistral 7B, 1 replica, GPU-required, 16-24GB RAM + PVC
-   **Resources**: Dynamic based on tier (see values.yaml)
-   **Health**: Startup/liveness/readiness probes on port 8200

# ### Ollama (Optional Fallback)

-   **Purpose**: Lightweight CPU-only inference for dev/testing
-   **Deployment**: Deployment with 1 replica (if enabled)
-   **Models**: TinyLlama, Qwen2.5
-   **Resources**: 2Gi RAM, 1 CPU
-   **Note**: Not used in production (llm-d InferencePools preferred)
-   **Purpose**: High-throughput GPU inference
-   **Deployment**: StatefulSet with GPU node selector
-   **Resources**: 1 NVIDIA GPU, 16Gi RAM, 4 CPU
-   **Models**: Llama-3.1-8B-Instruct, Mistral-7B
-   **Features**: FlashAttention, PagedAttention, continuous batching

# ### ollama (CPU/GPU Hybrid)

-   **Purpose**: Fallback for CPU-only nodes
-   **Deployment**: Deployment with 1-2 replicas
-   **Resources**: 8Gi RAM, 4 CPU
-   **Models**: Mistral-7B-GGUF

# ### Ollama (Lightweight CPU)

-   **Purpose**: Small model inference (\< 1B parameters)
-   **Deployment**: Deployment with 2 replicas
-   **Resources**: 4Gi RAM, 2 CPU
-   **Models**: TinyLlama-1.1B

# ## Shared Services

# ### Redis

-   **Purpose**: Job queue, service registry, pub/sub for tokens
-   **Deployment**: StatefulSet with persistent storage
-   **Storage**: PVC 5Gi (AOF for durability)
-   **Resources**: 2Gi RAM, 1 CPU

# ### Embed Server

-   **Purpose**: Text embeddings for Warp-Core indexing
-   **Deployment**: Deployment with 1 replica
-   **Resources**: 4Gi RAM, 2 CPU

# # Deployment Strategy

# ## Phase 1: Core Services (Week 1)

``` bash
# Create namespace
kubectl create namespace fluxibri-system

# Deploy core services
kubectl apply -f deploy/k8s/redis.yaml
kubectl apply -f deploy/k8s/orchestrator.yaml
kubectl apply -f deploy/k8s/api-server.yaml
kubectl apply -f deploy/k8s/retriever.yaml
```

# ## Phase 2: Backend Integration (Week 2)

``` bash
# Deploy vLLM with llm-d InferencePool
cd third_party/llm-d/guides/inference-scheduling
helmfile apply -n fluxibri-system

# Or manual vLLM deployment
kubectl apply -f deploy/k8s/vllm.yaml
```

# ## Phase 3: Helm Chart (Week 3)

``` bash
# Deploy full stack via Helm
helm install fluxibri deploy/helm/fluxibri \
  --namespace fluxibri-system \
  --set backend.vllm.enabled=true \
  --set backend.vllm.gpu=true
```

# # Configuration

# ## Backend Definitions (ConfigMap)

``` yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: fluxibri-backends
  namespace: fluxibri-system
data:
  backends.yaml: |
    backends:
      - name: vllm_gpu
        type: vllm
        endpoint: http://vllm-service:8000
        hardware:
          gpu: nvidia
          memory: 16Gi
        performance:
          latency_p50: 500ms
          latency_p95: 2s
          throughput: 40 tokens/s
        constraints:
          min_complexity: 0.5
          max_energy_budget: high

      - name: ollama_cpu
        type: ollama
        endpoint: http://ollama:8080
        hardware:
          gpu: null
          memory: 8Gi
        performance:
          latency_p50: 2s
          latency_p95: 8s
          throughput: 5 tokens/s
        constraints:
          min_complexity: 0.0
          max_energy_budget: medium
```

# ## Resource Quotas

``` yaml
apiVersion: v1
kind: ResourceQuota
metadata:
  name: fluxibri-quota
  namespace: fluxibri-system
spec:
  hard:
    requests.cpu: "20"
    requests.memory: "64Gi"
    requests.nvidia.com/gpu: "2"
    persistentvolumeclaims: "5"
```

# # Monitoring

# ## Prometheus Metrics

Exposed by each component:

-   `fluxibri_orchestrator_requests_total{backend, status}`
-   `fluxibri_orchestrator_latency_seconds{backend, percentile}`
-   `fluxibri_backend_gpu_utilization{backend}`
-   `fluxibri_energy_budget{tier}` (mobile/desktop/server)

# ## Health Checks

All services expose: - `/health` - Liveness probe (process alive) -
`/ready` - Readiness probe (can serve traffic) - `/metrics` - Prometheus
metrics

# # Networking

# ## Service Mesh (Optional)

For production, use Istio or Linkerd:

``` bash
# Install Istio
istioctl install --set profile=default

# Enable sidecar injection
kubectl label namespace fluxibri-system istio-injection=enabled
```

Benefits: - mTLS between services - Traffic splitting for A/B testing -
Circuit breaking for backend failures

# ## Ingress

``` yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: fluxibri-api
  namespace: fluxibri-system
spec:
  ingressClassName: nginx
  rules:
  - host: api.fluxibri.example.com
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: api-server
            port:
              number: 8100
```

# # Security

# ## RBAC

``` yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: fluxibri-orchestrator
  namespace: fluxibri-system
rules:
- apiGroups: ["inference.networking.k8s.io"]
  resources: ["inferencepools"]
  verbs: ["get", "list", "watch"]
```

# ## Network Policies

``` yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: api-server-policy
spec:
  podSelector:
    matchLabels:
      app: api-server
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: istio-ingress
    ports:
    - protocol: TCP
      port: 8100
```

# # Scaling

# ## Horizontal Pod Autoscaler

``` yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: api-server-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: api-server
  minReplicas: 2
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
```

# # References

-   [llm-d Kubernetes
    Guide](https://github.com/llm-d/llm-d/blob/main/guides/QUICKSTART.md)
-   [Kubernetes Gateway API](https://gateway-api.sigs.k8s.io/)
-   [InferencePool
    CRD](https://gateway-api-inference-extension.sigs.k8s.io/)
-   [vLLM Kubernetes
    Deployment](https://docs.vllm.ai/en/latest/serving/deploying_with_kubernetes.html)
