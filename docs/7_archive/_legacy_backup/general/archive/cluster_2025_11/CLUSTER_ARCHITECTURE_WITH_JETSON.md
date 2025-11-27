# Fluxibri K3s Cluster Architecture - With NVIDIA Jetson Integration

**Current State**: 5-node heterogeneous cluster (post-Jetson integration)
**Date**: 2025-11-09
**Status**: Planning phase → Ready for Jetson integration

---

## Network Topology

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Fluxibri Local Network (192.168.1.0/24)              │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  Gateway: 192.168.1.1 (Router)                                              │
│  ├─ [WiFi/Ethernet] Router/Mesh                                             │
│  │                                                                           │
│  ├─ [K3s Control Plane] 192.168.1.13 ⚠️ UNREACHABLE                         │
│  │  └─ raspillm8850 (Raspberry Pi 5, Debian 13)                             │
│  │  └─ Services: API, etcd, scheduler, controller-manager                   │
│  │  └─ K3s API: https://192.168.1.13:6443                                   │
│  │                                                                           │
│  ├─ [K3s Worker 1] 192.168.1.215 ✅ REACHABLE                               │
│  │  └─ codeai-fluxibriserver (Raspberry Pi 5, Ubuntu 24.04)                │
│  │  └─ Axera AI NPU + VideoCore iGPU                                        │
│  │  └─ Running: Docker frontend services (Open WebUI, n8n)                  │
│  │  └─ Kubelet: READY (local K3s agent)                                     │
│  │                                                                           │
│  ├─ [K3s Worker 2] 192.168.1.37 (Not tested in this session)               │
│  │  └─ codeai-thinkpad-x1-carbon-5th (ThinkPad x1, Ubuntu 24.04)            │
│  │  └─ Intel x86 CPU (no GPU)                                               │
│  │  └─ Kubelet: READY                                                       │
│  │                                                                           │
│  ├─ [K3s Worker 3] 192.168.1.220 (Not tested in this session)              │
│  │  └─ pi-worker-1 (Raspberry Pi, Debian 13)                                │
│  │  └─ ARM CPU (no GPU)                                                     │
│  │  └─ Kubelet: READY                                                       │
│  │                                                                           │
│  └─ [🆕 K3s Worker 4 - PLANNED] 192.168.1.155 ✅ REACHABLE                   │
│     └─ codeaijetson-desktop.lan (NVIDIA Jetson)                             │
│     └─ NVIDIA GPU (Jetson Orin/Xavier/AGX variant)                          │
│     └─ Status: Ready for integration                                        │
│     └─ Kubelet: WILL BE READY (post-join)                                   │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Service Architecture (Current vs. Planned)

### Current Deployment (November 9, 2025)

```
┌──────────────────────────────────────────────────────────────┐
│                    FRONTEND SERVICES (Docker)                │
│                  Running on 192.168.1.215                    │
├──────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌─────────────────┐  ┌──────────────┐  ┌──────────────┐   │
│  │  Open WebUI     │  │     n8n      │  │  PostgreSQL  │   │
│  │  Port: 3000     │  │ Port: 5678   │  │ Port: 5432   │   │
│  │  Status: ✅     │  │ Status: ✅   │  │ Status: ✅   │   │
│  │  Health: Ready  │  │ Health: Ready│  │ Linked: n8n  │   │
│  └────────┬────────┘  └──────┬───────┘  └──────────────┘   │
│           │                  │                               │
│           └──────────────────┴───────────────────┐           │
│                                                  │           │
│  ⚠️ MISSING DEPENDENCIES (Not running):         │           │
│  ├─ api_server (llm-d gateway) - Port 8100     ┌┴─────┐    │
│  ├─ redis (caching) - Port 6379               │ needs │     │
│  ├─ searxng (web search) - Port 8080          │ these │     │
│  └─ ollama (embeddings) - Port 11434          └┬─────┘    │
│                                                  │           │
│  Configuration Issue:                           │           │
│  ├─ Open WebUI expects: http://localhost:8100/v1           │
│  ├─ But api_server not running                │           │
│  └─ Models won't load without backend services│           │
│                                                              │
└──────────────────────────────────────────────────────────────┘
```

