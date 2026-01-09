---
title: "llm-d Integration Guide for Fluxibri"
updated: 2026-01-09
---

# llm-d Integration Guide for Fluxibri

**Version**: v0.1.0 (Phase 2 - Kubernetes Production) **Architecture**:
Fluxibri → llm-d Gateway API → vLLM InferencePools **Decision Record**:
See `docs/7_archive/tasks/ollama_REMOVAL_AND_LLMD_INTEGRATION.md`

------------------------------------------------------------------------

# # Overview

This guide covers deploying Fluxibri with **llm-d distributed
inference** on Kubernetes. llm-d provides intelligent load balancing,
autoscaling, and GPU-accelerated inference for production workloads.

**Key Benefits**: - ✅ **Hybrid architecture**: llm-d for CPU/GPU
inference + Ollama for specialized hardware - ✅ **Gateway API
routing**: Envoy Gateway (kgateway) for intelligent traffic management -
✅ **Static replicas**: 2/2/1 for micro/small/big tiers (simple,
predictable) - ✅ **Production-ready**: Health probes, metrics,
persistent model caching

------------------------------------------------------------------------

# # Prerequisites

# ## 1. Kubernetes Cluster

**Minimum Requirements**: - Kubernetes v1.27+ (tested on kind v1.27.3) -
16GB RAM (for 3 InferencePools + core services) - 8+ CPU cores (for
concurrent inference) - 50GB disk space (for models + container images)

**Optional (for GPU acceleration)**: - NVIDIA GPU with CUDA 12.1+ -
nvidia-device-plugin installed

**Create kind cluster (if needed)**:

``` bash
# kind with local registry (for Fluxibri images)
cat <<EOF | kind create cluster --name fluxibri-test --config=-
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  kubeadmConfigPatches:
  - |
    kind: InitConfiguration
    nodeRegistration:
      kubeletExtraArgs:
        node-labels: "ingress-ready=true"
  extraPortMappings:
  - containerPort: 8000
    hostPort: 8000
    protocol: TCP
containerdConfigPatches:
- |-
  [plugins."io.containerd.grpc.v1.cri".registry.mirrors."localhost:5000"]
    endpoint = ["http://registry:5000"]
EOF

# Connect local registry to kind network
docker network connect kind registry || true
```

# ## 2. Tool Dependencies

Install required CLI tools:

``` bash
# kubectl (Kubernetes CLI)
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
chmod +x kubectl && sudo mv kubectl /usr/local/bin/

# Helm (v3.12+)
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# helmfile (for gateway installation)
wget https://github.com/helmfile/helmfile/releases/download/v0.157.0/helmfile_0.157.0_linux_amd64.tar.gz
tar -xzf helmfile_0.157.0_linux_amd64.tar.gz
sudo mv helmfile /usr/local/bin/

# yq (YAML processor)
sudo wget -qO /usr/local/bin/yq https://github.com/mikefarah/yq/releases/latest/download/yq_linux_amd64
sudo chmod +x /usr/local/bin/yq

# Verify installations
kubectl version --client
helm version
helmfile version
yq --version
```

# ## 3. HuggingFace Token

**Get token**: 1. Go to https://huggingface.co/settings/tokens 2. Create
new token (read-only) 3. Export as environment variable:

``` bash
export HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx
```

**Create Kubernetes secret**:

``` bash
kubectl create namespace fluxibri

kubectl create secret generic llm-d-hf-token \
  --from-literal=token=$HF_TOKEN \
  -n fluxibri
```

------------------------------------------------------------------------

# # Installation

# ## Step 1: Install Gateway API CRDs

llm-d requires Gateway API v1.3.0 and Inference Extension v1.0.1:

``` bash
cd third_party/llm-d/guides/prereq/gateway-provider

# Install CRDs (cluster-admin required)
./install-gateway-provider-dependencies.sh

# Verify CRDs installed
kubectl get crd | grep gateway.networking.k8s.io
# Should show: gateways, httproutes, etc.
```

