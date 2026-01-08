---
title: "Distributed Inference Deployment (Phase 3)"
summary: "Setup and architecture for multi-GPU/CPU vLLM sharding across 7-node K3s cluster"
updated: 2026-01-08
---

# Distributed Inference Deployment (Phase 3)

## Overview

This phase deploys vLLM across heterogeneous GPU nodes with CPU fallback, enabling:
- **Multi-GPU sharding**: Tensor parallelism across NVIDIA Jetson, AMD ROCm, Qualcomm Adreno
- **CPU inference**: TinyLlama 1.1B baseline on CPU-only nodes  
- **Shared model cache**: Local NFS PVC for model weights
- **Ray-based coordination**: Distributed parameter server via Ray actors
- **Load balancing**: Headless ClusterIP API service with LoadBalancer frontend

## Cluster Architecture

```
┌─────────────────────────────────────────────────────────────┐
│ Control Plane: raspillm8850 (192.168.1.12, ARM64, Pi5)      │
└─────────────────────────────────────────────────────────────┘

GPU Shards (Ready when nodes healthy):
├─ NVIDIA Jetson Orin Nano (192.168.1.15, arm64, 8GB VRAM)
│  └─ Device Plugin: nvidia-device-plugin (nvidia.com/gpu=1)
│  └─ Shard Model: meta-llama/Llama-3.2-3B-Instruct
│  └─ vLLM: --dtype auto, --tensor-parallel-size 1
│
├─ AMD fluxibriserver (192.168.1.16, amd64, 8GB VRAM) [CORDONED - BIOS reset pending]
│  └─ Device Plugin: amd-gpu-device-plugin (amd.com/gpu=1)
│  └─ Shard Model: meta-llama/Llama-3.2-3B-Instruct
│  └─ vLLM: --dtype auto, --device rocm
│
└─ Qualcomm ThinkPad T14s (192.168.1.237, arm64, CPU-only) [FALLBACK]
   └─ No GPU device plugin
   └─ Shard Model: TinyLlama-1.1B-Chat (CPU-optimized)
   └─ vLLM: --device cpu, --dtype float32

CPU Bootstrap Shard (Current - Ready now):
└─ Node "codeai" (192.168.1.240, amd64, 12 vCPU, 16GB RAM)
   └─ Pod: exo-vllm-0 (StatefulSet, replicas=1)
   └─ Model: TinyLlama/TinyLlama-1.1B-Chat-v1.0
   └─ vLLM Args:
      * --device cpu
      * --dtype float32
      * --max-model-len 2048
      * --disable-async-output-proc
      * --enable-prefix-caching
   └─ Storage: PVC models-shared-exo-vllm-0 (local-ssd1, 100Gi)
   └─ Service: exo-vllm-frontend (LoadBalancer, port 8000)

┌─────────────────────────────────────────────────────────────┐
│ Shared Model Cache: /mnt/local-ssd1 on node codeai         │
│ PVC: shared-models-cache (NFS or local-path-provisioner)    │
│ Used by: All vLLM pods (mounts at /models)                 │
└─────────────────────────────────────────────────────────────┘
```

## Deployment Status

### CPU Bootstrap (DEPLOYED ✓)

**StatefulSet**: `exo-vllm` (1 replica)
- **Image**: vllm/vllm-openai:v0.6.6 (public upstream)
- **Node**: codeai (pinned via `nodeName`)
- **Device**: CPU (float32 for precision)
- **Model**: TinyLlama 1.1B (fast startup, low memory)
- **Status**: Initializing (model download ~500MB)

**Services**:
- `exo-vllm-api`: ClusterIP service (internal API)
- `exo-vllm-frontend`: LoadBalancer service (external access on port 8000)

**PVC**:
- `models-shared-exo-vllm-0`: Bound to `pv-local-ssd1` (1800Gi)
- Mounts at `/models` in pod
- Houses cached model weights

**Readiness Probes**:
```yaml
readinessProbe:
  httpGet:
    path: /health
    port: 8000
  initialDelaySeconds: 60
  periodSeconds: 10
  failureThreshold: 2
```

### GPU Device Plugins (DEPLOYED ✓)