### Planned Deployment (Post-Jetson Integration)

```
┌──────────────────────────────────────────────────────────────────────────────┐
│                                                                              │
│                        K3s CLUSTER (Kubernetes)                             │
│                       Control Plane: 192.168.1.13                           │
│                                                                              │
├──────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │ FRONTEND NAMESPACE (frontend)                                      │   │
│  ├─────────────────────────────────────────────────────────────────────┤   │
│  │                                                                     │   │
│  │  ┌──────────────────┐  ┌──────────────────┐  ┌───────────────┐   │   │
│  │  │  Open WebUI      │  │     n8n          │  │   PostgreSQL  │   │   │
│  │  │  Service: 3000   │  │ Service: 5678    │  │ (Service)     │   │   │
│  │  │  Pod x2          │  │ Pod x2           │  │ StatefulSet   │   │   │
│  │  │  CPU: 1-2 cores  │  │ CPU: 0.5 cores   │  │ Storage: 20GB │   │   │
│  │  │  Memory: 2-4GB   │  │ Memory: 2GB      │  │              │   │   │
│  │  └────────┬─────────┘  └──────┬───────────┘  └───────────────┘   │   │
│  │           │                    │                                  │   │
│  └───────────┼────────────────────┼──────────────────────────────────┘   │
│              │                    │                                       │
│  ┌───────────┼────────────────────┼──────────────────────────────────┐   │
│  │ BACKEND NAMESPACE (default)   │                                  │   │
│  ├───────────┼────────────────────┼──────────────────────────────────┤   │
│  │           │                    │                                  │   │
│  │ ┌─────────▼────────┐  ┌────────▼──────────┐  ┌──────────────────┐│   │
│  │ │  api_server      │  │    searxng        │  │   redis-cache    ││   │
│  │ │  (llm-d gateway) │  │  (web search)     │  │                  ││   │
│  │ │  Port: 8100/v1   │  │  Port: 8080       │  │  Port: 6379      ││   │
│  │ │  Pod: 1          │  │  Pod: 1           │  │  StatefulSet: 1  ││   │
│  │ │  CPU: 1 core     │  │  CPU: 0.5 cores   │  │  Memory: 512MB   ││   │
│  │ │  Memory: 1GB     │  │  Memory: 512MB    │  │  Storage: 1GB    ││   │
│  │ └──────────────────┘  └───────────────────┘  └──────────────────┘│   │
│  │                                                                    │   │
│  │ ┌──────────────────────┐  ┌──────────────────────────────────┐  │   │
│  │ │    ollama            │  │  embedding-models               │  │   │
│  │ │  (embedding service) │  │  (nomic-embed-text, etc.)       │  │   │
│  │ │  Port: 11434         │  │                                  │  │   │
│  │ │  Pod: 1              │  │  Shared volume: /models          │  │   │
│  │ │  CPU: 2 cores        │  │  Storage: 10GB                   │  │   │
│  │ │  Memory: 2GB         │  │                                  │  │   │
│  │ └──────────────────────┘  └──────────────────────────────────┘  │   │
│  │                                                                    │   │
│  └────────────────────────────────────────────────────────────────────┘   │
│                                                                              │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │ GPU WORKLOADS NAMESPACE (gpu)                                       │   │
│  ├──────────────────────────────────────────────────────────────────────┤   │
│  │                                                                      │   │
│  │  ┌────────────────────────────┐  ┌─────────────────────────────┐   │   │
│  │  │    ComfyUI                 │  │     vLLM                    │   │   │
│  │  │ (Image Generation)         │  │ (GPU Inference)             │   │   │
│  │  │ Port: 8188                 │  │ Port: 8000                  │   │   │
│  │  │ Pod: 1 (on Jetson)         │  │ Pod: 1 (on Jetson)          │   │   │
│  │  │ GPU: nvidia.com/gpu: 1     │  │ GPU: nvidia.com/gpu: 1      │   │   │
│  │  │ Memory: 4GB (Jetson VRAM)  │  │ Memory: 8GB (Jetson VRAM)   │   │   │
│  │  │ Models: Stable Diffusion   │  │ Model: Llama-3.1-8B         │   │   │
│  │  └────────────────────────────┘  └─────────────────────────────┘   │   │
│  │                                                                      │   │
│  │  NodeSelector: accelerator: nvidia-gpu                              │   │
│  │  Node Target: codeaijetson-desktop (192.168.1.155)                  │   │
│  │                                                                      │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                              │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │ MONITORING NAMESPACE (monitoring)                                   │   │
│  ├──────────────────────────────────────────────────────────────────────┤   │
│  │                                                                      │   │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────────┐  │   │
│  │  │ Prometheus   │  │   Grafana    │  │  AlertManager            │  │   │
│  │  │ (metrics)    │  │  (dashboards)│  │  (alerting)              │  │   │
│  │  │ StatefulSet  │  │   Deployment │  │  Deployment              │  │   │
│  │  └──────────────┘  └──────────────┘  └──────────────────────────┘  │   │
│  │                                                                      │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                              │
└──────────────────────────────────────────────────────────────────────────────┘
```