# ## Step 2: Install Envoy Gateway (kgateway)

**Option A: Using llm-d helmfile** (recommended):

``` bash
cd third_party/llm-d/guides/prereq/gateway-provider

# Install kgateway control plane
helmfile apply -f kgateway.helmfile.yaml

# Wait for gateway pods ready
kubectl wait --for=condition=Ready pod \
  -l app.kubernetes.io/name=envoy-gateway \
  -n envoy-gateway-system \
  --timeout=300s
```

**Option B: Manual Helm install**:

``` bash
helm install kgateway oci://ghcr.io/llm-d/kgateway \
  --namespace envoy-gateway-system \
  --create-namespace \
  --wait
```

**Verify gateway**:

``` bash
kubectl get pods -n envoy-gateway-system
# Should show: envoy-gateway-* (Running)

kubectl get gatewayclass
# Should show: kgateway (Accepted)
```

# ## Step 3: Build Fluxibri Images

**From repository root**:

``` bash
# Build CLI and Docker images
./scripts/quickstart.sh

# Verify images in local registry
curl -s http://localhost:5000/v2/_catalog | jq '.repositories[]' | grep fluxibri
# Should show: fluxibri-orchestrator, fluxibri-retriever, fluxibri-api_server
```

**Push images to kind cluster**:

``` bash
# Images are auto-pushed to localhost:5000 by quickstart.sh
# kind cluster pulls from local registry via containerd config

# Verify kind can pull
docker exec fluxibri-test-control-plane crictl images | grep fluxibri
```

# ## Step 4: Deploy Fluxibri with llm-d

**Install Helm chart**:

``` bash
cd deploy/helm/fluxibri

# Install with llm-d enabled (default)
helm install fluxibri . \
  --namespace fluxibri \
  --create-namespace \
  --set global.imageTag=$(git rev-parse --short HEAD) \
  --set llmd.enabled=true \
  --wait --timeout=20m

# Monitor deployment
kubectl get pods -n fluxibri -w
```

**Expected pods**:

    NAME                                      READY   STATUS    RESTARTS   AGE
    fluxibri-redis-*                          1/1     Running   0          1m
    fluxibri-retriever-*                      1/1     Running   0          1m
    fluxibri-orchestrator-*                   1/1     Running   0          1m
    fluxibri-api-server-*                     2/2     Running   0          1m
    fluxibri-micro-decode-0                   1/1     Running   0          5m (model loading)
    fluxibri-micro-decode-1                   1/1     Running   0          5m
    fluxibri-small-decode-0                   1/1     Running   0          7m
    fluxibri-small-decode-1                   1/1     Running   0          7m
    fluxibri-big-decode-0                     1/1     Running   0          15m (large model)

**Check InferencePools created**:

``` bash
kubectl get inferencepools -n fluxibri
# Should show: fluxibri-micro, fluxibri-small, fluxibri-big (all Ready)
```

**Check Gateway and HTTPRoute**:

``` bash
kubectl get gateway -n fluxibri
# Should show: fluxibri-gateway (Programmed)

kubectl get httproute -n fluxibri
# Should show: fluxibri-llmd-route (Accepted)
```

------------------------------------------------------------------------

# # Validation

# ## Test 1: Health Checks

``` bash
# Check all pods healthy
kubectl get pods -n fluxibri
# All should be Running/Ready

# Check InferencePool endpoints
kubectl get svc -n fluxibri | grep fluxibri-
# Should show: fluxibri-micro, fluxibri-small, fluxibri-big (ClusterIP)

# Port-forward gateway for testing
kubectl port-forward -n fluxibri svc/fluxibri-gateway 8000:8000 &
```

# ## Test 2: Direct vLLM Inference (Micro Tier)