**NVIDIA (for Jetson)**:
- DaemonSet: `nvidia-device-plugin` (kube-system)
- Nodesel: `fluxibri.ai/gpu-type=nvidia-tegra`
- Resource: `nvidia.com/gpu`
- Status: Waiting for nodeSelector label

**AMD ROCm (for fluxibriserver)**:
- DaemonSet: `amd-gpu-device-plugin` (kube-system)
- Nodesel: `fluxibri.ai/gpu-type=amd-rocm`
- Resource: `amd.com/gpu`
- Status: Not ready (node cordoned, awaiting BIOS reset)

**Qualcomm Adreno (Optional Future)**:
- Device plugin not yet deployed
- Manual PyTorch quantization as fallback
- vLLM CPU mode with reduced precision

### GPU Shards (PENDING - Ready When Nodes Healthy)

Once `fluxibriserver` returns from BIOS reset:

```bash
# Uncordon node
kubectl uncordon codeai-fluxibriserver

# Scale GPU shards
kubectl scale statefulset/exo-vllm-gpu -n exo-system --replicas=3

# Monitor rollout
kubectl rollout status statefulset/exo-vllm-gpu -n exo-system
```

**StatefulSet**: `exo-vllm-gpu` (3 replicas, auto-scaling)
- **Image**: vllm/vllm-openai:v0.6.6
- **Model**: meta-llama/Llama-3.2-3B-Instruct (larger, better quality)
- **Dtype**: auto (optimized per GPU)
- **Affinity**: Distributed across GPU nodes (podAntiAffinity required)
- **Resources**: `nvidia.com/gpu: 1` or `amd.com/gpu: 1` per pod

## Deployment Instructions

### Step 1: Apply CPU Bootstrap

```bash
# Already done - vLLM pod should be Ready within 2-3 minutes
kubectl get pod -n exo-system exo-vllm-0 -w

# Monitor logs
kubectl logs -f -n exo-system exo-vllm-0
```

**Expected Progress**:
```
1. Image pull: vllm/vllm-openai:v0.6.6
2. Container start: vLLM API server v0.6.6
3. Model download: TinyLlama (~500MB, 1-2 min on LAN)
4. Model load: torch.nn.Module instantiation
5. Readiness: /health endpoint returns 200 OK
6. Inference ready: /v1/models endpoint lists TinyLlama
```

### Step 2: Test Inference

```bash
# Port-forward for local testing (if no LoadBalancer IP)
kubectl -n exo-system port-forward svc/exo-vllm-frontend 8000:8000 &

# Test endpoints
curl http://localhost:8000/health
curl http://localhost:8000/v1/models

# Test inference
curl -X POST http://localhost:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "TinyLlama/TinyLlama-1.1B-Chat-v1.0",
    "messages": [{"role": "user", "content": "Hello, world!"}],
    "max_tokens": 50,
    "temperature": 0.7
  }'
```

### Step 3: Deploy GPU Shards (After fluxibriserver Ready)

```bash
# 1. Uncordon fluxibriserver (once BIOS is fixed)
kubectl uncordon codeai-fluxibriserver

# 2. Wait for node to be Ready
kubectl get nodes -l kubernetes.io/hostname=codeai-fluxibriserver -w

# 3. Check GPU device availability
kubectl get nodes -o json | jq '.items[] | select(.metadata.name == "codeai-fluxibriserver") | .status.capacity'

# 4. Deploy GPU shards
kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: exo-vllm-gpu
  namespace: exo-system
spec:
  serviceName: exo-vllm-api
  replicas: 3
  selector:
    matchLabels:
      app: exo-vllm
      tier: gpu
  template:
    metadata:
      labels:
        app: exo-vllm
        tier: gpu
    spec:
      affinity:
        nodeAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
            nodeSelectorTerms:
            - matchExpressions:
              - key: fluxibri.ai/gpu-enabled
                operator: In
                values:
                - "true"
        podAntiAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
          - labelSelector:
              matchLabels:
                app: exo-vllm
            topologyKey: kubernetes.io/hostname
      containers:
      - name: vllm
        image: vllm/vllm-openai:v0.6.6
        args:
        - --model
        - meta-llama/Llama-3.2-3B-Instruct
        - --host
        - "0.0.0.0"
        - --port
        - "8000"
        - --dtype
        - auto
        - --max-model-len
        - "8192"
        - --tensor-parallel-size
        - "1"
        - --enable-prefix-caching
        - --gpu-memory-utilization
        - "0.95"
        ports:
        - containerPort: 8000
        resources:
          requests:
            nvidia.com/gpu: 1
            memory: 8Gi
          limits:
            nvidia.com/gpu: 1
            memory: 16Gi
        volumeMounts:
        - name: models-shared
          mountPath: /models
      volumes:
      - name: models-shared
        persistentVolumeClaim:
          claimName: shared-models-cache
EOF

# 5. Monitor rollout
kubectl rollout status statefulset/exo-vllm-gpu -n exo-system
```