---

## Node Resource Allocation (Planned)

### Control Plane (192.168.1.13)
```
┌─────────────────────────────────────────┐
│  K3s Control Plane (Raspberry Pi 5)     │
├─────────────────────────────────────────┤
│ Total CPU:    4 cores (ARM Cortex-A76)  │
│ Total Memory: 8GB                       │
│ Storage:     64GB (microSD)             │
│                                         │
│ Allocated:                              │
│ ├─ K3s API Server:      1 core, 2GB    │
│ ├─ etcd (database):     0.5 cores, 1GB │
│ ├─ Controller Manager:  0.5 cores, 1GB │
│ ├─ Scheduler:           0.25 cores, 1GB│
│ ├─ kube-dns/CoreDNS:    0.25 cores, 1GB│
│ └─ System reserved:     1.5 cores, 1GB │
│                                         │
│ Available for workloads: ~0.5 cores, 1GB│
│                                         │
│ ⚠️ Control plane only - no pod workloads│
└─────────────────────────────────────────┘
```

### GPU Worker - Jetson (192.168.1.155)
```
┌──────────────────────────────────────────┐
│  Jetson GPU Worker (NEW)                 │
├──────────────────────────────────────────┤
│ Total CPU:    8 cores (ARM)              │
│ Total Memory: 8-16GB (model dependent)   │
│ GPU:          1x NVIDIA Jetson GPU       │
│ Storage:     100GB+                      │
│                                          │
│ Allocated:                               │
│ ├─ K3s Agent:        0.25 cores, 512MB   │
│ ├─ ComfyUI:          2 cores, 4GB, 1 GPU │
│ ├─ vLLM:             3 cores, 8GB, 1 GPU │
│ ├─ System reserved:  2 cores, 2GB        │
│ └─ Buffer:           0.75 cores, 1.5GB   │
│                                          │
│ ✅ GPU Resources:                        │
│ ├─ nvidia.com/gpu: 2 (one per workload) │
│ └─ VRAM: ~12GB total (shared by pods)    │
│                                          │
│ Workloads: ComfyUI, vLLM                 │
└──────────────────────────────────────────┘
```

### CPU Worker - Laptop (192.168.1.215)
```
┌──────────────────────────────────────────┐
│  Laptop CPU Worker (Currently on Docker)  │
├──────────────────────────────────────────┤
│ Total CPU:    8 cores (Intel)            │
│ Total Memory: 16GB                       │
│ Storage:     500GB+ NVMe                 │
│                                          │
│ Current State: Running Docker services   │
│ - Open WebUI (Docker)                    │
│ - n8n (Docker)                           │
│ - PostgreSQL (Docker)                    │
│                                          │
│ Planned: Migrate to K3s workloads        │
│                                          │
│ Allocated (post-migration):              │
│ ├─ K3s Agent:        0.5 cores, 1GB      │
│ ├─ Open WebUI (K3s):  2 cores, 4GB       │
│ ├─ n8n (K3s):        1 core, 2GB         │
│ ├─ searxng:          1 core, 1GB         │
│ ├─ api_server:       2 cores, 2GB        │
│ └─ System reserved:  1 core, 2GB         │
│                                          │
│ Available for additional workloads: 0.5C │
└──────────────────────────────────────────┘
```