``` bash
# Test micro tier directly
curl -X POST http://localhost:8000/llmd/micro/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "TinyLlama/TinyLlama-1.1B-Chat-v1.0",
    "messages": [{"role": "user", "content": "What is 2+2?"}],
    "max_tokens": 50,
    "temperature": 0
  }' | jq

# Expected response:
# {
# "id": "...",
# "object": "chat.completion",
# "created": 1729088400,
# "model": "TinyLlama/TinyLlama-1.1B-Chat-v1.0",
# "choices": [{
# "message": {"role": "assistant", "content": "4"},
# "finish_reason": "stop"
# }]
# }
```

# ## Test 3: Via Fluxibri API Server

``` bash
# Port-forward API server
kubectl port-forward -n fluxibri svc/api-server 8100:8100 &

# Test query routing through Fluxibri
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "Explain recursion"}],
    "stream": false
  }' | jq

# Check orchestrator logs for llm-d routing
kubectl logs -n fluxibri -l app.kubernetes.io/component=orchestrator --tail=20 | grep LLM-D
# Should show: "🎯 [LLM-D_ROUTE] Routing to InferencePool" and tier selection
```

# ## Test 4: Verify Tier Selection

``` bash
# Simple query → micro tier
curl -X POST http://localhost:8100/v1/chat/completions \
  -d '{"model":"auto","messages":[{"role":"user","content":"2+2?"}]}' \
  | jq '.metadata.tier'
# Expected: "micro"

# Complex query → small tier
curl -X POST http://localhost:8100/v1/chat/completions \
  -d '{"model":"auto","messages":[{"role":"user","content":"Explain quantum entanglement in detail"}]}' \
  | jq '.metadata.tier'
# Expected: "small"

# Very complex → big tier
curl -X POST http://localhost:8100/v1/chat/completions \
  -d '{"model":"auto","messages":[{"role":"user","content":"Write a 500-word essay on AI ethics"}]}' \
  | jq '.metadata.tier'
# Expected: "big"
```

------------------------------------------------------------------------

# # Monitoring

# ## Prometheus Metrics

llm-d InferencePools expose Prometheus metrics at `/metrics`:

``` bash
# Port-forward micro tier metrics
kubectl port-forward -n fluxibri svc/fluxibri-micro 8201:8201 &

# Fetch vLLM metrics
curl -s http://localhost:8201/metrics | grep vllm_

# Key metrics:
# - vllm_num_requests_running
# - vllm_num_requests_waiting
# - vllm_gpu_cache_usage_perc
# - vllm_time_to_first_token_seconds
# - vllm_time_per_output_token_seconds
```

# ## Grafana Dashboards (Optional)

Install Prometheus + Grafana:

``` bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update

helm install kube-prometheus prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --create-namespace

# Access Grafana
kubectl port-forward -n monitoring svc/kube-prometheus-grafana 3000:80
# Login: admin / prom-operator

# Import llm-d dashboard (see third_party/llm-d/docs/monitoring/)
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: InferencePool pods stuck in Pending

**Symptom**: `kubectl get pods -n fluxibri` shows `fluxibri-*-decode-*`
in Pending state

**Diagnosis**:

``` bash
kubectl describe pod -n fluxibri fluxibri-micro-decode-0 | grep -A 5 Events
```

**Common causes**:

1.  **Insufficient resources**:

    ``` bash
# Check node capacity
    kubectl describe node | grep -A 5 "Allocated resources"

# Reduce replica count or resource requests
    helm upgrade fluxibri . \
      --set llmd.microTier.replicas=1 \
      --set llmd.smallTier.replicas=1
    ```

2.  **PVC not bound** (if persistence enabled):

    ``` bash
    kubectl get pvc -n fluxibri

# Create PV manually or disable persistence
    helm upgrade fluxibri . --set llmd.bigTier.persistence.enabled=false
    ```

3.  **GPU not available** (for big tier):

    ``` bash
    kubectl get nodes "-o=custom-columns=NAME:.metadata.name,GPU:.status.allocatable.nvidia\.com/gpu"

