---
title: "Kubernetes Architecture"
updated: 2026-01-09
---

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