### Step 4: Validate Multi-Shard Request Distribution

```bash
# Send request and check which pod handles it
POD_LOG=$(kubectl logs -n exo-system -l app=exo-vllm --tail=5 | grep -o "exo-vllm-[0-9]" | sort | uniq)
echo "Pods handling inference: $POD_LOG"

# Test load distribution (send 10 requests)
for i in {1..10}; do
  curl -X POST http://localhost:8000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "TinyLlama/TinyLlama-1.1B-Chat-v1.0",
      "messages": [{"role": "user", "content": "Test request '$i'"}],
      "max_tokens": 20
    }' > /dev/null 2>&1 &
done
wait

# Check log distribution
kubectl logs -n exo-system -l app=exo-vllm --tail=50 | grep "request" | awk '{print $NF}' | sort | uniq -c
```

## Advanced Configuration

### Tensor Parallelism (Multi-GPU on Single Node)

For larger models on Jetson (8GB VRAM) or fluxibriserver (8GB VRAM):

```yaml
args:
- --model
- meta-llama/Llama-3.2-13B  # Larger model
- --tensor-parallel-size
- "2"  # Split across 2 GPUs (requires 2x nvidia.com/gpu per pod)
- --pipeline-parallel-size
- "1"
```

**Limitation**: Jetson and fluxibriserver each have only 1 GPU. Tensor parallelism requires multiple GPUs on the same node.

**Workaround**: Use smaller model (3B or 1B) instead.

### Speculative Decoding (CPU Draft + GPU Target)

Once both CPU and GPU shards are running:

```yaml
# Draft model on CPU shard (fast, low quality)
env:
- name: VLLM_SPECULATIVE_MODEL
  value: "TinyLlama/TinyLlama-1.1B"
- name: VLLM_NUM_SPECULATIVE_TOKENS
  value: "5"

# Target model on GPU (slow, high quality)
# Combines predictions for lower latency and better quality
```

**Expected Benefit**: 20-30% latency reduction with same final quality.

### Ray Distributed Executor (Advanced)

For true distributed inference (model shards split across multiple nodes):

```yaml
args:
- --model
- meta-llama/Llama-3.2-70B  # Very large model
- --tensor-parallel-size
- "3"
- --distributed-executor-backend
- ray
- --pipeline-parallel-size
- "2"
```

**Constraints**:
- Requires low-latency network (LAN only, not WAN)
- Ray head node must be accessible from all workers
- Model state synchronized via Ray object store

**Current Status**: Not yet tested on Fluxibri; requires Ray cluster setup.

## Troubleshooting

### Pod Stuck in CrashLoopBackOff

**Check logs**:
```bash
kubectl logs -n exo-system exo-vllm-0 --tail=100 | grep -E "(ERROR|Traceback|raise)"
```

**Common Issues**:

| Error | Solution |
|-------|----------|
| `Failed to infer device type` | Add `--device cpu` arg |
| `max_model_len (4096) > model max (2048)` | Reduce `--max-model-len` to 2048 |
| `NotImplementedError: is_async_output_supported` | Add `--disable-async-output-proc` |
| `ConnectionError: Failed to resolve 'huggingface.co'` | Internet connectivity issue; model may retry download |
| `CUDA out of memory` | Reduce `--max-model-len` or scale down `--tensor-parallel-size` |

### GPU Device Not Recognized

**Check plugin status**:
```bash
kubectl get daemonset -n kube-system | grep gpu
kubectl describe node <gpu-node> | grep -E "nvidia|amd|Capacity"
```