# Force CPU mode for testing
    helm upgrade fluxibri . --set llmd.bigTier.cpuOnly=true
    ```

# ## Issue: Model download timeout (401 Unauthorized)

**Symptom**: InferencePool logs show
`401 Client Error: Unauthorized for url: https://huggingface.co/...`

**Solution**:

``` bash
# Verify HF token is valid
kubectl get secret llm-d-hf-token -n fluxibri -o jsonpath='{.data.token}' | base64 -d
# Should show: hf_xxxxxxxxxxxxxxxxxxxxxx

# If expired, recreate:
kubectl delete secret llm-d-hf-token -n fluxibri
kubectl create secret generic llm-d-hf-token --from-literal=token=$HF_TOKEN -n fluxibri

# Restart InferencePool pods
kubectl rollout restart statefulset -n fluxibri -l fluxibri.io/tier
```

# ## Issue: Gateway not routing to InferencePools

**Symptom**: `curl http://localhost:8000/llmd/micro/v1/chat/completions`
returns 404

**Diagnosis**:

``` bash
# Check HTTPRoute status
kubectl describe httproute fluxibri-llmd-route -n fluxibri

# Check Gateway status
kubectl describe gateway fluxibri-gateway -n fluxibri | grep -A 10 "Status"

# Check if InferencePool services exist
kubectl get svc -n fluxibri | grep fluxibri-
```

**Solution**:

``` bash
# Verify gateway listener matches HTTPRoute parentRef
kubectl get gateway fluxibri-gateway -n fluxibri -o yaml | grep -A 5 listeners

# Ensure HTTPRoute backendRefs match service names
kubectl get httproute fluxibri-llmd-route -n fluxibri -o yaml | grep -A 3 backendRefs
```

------------------------------------------------------------------------

# # Uninstall

``` bash
# Remove Fluxibri Helm release
helm uninstall fluxibri -n fluxibri

# Remove namespace (includes PVCs)
kubectl delete namespace fluxibri

# Remove Gateway (optional, may be shared)
kubectl delete gateway fluxibri-gateway -n fluxibri

# Remove Envoy Gateway (optional)
helmfile destroy -f third_party/llm-d/guides/prereq/gateway-provider/kgateway.helmfile.yaml

# Remove Gateway API CRDs (cluster-wide, caution!)
cd third_party/llm-d/guides/prereq/gateway-provider
./install-gateway-provider-dependencies.sh delete
```

------------------------------------------------------------------------

# # Next Steps

1.  **Enable GPU acceleration** (if available):

    ``` bash
    helm upgrade fluxibri . \
      --set llmd.smallTier.gpuEnabled=true \
      --set llmd.bigTier.gpuEnabled=true
    ```

2.  **Add autoscaling** (Phase 2):

    ``` bash
# Install Metrics Server
    kubectl apply -f https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml

# Enable HPA per tier (see values.yaml autoscaling section)
    ```

3.  **Production hardening**:

    - Enable TLS (`llmd.routingSidecar.secure=true`)
    - Configure persistent model cache
        (`llmd.bigTier.persistence.enabled=true`)
    - Set up Prometheus monitoring
    - Add network policies for security

4.  **Whisper integration** (Phase 3):

    - Research Whisper.cpp/Faster-Whisper in K8s
    - Create Whisper InferencePool template
    - See
        `docs/7_archive/tasks/ollama_REMOVAL_AND_LLMD_INTEGRATION.md`
        (Task 2)

------------------------------------------------------------------------

# # References

-   **llm-d Documentation**: `third_party/llm-d/guides/QUICKSTART.md`
-   **Gateway API Docs**: https://gateway-api.sigs.k8s.io/
-   **vLLM Configuration**: https://docs.vllm.ai/en/latest/
-   **Task Specification**:
    `docs/7_archive/tasks/ollama_REMOVAL_AND_LLMD_INTEGRATION.md`
-   **Architecture Decision**: Q1=Hybrid, Q2=Envoy Gateway, Q3=Static
    replicas