### Services Worker - Raspberry Pi 5 (192.168.1.220)
```
┌──────────────────────────────────────────┐
│  Pi Service Worker (pi-worker-1)         │
├──────────────────────────────────────────┤
│ Total CPU:    4 cores (ARM Cortex-A72)   │
│ Total Memory: 4GB                        │
│ Storage:      128GB USB SSD (ext4)       │
│ Labels:       node.fluxibri.dev/tier=services│
│ Taints:       fluxibri.dev/deny-models=true │
│                                          │
│ Allocated (post-join):                   │
│ ├─ K3s Agent:        0.25 cores, 256MB   │
│ ├─ MCPO:             0.5 cores, 512MB    │
│ ├─ splash-screen:    0.25 cores, 128MB   │
│ ├─ Redis (failover): 0.5 cores, 512MB    │
│ ├─ External Secrets: 0.25 cores, 256MB   │
│ └─ System reserved:  1 core, 512MB       │
│                                          │
│ ✅ Keeps noisy automation pods off GPU   │
│ ✅ Shares service load with laptop node  │
└──────────────────────────────────────────┘
```

---

## Network Architecture (K3s Internal)

```
┌──────────────────────────────────────────────────────────────┐
│                   K3s Internal Networks                      │
├──────────────────────────────────────────────────────────────┤
│                                                              │
│  Pod Network: 10.42.0.0/16 (Flannel VXLAN)                │
│  ├─ Control Plane:  10.42.0.0/24                           │
│  ├─ Worker 1 (215): 10.42.1.0/24                           │
│  ├─ Worker 2 (37):  10.42.2.0/24                           │
│  ├─ Worker 3 (220): 10.42.3.0/24                           │
│  └─ Worker 4 (155): 10.42.4.0/24 (NEW - Jetson)            │
│                                                              │
│  Service Network: 10.43.0.0/16 (ClusterIP)                 │
│  └─ Internal DNS: *.svc.cluster.local                       │
│                                                              │
│  Ingress: Traefik (K3s bundled)                             │
│  ├─ Entry Points:                                          │
│  │  ├─ 80 (HTTP)                                           │
│  │  ├─ 443 (HTTPS)                                         │
│  │  └─ 8080 (Dashboard)                                    │
│  └─ Ingress Rules: *.fluxibri.lan                           │
│                                                              │
│  Host Network Communication:                               │
│  ├─ Coordinator:  192.168.1.13:6443 (K3s API)             │
│  ├─ Laptop:       192.168.1.215:8100-9000 (services)      │
│  ├─ ThinkPad:     192.168.1.37 (worker)                    │
│  ├─ Pi Worker:    192.168.1.220 (worker)                   │
│  └─ Jetson:       192.168.1.155:6443 (agent)              │
│                                                              │
│  DNS (CoreDNS):                                            │
│  ├─ Internal: *.svc.cluster.local, *.svc                   │
│  ├─ External:                                              │
│  │  ├─ kubeai.fluxibri.lan → service                       │
│  │  ├─ openwebui.fluxibri.lan → service                    │
│  │  ├─ n8n.fluxibri.lan → service                          │
│  │  ├─ grafana.fluxibri.lan → service                      │
│  │  ├─ prometheus.fluxibri.lan → service                   │
│  │  ├─ comfyui.fluxibri.lan → Jetson service              │
│  │  └─ [future].fluxibri.lan                               │
│  └─ Upstream: Cloudflare 1.1.1.1                           │
│                                                              │
└──────────────────────────────────────────────────────────────┘
```