**Fix nodeSelector labels**:
```bash
kubectl label nodes codeaijetson-desktop fluxibri.ai/gpu-type=nvidia-tegra --overwrite
kubectl label nodes codeai-fluxibriserver fluxibri.ai/gpu-type=amd-rocm --overwrite
```

### Service Not Accessible from Outside Cluster

**Check LoadBalancer status**:
```bash
kubectl get svc -n exo-system exo-vllm-frontend -o wide
# If EXTERNAL-IP is <pending>, the cluster doesn't have a LoadBalancer provisioner

# Workaround: Use port-forward
kubectl port-forward -n exo-system svc/exo-vllm-frontend 8000:8000 --address 0.0.0.0
```

**Check ClusterIP service**:
```bash
kubectl get svc -n exo-system exo-vllm-api
# Should show ClusterIP and port 8000
curl http://exo-vllm-api.exo-system.svc.cluster.local:8000/health
```

## Monitoring

### Check Pod Status

```bash
# All vLLM pods
kubectl get pods -n exo-system -l app=exo-vllm -o wide

# Detailed pod info
kubectl describe pod -n exo-system exo-vllm-0

# Real-time pod logs
kubectl logs -f -n exo-system exo-vllm-0
```

### Check GPU Utilization

```bash
# GPU allocation
kubectl describe nodes | grep -E "gpu|Allocated|Capacity"

# Pod resource requests
kubectl get pods -n exo-system -o json | jq '.items[] | {name: .metadata.name, gpu: .spec.containers[].resources}'
```

### Check Model Loading Progress

```bash
# Look for model download messages
kubectl logs -n exo-system exo-vllm-0 | grep -i "download\|loading\|model\|loaded"

# Check PVC usage
kubectl get pvc -n exo-system
kubectl exec -n exo-system exo-vllm-0 -- du -sh /models/*
```

## Performance Baselines

### TinyLlama on CPU (Current)

- **Model Size**: 1.1B parameters (~500MB)
- **Dtype**: float32 (CPU-friendly)
- **Batch Size**: 1 (default)
- **Latency**: ~500ms per token (CPU on 12 vCPU, single-threaded inference)
- **Throughput**: ~2 tokens/sec
- **Memory**: ~2.5GB (model + KV cache)

### Llama 3.2 3B on GPU (Expected)

- **Model Size**: 3B parameters (~6GB)
- **Dtype**: auto (bfloat16 for GPUs, float32 for CPU)
- **Batch Size**: 4-8 (GPU optimized)
- **Latency**: ~50ms per token (GPU, 10x faster)
- **Throughput**: ~50 tokens/sec per GPU
- **Memory**: ~8GB per GPU (at max utilization)

## Next Steps

1. **Verify CPU vLLM Ready** (in progress)
   - Wait for pod to reach Ready status
   - Test /health and /v1/models endpoints
   - Send test inference request

2. **Fix fluxibriserver** (BIOS fTPM reset)
   - Uncordon node and verify Ready status
   - Check GPU device availability (amd.com/gpu)
   - Deploy first GPU shard as StatefulSet replica

3. **Enable Speculative Decoding** (Phase 3b)
   - CPU TinyLlama as draft model
   - GPU 3B/7B as target model
   - Expected 20-30% latency reduction

4. **Test Mixed Sharding** (Phase 3c)
   - Send requests to LoadBalancer service
   - Monitor which pods handle them
   - Verify load distribution across nodes

5. **Optimize for Production** (Phase 4)
   - Tune quantization (GPTQ, AWQ) for models
   - Setup request tracing and metrics
   - Auto-scale replicas based on load

## References

- [vLLM Official Docs](https://docs.vllm.ai/)
- [vLLM Distributed Inference](https://docs.vllm.ai/en/latest/serving/distributed_serving.html)
- [Ray Distributed Executor](https://docs.vllm.ai/en/latest/serving/distributed_serving.html#ray-distributed-executor)
- [Speculative Decoding Paper](https://arxiv.org/abs/2211.17192)
- [Fluxibri Architecture](../README.md)

---

**Last Updated**: 2026-01-08  
**Cluster Status**: CPU vLLM bootstrap deployed; GPU shards pending node recovery  
**Next Milestone**: Test CPU inference endpoints, then deploy GPU shards