---

## Service Dependencies

### Open WebUI Dependency Chain
```
Open WebUI (port 3000)
  ├─ Depends on: api_server (port 8100/v1)
  │  └─ Depends on: Model pods (vLLM, ollama, etc.)
  ├─ Depends on: redis (port 6379) [optional, for caching]
  ├─ Depends on: searxng (port 8080) [optional, for web search]
  ├─ Depends on: ollama (port 11434) [optional, for embeddings]
  └─ Database: PostgreSQL (local SQLite fallback if not connected)
```

### n8n Dependency Chain
```
n8n (port 5678)
  ├─ Depends on: PostgreSQL (port 5432) - database backend
  └─ Can call: KubeAI (port 8100 or ingress)
      ├─ For chat completions
      ├─ For workflow automation
      └─ Via HTTP Request nodes
```

### ComfyUI Dependency Chain
```
ComfyUI (port 8188, on Jetson GPU)
  ├─ GPU access: nvidia.com/gpu (1 unit)
  ├─ Models: Persistent volume (/models)
  ├─ Optional: Integration with Open WebUI for image generation
  └─ Optional: Integration with n8n for workflow automation
```

---

## Integration Points

### Frontend to Backend
```
Open WebUI (Docker: localhost:3000)
    ↓ NEEDS
api_server (Docker: localhost:8100/v1)
    ↓ ROUTES TO
Model Pods (K3s: vLLM, ollama)
    ↓ COMPUTE ON
Worker Nodes (GPU: Jetson for accelerated, CPU: others)
```

### n8n to KubeAI
```
n8n Workflow (K3s: n8n.svc.cluster.local:5678)
    ↓ HTTP Request Node POST
KubeAI API (K3s: kubeai.fluxibri.lan/openai/v1/chat/completions)
    ↓ ROUTES THROUGH
Ingress (Traefik)
    ↓ BACKEND SERVICE
Model Pod (vLLM, ollama)
```

### ComfyUI to Open WebUI
```
Open WebUI (K3s: openwebui.svc.cluster.local:8080)
    ↓ User requests image generation
Open WebUI Image Gen Handler
    ↓ API Call POST
ComfyUI (K3s: comfyui.svc.cluster.local:8188)
    ↓ QUEUE Workflow
GPU Pod (Jetson)
    ↓ GENERATE Image
Result returned → Open WebUI Chat
```

---

## Scaling & Future Additions

### Horizontal Scaling
```
If GPU needs grow:
├─ Add more Jetson devices (192.168.1.156, 192.168.1.157, etc.)
├─ Each joins as independent worker node
├─ K3s auto-distributes GPU workloads
└─ Services scale with node count

If compute needs grow:
├─ Add more CPU workers (x86, ARM)
├─ Replicate non-GPU workloads
├─ K3s scheduler distributes load
└─ Services remain stateless and scalable
```

### Vertical Scaling
```
Current constraints:
├─ ComfyUI limited by Jetson VRAM (~12GB)
├─ vLLM limited by Jetson memory
└─ Can offload to larger GPU (e.g., RTX 4090) in future

To improve:
├─ Migrate Jetson to more powerful GPU (A100, RTX 4090)
├─ Or keep Jetson as edge device, add dedicated GPU node
└─ Update resource limits accordingly
```

---

## Migration Path: Docker → K3s

### Phase 1: Running Dual
- Open WebUI, n8n on Docker (current)
- Backend services on K3s
- Networking: Docker → K3s via ingress

### Phase 2: Frontend Migration
- Stop Docker services
- Deploy Open WebUI, n8n to K3s
- Update configurations to use internal service names
- Retire Docker services

### Phase 3: Full K3s
- All services running on Kubernetes
- Consistent deployment model
- Centralized monitoring and logging

---

## Disaster Recovery Plan

### Data Backup Strategy
```
Critical Data:
├─ Jetson GPU Models (ComfyUI checkpoints): /models volume
├─ PostgreSQL Database: Persisted in PVC
├─ n8n Workflows: Persisted in PVC
├─ Open WebUI User Data: Persisted in PVC
└─ K3s Configuration: Git repository

Backup Frequency:
├─ Database: Daily snapshots (easy to recreate)
├─ Workflows: Git commits (continuous)
├─ Models: Cached locally (re-downloadable)
└─ Configs: IaC in repository (versionable)
```

### Recovery Procedure
```
If Jetson fails:
1. Deploy new Jetson
2. Join to K3s cluster
3. K3s automatically schedules workloads
4. Models re-download from cache
5. System recovers in <30 minutes

If Coordinator fails:
1. Stop all agents
2. Restore coordinator from backup
3. Agents re-join automatically
4. System recovers in <5 minutes

If Single Worker fails:
1. K3s reschedules pods to healthy workers
2. Persistent data preserved in volumes
3. System recovers automatically
```

---

## Performance Expectations

### Inference Performance
```
Model: Llama-3.1-8B-Instruct (vLLM on Jetson)
├─ Throughput: ~5-10 tokens/second (Jetson GPU)
├─ Latency: ~100-200ms per token
├─ Batch size: 1-4 (limited by VRAM)
└─ Total response time: 5-15 seconds per query

Model: Stable Diffusion XL (ComfyUI on Jetson)
├─ Throughput: 1 image / 30-60 seconds
├─ Resolution: 512x512 or 1024x1024
├─ Quality: High (SDXL backend)
└─ Batch size: 1 (practical limit on Jetson)
```

### Latency Estimates
```
Open WebUI Chat:
├─ User input → API Server: <100ms
├─ API Server → vLLM: <50ms
├─ vLLM inference: 5-15 seconds (dominant)
└─ Total: ~5-15 seconds per response

n8n Workflow:
├─ Webhook trigger: <50ms
├─ Workflow execution: <100ms
├─ HTTP request to KubeAI: <100ms (local)
├─ Inference: 5-15 seconds
└─ Total: ~5-15 seconds per workflow run

ComfyUI Image Gen:
├─ API call: <50ms
├─ Queue wait: <100ms (parallel generation)
├─ Generation: 30-60 seconds
└─ Total: ~30-60 seconds per image
```

---

## Success Metrics

After full integration, cluster should have:

```
✅ Node Status:
   └─ All 5 nodes Ready
   └─ Jetson shows GPU allocatable: nvidia.com/gpu: 1

✅ Service Status:
   └─ Open WebUI: Accessible, models loading
   └─ n8n: Accessible, can execute workflows
   └─ ComfyUI: Accessible, GPU generating images
   └─ vLLM: Responding to inference requests

✅ Performance:
   └─ Inference latency: <100ms (API overhead only)
   └─ Model throughput: >5 tokens/sec
   └─ Image generation: <60 seconds for SDXL

✅ Reliability:
   └─ Pod restart count: <5 (from initial deployments)
   └─ Node health: Stable green status
   └─ GPU health: nvidia-smi working, sustained utilization

✅ Integration:
   └─ Open WebUI → n8n can call KubeAI
   └─ n8n → ComfyUI for image workflows
   └─ All services discoverable via DNS
   └─ All logs collected in one place (monitoring namespace)
```

---

## Documentation References

- **Detailed Integration Plan**: `JETSON_K3S_INTEGRATION_PLAN.md`
- **Quick Start Guide**: `JETSON_QUICK_START.md`
- **K3s Deployment Status**: `docs/2_how-to/k8s/deployment_status_20251103.md`
- **Multinode Setup**: `docs/deployment/Multinode_Local_Network_Setup.md`
- **ComfyUI Guide**: `docs/how-to/deploy/COMFYUI_DEPLOYMENT_AND_INTEGRATION.md`
- **n8n Integration**: `docs/how-to/deploy/N8N_KUBEAI_INTEGRATION_GUIDE.md`

---

**Document Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: Ready for Implementation
**Complexity**: Moderate-to-Advanced (5-node heterogeneous cluster)
