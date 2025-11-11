---
title: "Multi-Node K3s Deployment Strategy"
summary: Complete strategy for building a distributed Fluxibri inference cluster with K3s, from initial setup to GPU-accelerated production
updated: 2025-11-11
---

# Legacy Notice (2025-11-11)

Fluxibri now uses the **KubeAI gateway** for production inference and
the **Petals swarm** for optional experiments. This document is retained
for historical reference about the original llm-d deployment plan.
Follow `docs/how-to/deploy/K3s_Worker_Node_Setup.md` and
`docs/how-to/deploy/KubeAI_Quick_Reference.md` for the active workflow,
and see `docs/legacy/llm-d/README.md` for the rest of the legacy
materials.

# Multi-Node K3s Deployment Strategy

## Executive Summary

This document outlines the **phased deployment strategy** for building a distributed inference cluster using K3s (lightweight Kubernetes), Fluxibri orchestrator, and llm-d (GPU-accelerated vLLM). The strategy is designed for **incremental rollout** starting with CPU-only nodes and progressively adding GPU capabilities.

**Architecture Goal**: Multi-backend Open Web UI with 3 inference engines:
1. **Fluxibri API** (port 8100) - Multi-node CPU/NPU orchestration
2. **llm-d** (K8s LoadBalancer) - GPU-accelerated vLLM inference
3. **Ollama** (port 11434) - Direct fallback for simple queries

---

## Hardware Inventory & Roles

### Node 1: Raspberry Pi 5 (Coordinator - ACTIVE)
- **Role**: K3s control-plane + coordinator services
- **IP**: `192.168.1.13` (static recommended)
- **Resources**: 8GB RAM, ARM64 CPU, NPU (31 axmodel layers)
- **Services Running**:
  - K3s control-plane (v1.33.5+k3s1)
  - Istio Gateway (v1.27.3)
  - Redis (port 6379)
  - Ollama (port 11434, qwen2.5:0.5b model)
  - NPU Worker (port 9002, 100% initialized)
  - Tokenizer (port 12345)
  - Open Web UI (port 3000, v0.6.34)
- **24/7 Availability**: ✅ (low power consumption ~5W)
- **Storage**: 931.5GB external HDD at `/mnt/fluxibri`

### Node 2: Laptop (CPU Worker - PHASE 1, IN PROGRESS)
- **Role**: K3s agent worker (CPU-only initially)
- **IP**: TBD (will be assigned during setup)
- **Resources**: TBD RAM/CPU (higher than Pi 5)
- **Current State**: 
  - K3s agent installation pending
  - GPU arrives tomorrow (Phase 2 upgrade)
- **Services Planned**:
  - K3s agent (worker only, no control-plane)
  - CPU-intensive Fluxibri workers
  - Tomorrow: NVIDIA/AMD GPU + vLLM + llm-d
- **24/7 Availability**: ❌ (development machine)

### Node 3: Raspberry Pi 2 (Optional CPU Worker - PHASE 3)
- **Role**: K3s agent worker (lightweight CPU tasks)
- **IP**: TBD (recommend 192.168.1.14 static)
- **Resources**: Lower than Pi 5 (older generation)
- **Services Planned**:
  - K3s agent
  - Lightweight Fluxibri workers
  - 24/7 background tasks
- **24/7 Availability**: ✅ (low power)
- **Status**: Not yet configured (optional enhancement)

### Future Nodes: Large Machine (PHASE 4+)
- **Role**: High-performance worker (multi-GPU if available)
- **Purpose**: Production-scale inference, model serving
- **Status**: Hardware not yet available

---

## Deployment Phases

### ✅ PHASE 0: Foundation (COMPLETED - 2025-11-03)

**Objective**: Establish K3s control-plane on Pi 5

**Completed Tasks**:
- [x] Enable cgroup memory support in `/boot/firmware/cmdline.txt`
- [x] Install K3s v1.33.5 on Pi 5 as control-plane
- [x] Configure kubectl with proper kubeconfig (`~/.kube/config`)
- [x] Install Helm v3.19.0 for package management
- [x] Apply Gateway API CRDs v1.2.1
- [x] Deploy Istio Gateway v1.27.3 (minimal profile)
- [x] Clone llm-d repository (v0.3.0)
- [x] Fix llama.cpp build system (BUILD_SHARED_LIBS=OFF)
- [x] Create worker node setup documentation

**Current State** (Updated 2025-11-04):
```bash
$ kubectl get nodes
NAME           STATUS   ROLES                  AGE   VERSION
raspillm8850   Ready    control-plane,master   57m   v1.33.5+k3s1
```

**K3s Join Token** (⚠️ ROTATE BEFORE PRODUCTION):
```
K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c
```

**Coordinator URL**: `https://192.168.1.13:6443`

**Complete Configuration**: See `docs/transfer.md` for:
- Full kubeconfig with certificates
- GitHub Personal Access Token
- SSH setup instructions
- Security notes

---

### 🚀 PHASE 1: Add Laptop as CPU Worker (IN PROGRESS - 2025-11-03)

**Objective**: Expand cluster to 2 nodes (Pi 5 + Laptop) for distributed CPU workloads

**Why Laptop First?**
- ✅ Higher CPU/RAM performance than Pi 2
- ✅ Faster validation of K3s cluster functionality
- ✅ Prepares infrastructure for GPU (Phase 2)
- ✅ No cgroup boot parameter changes needed (modern Linux kernel)

**Steps on Laptop**:

1. **Set Environment Variables**:
   ```bash
   export K3S_URL="https://192.168.1.13:6443"
   export K3S_TOKEN="K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c"
   ```

2. **Install K3s Agent**:
   ```bash
   curl -sfL https://get.k3s.io | sh -s - agent \
     --server ${K3S_URL} \
     --token ${K3S_TOKEN}
   ```

3. **Verify Service**:
   ```bash
   sudo systemctl status k3s-agent
   # Expected: active (running)
   ```

**Steps on Pi 5 (Coordinator)**:

4. **Verify Node Joined**:
   ```bash
   kubectl get nodes -o wide
   # Expected: 2 nodes (raspillm8850 + laptop hostname)
   ```

5. **Label Laptop Node**:
   ```bash
   # Get laptop node name first
   LAPTOP_NODE=$(kubectl get nodes -o jsonpath='{.items[?(@.status.addresses[0].address!="192.168.1.13")].metadata.name}')
   
   # Apply labels
   kubectl label nodes ${LAPTOP_NODE} node-role.kubernetes.io/worker=worker
   kubectl label nodes ${LAPTOP_NODE} hardware=laptop
   kubectl label nodes ${LAPTOP_NODE} accelerator=cpu
   ```

6. **Test Workload Distribution**:
   ```bash
   # Deploy test nginx pod
   kubectl run test-nginx --image=nginx --dry-run=client -o yaml | \
     kubectl apply -f -
   
   # Check which node it landed on
   kubectl get pods -o wide
   
   # Cleanup
   kubectl delete pod test-nginx
   ```

**Expected Outcome**:
- 2-node K3s cluster operational
- Workload scheduling across Pi 5 + Laptop
- Foundation for GPU upgrade (Phase 2)

**Success Criteria**:
- [ ] `kubectl get nodes` shows 2 Ready nodes
- [ ] Laptop node labeled with `worker`, `hardware=laptop`, `accelerator=cpu`
- [ ] Test pod successfully scheduled on laptop node
- [ ] K3s agent service stable (no crashes in `journalctl -u k3s-agent`)

---

### 🎮 PHASE 2: GPU Upgrade on Laptop (TOMORROW - 2025-11-04)

**Objective**: Add GPU acceleration for vLLM/llm-d deployment

**Prerequisites**:
- [ ] NVIDIA or AMD GPU physically installed in laptop
- [ ] GPU drivers installed and verified (`nvidia-smi` or `rocm-smi`)
- [ ] Laptop rebooted after driver installation

**Steps**:

1. **Verify GPU Available in Kubernetes**:
   ```bash
   kubectl describe node ${LAPTOP_NODE} | grep -i "gpu\|nvidia\|amd"
   # Should show GPU resources if drivers installed correctly
   ```

2. **Install NVIDIA Device Plugin** (if NVIDIA GPU):
   ```bash
   kubectl create -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml
   
   # Verify plugin running
   kubectl get pods -n kube-system | grep nvidia-device-plugin
   ```

   **Alternative for AMD GPU** (if AMD GPU):
   ```bash
   kubectl create -f https://raw.githubusercontent.com/RadeonOpenCompute/k8s-device-plugin/master/k8s-ds-amdgpu-dp.yaml
   ```

3. **Update Node Labels**:
   ```bash
   # Update accelerator label
   kubectl label nodes ${LAPTOP_NODE} accelerator=gpu --overwrite
   
   # Add GPU vendor label
   kubectl label nodes ${LAPTOP_NODE} gpu-vendor=nvidia  # or gpu-vendor=amd
   
   # Add GPU count (check nvidia-smi for actual count)
   kubectl label nodes ${LAPTOP_NODE} gpu-count=1  # adjust if multiple GPUs
   ```

4. **Verify GPU Resources**:
   ```bash
   kubectl describe node ${LAPTOP_NODE} | grep -A 10 "Allocatable"
   # Should show: nvidia.com/gpu: 1 (or amd.com/gpu)
   ```

5. **Test GPU Pod**:
   ```bash
   # Create GPU test pod
   cat <<EOF | kubectl apply -f -
   apiVersion: v1
   kind: Pod
   metadata:
     name: gpu-test
   spec:
     restartPolicy: Never
     containers:
     - name: cuda-container
       image: nvidia/cuda:12.2.0-base-ubuntu22.04
       command: ["nvidia-smi"]
       resources:
         limits:
           nvidia.com/gpu: 1
   EOF
   
   # Check output
   kubectl logs gpu-test
   # Should show nvidia-smi output with GPU details
   
   # Cleanup
   kubectl delete pod gpu-test
   ```

**Expected Outcome**:
- GPU visible to Kubernetes scheduler
- Device plugin running in kube-system namespace
- GPU resources allocatable to pods
- Ready for llm-d deployment (Phase 2b)

**Success Criteria**:
- [ ] `kubectl describe node ${LAPTOP_NODE}` shows `nvidia.com/gpu` or `amd.com/gpu`
- [ ] GPU test pod successfully runs `nvidia-smi`/`rocm-smi`
- [ ] Device plugin pod in `Running` state
- [ ] Node labeled with `accelerator=gpu` and `gpu-vendor=nvidia/amd`

---

### 🧠 PHASE 2b: Deploy llm-d with GPU (TOMORROW - 2025-11-04)

**Objective**: Deploy vLLM-based llm-d for GPU-accelerated inference

**Prerequisites**:
- [x] Phase 2 GPU setup completed
- [ ] HuggingFace token available (for model downloads)
- [ ] GPU has sufficient VRAM (minimum 8GB recommended for 7B models)

**Important Discovery**: llm-d repository states "requires 2 Nvidia GPUs" but this refers to the **example configuration**, not a hard requirement. You can deploy llm-d with:
- 1 GPU (reduce replica count in Helm values)
- Mixed GPU vendors (NVIDIA + AMD via separate deployments)
- CPU-only vLLM (not recommended, 10-100x slower)

**Steps**:

1. **Create Namespace**:
   ```bash
   kubectl create namespace llm-d-inference-scheduler
   ```

2. **Create HuggingFace Token Secret**:
   ```bash
   kubectl create secret generic llm-d-hf-token \
     --from-literal=HF_TOKEN=hf_YOUR_TOKEN_HERE \
     -n llm-d-inference-scheduler
   ```

3. **Customize Helm Values** (single GPU configuration):
   ```bash
   cd ~/llm-d/guides/inference-scheduling
   
   # Create custom values file
   cat > values-single-gpu.yaml <<EOF
   # Override default 2-GPU requirement
   vllm:
     replicaCount: 1  # Reduce from 2 to 1
     resources:
       limits:
         nvidia.com/gpu: 1
       requests:
         nvidia.com/gpu: 1
     
     # Model configuration (adjust for your GPU VRAM)
     model:
       name: "Qwen/Qwen2.5-7B-Instruct"  # 7B fits in 8GB VRAM
       # Alternative smaller models:
       # name: "Qwen/Qwen2.5-3B-Instruct"  # For 4GB VRAM
       # name: "TinyLlama/TinyLlama-1.1B-Chat-v1.0"  # For 2GB VRAM
     
     # Node affinity to ensure GPU scheduling
     nodeSelector:
       accelerator: gpu
       gpu-vendor: nvidia
   EOF
   ```

4. **Deploy via Helmfile**:
   ```bash
   export NAMESPACE=llm-d-inference-scheduler
   helmfile apply -n ${NAMESPACE} -f values-single-gpu.yaml
   ```

5. **Monitor Deployment**:
   ```bash
   # Watch pod creation
   kubectl get pods -n llm-d-inference-scheduler -w
   
   # Expected sequence:
   # 1. vllm pod: Init (pulling image, ~2-5 min)
   # 2. vllm pod: Running (downloading model, ~5-15 min)
   # 3. vllm pod: Ready (model loaded, accepting requests)
   
   # Check logs for progress
   kubectl logs -n llm-d-inference-scheduler -l app=vllm -f
   ```

6. **Get LoadBalancer IP**:
   ```bash
   kubectl get svc -n llm-d-inference-scheduler
   # Note the EXTERNAL-IP or CLUSTER-IP
   ```

7. **Test OpenAI-Compatible API**:
   ```bash
   LLM_D_IP=$(kubectl get svc -n llm-d-inference-scheduler -o jsonpath='{.items[0].status.loadBalancer.ingress[0].ip}')
   
   curl -X POST http://${LLM_D_IP}/v1/completions \
     -H "Content-Type: application/json" \
     -d '{
       "model": "Qwen/Qwen2.5-7B-Instruct",
       "prompt": "Write a Python function to calculate fibonacci numbers:",
       "max_tokens": 200,
       "temperature": 0.7
     }'
   ```

**Expected Outcome**:
- vLLM pod running on laptop GPU node
- OpenAI-compatible API endpoint available
- Model loaded and ready for inference
- GPU utilization visible in `nvidia-smi`

**Success Criteria**:
- [ ] vLLM pod in `Running` state on GPU node
- [ ] `kubectl logs` shows "vLLM engine started successfully"
- [ ] LoadBalancer service has accessible IP
- [ ] Test API call returns valid completion
- [ ] GPU memory allocated (check `nvidia-smi` on laptop)

**Troubleshooting**:
- **Pod stuck in Pending**: Check `kubectl describe pod` for scheduling errors (likely insufficient GPU resources)
- **OOM (Out of Memory)**: Reduce model size or increase GPU VRAM
- **Image pull timeout**: Model download large (~15GB for 7B), may take 10-20 minutes on first run
- **CUDA out of memory**: Reduce `--max-model-len` or switch to smaller model

---

### 🔧 PHASE 3: Deploy Fluxibri Services (AFTER PHASE 1)

**Objective**: Deploy Fluxibri orchestrator and workers across K3s cluster

**Prerequisites**:
- [x] Phase 1 completed (Laptop CPU worker joined)
- [ ] Fluxibri build completed (`make build` from earlier)
- [ ] Docker images built and pushed to registry

**Architecture**:
```
┌─────────────────────────────────────────────────────────┐
│ Open Web UI (Port 3000)                                 │
└─────────────────────────────────────────────────────────┘
                          │
        ┌─────────────────┴─────────────────┐
        │                                   │
┌───────▼──────┐                  ┌─────────▼────────┐
│ Fluxibri API │                  │ llm-d (Phase 2b) │
│ Port 8100    │                  │ GPU vLLM         │
└───────┬──────┘                  └──────────────────┘
        │
┌───────▼──────────┐
│ Orchestrator     │
│ Port 9000        │
└───────┬──────────┘
        │
   ┌────┴────┬─────────────┬──────────────┐
   │         │             │              │
┌──▼──┐  ┌──▼──┐      ┌───▼───┐     ┌───▼───┐
│ Pi 5│  │ Lap │      │Retriev│     │ Redis │
│ NPU │  │ CPU │      │ Port  │     │ Port  │
│Work │  │Work │      │ 9001  │     │ 6379  │
└─────┘  └─────┘      └───────┘     └───────┘
```

**Steps**:

1. **Verify Build Completed**:
   ```bash
   ls -lh ~/fluxibri_core/third_party/llama.cpp/build/arm64/libllama.a
   # Should exist (static library from BUILD_SHARED_LIBS=OFF fix)
   
   make build  # If not already done
   ```

2. **Build Docker Images**:
   ```bash
   cd ~/fluxibri_core
   
   # Build all service images
   docker buildx bake -f deploy/config/docker-bake.hcl --push
   ```

3. **Create Fluxibri Namespace**:
   ```bash
   kubectl create namespace fluxibri
   ```

4. **Create ConfigMap for Environment**:
   ```bash
   kubectl create configmap fluxibri-env \
     --from-env-file=.env \
     -n fluxibri
   ```

5. **Deploy Services via Kubernetes Manifests**:
   ```bash
   # Create deployment manifests (example for orchestrator)
   cat > deploy/k8s/orchestrator-deployment.yaml <<EOF
   apiVersion: apps/v1
   kind: Deployment
   metadata:
     name: orchestrator
     namespace: fluxibri
   spec:
     replicas: 1
     selector:
       matchLabels:
         app: orchestrator
     template:
       metadata:
         labels:
           app: orchestrator
       spec:
         nodeSelector:
           kubernetes.io/hostname: raspillm8850  # Pin to Pi 5
         containers:
         - name: orchestrator
           image: localhost:5000/fluxibri-orchestrator:latest
           ports:
           - containerPort: 9000
           envFrom:
           - configMapRef:
               name: fluxibri-env
   ---
   apiVersion: v1
   kind: Service
   metadata:
     name: orchestrator
     namespace: fluxibri
   spec:
     selector:
       app: orchestrator
     ports:
     - port: 9000
       targetPort: 9000
     type: ClusterIP
   EOF
   
   kubectl apply -f deploy/k8s/orchestrator-deployment.yaml
   ```

6. **Deploy Workers on Appropriate Nodes**:
   ```bash
   # NPU worker on Pi 5
   # CPU workers on Laptop
   # Configure node affinity in deployment specs
   ```

7. **Expose API Server**:
   ```bash
   # Create LoadBalancer or NodePort service for external access
   kubectl expose deployment api-server \
     --type=LoadBalancer \
     --port=8100 \
     -n fluxibri
   ```

**Expected Outcome**:
- Fluxibri orchestrator running on Pi 5
- Workers distributed across Pi 5 (NPU) + Laptop (CPU)
- API server accessible on port 8100
- Services communicate via K8s DNS

**Success Criteria**:
- [ ] All pods in `Running` state: `kubectl get pods -n fluxibri`
- [ ] API endpoint accessible: `curl http://<api-lb-ip>:8100/v1/models`
- [ ] Workers registered with orchestrator (check logs)

---

### 🌐 PHASE 4: Configure Open Web UI Multi-Backend (AFTER PHASES 2b & 3)

**Objective**: Integrate all inference backends into single Open Web UI

**Prerequisites**:
- [x] Open Web UI running (port 3000)
- [ ] Fluxibri API accessible (Phase 3)
- [ ] llm-d API accessible (Phase 2b)
- [x] Ollama API accessible (port 11434)

**Backend Configuration**:

1. **Get Service Endpoints**:
   ```bash
   # Fluxibri API
   FLUXIBRI_IP=$(kubectl get svc -n fluxibri api-server -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
   
   # llm-d API
   LLM_D_IP=$(kubectl get svc -n llm-d-inference-scheduler -o jsonpath='{.items[0].status.loadBalancer.ingress[0].ip}')
   
   # Ollama (already running)
   OLLAMA_IP="192.168.1.13"
   ```

2. **Update Open Web UI Environment**:
   ```bash
   docker stop open-webui
   docker rm open-webui
   
   docker run -d -p 3000:8080 \
     --add-host=host.docker.internal:host-gateway \
     -e OLLAMA_BASE_URL=http://${OLLAMA_IP}:11434 \
     -e OPENAI_API_BASE_URLS="http://${FLUXIBRI_IP}:8100;http://${LLM_D_IP}" \
     -e OPENAI_API_KEYS="dummy;dummy" \
     -v open-webui:/app/backend/data \
     --name open-webui \
     --restart unless-stopped \
     ghcr.io/open-webui/open-webui:main
   ```

3. **Configure in Web UI**:
   - Navigate to `http://192.168.1.13:3000`
   - Settings → Connections → OpenAI API
   - Add endpoints:
     - **Fluxibri**: `http://${FLUXIBRI_IP}:8100` (Name: "Fluxibri Multi-Node")
     - **llm-d**: `http://${LLM_D_IP}` (Name: "GPU vLLM")
     - **Ollama**: `http://${OLLAMA_IP}:11434` (Name: "Direct Ollama")

4. **Test Each Backend**:
   - Select "Fluxibri Multi-Node" → Send test query
   - Select "GPU vLLM" → Send test query
   - Select "Direct Ollama" → Send test query

**Expected Outcome**:
- 3 backends visible in Open Web UI model selection
- Queries route to appropriate backend
- GPU backend shows lower latency for large contexts
- Fluxibri shows distributed workload across nodes

**Success Criteria**:
- [ ] All 3 backends selectable in Open Web UI
- [ ] Test queries succeed on each backend
- [ ] Model selection dropdown shows models from all backends
- [ ] Latency comparison: GPU vLLM < Fluxibri CPU < Direct Ollama

---

### 🔌 PHASE 5: Add Raspberry Pi 2 Worker (OPTIONAL - FUTURE)

**Objective**: Add third node for 24/7 lightweight CPU workloads

**When to Deploy**:
- After Phase 3 completes successfully
- When additional CPU capacity needed
- For high-availability (node failure tolerance)

**Prerequisites**:
- [ ] Raspberry Pi 2 hardware available
- [ ] Static IP configured (recommend 192.168.1.14)
- [ ] Same network as Pi 5 coordinator

**Steps**: Follow `docs/how-to/deploy/K3s_Worker_Node_Setup.md` exactly

**Expected Outcome**:
- 3-node cluster (Pi 5 + Laptop + Pi 2)
- Workload distribution across all nodes
- Improved fault tolerance

**Success Criteria**:
- [ ] `kubectl get nodes` shows 3 Ready nodes
- [ ] Pi 2 labeled with `worker`, `hardware=raspberry-pi-2`, `accelerator=cpu`
- [ ] Low-priority workloads scheduled on Pi 2

---

## Network Architecture

### Port Allocation Table

| Service        | Port  | Protocol | Exposed | Notes                            |
| -------------- | ----- | -------- | ------- | -------------------------------- |
| K3s API Server | 6443  | TCP      | LAN     | Coordinator only                 |
| Ollama API     | 11434 | HTTP     | LAN     | Model inference (fallback)       |
| Fluxibri API   | 8100  | HTTP     | LAN     | OpenAI-compatible endpoint       |
| Orchestrator   | 9000  | gRPC     | Cluster | Internal service mesh            |
| Retriever      | 9001  | gRPC     | Cluster | Warp-Core vector search          |
| NPU Worker     | 9002  | gRPC     | Cluster | Axera NPU inference              |
| Redis          | 6379  | TCP      | Cluster | Job queue, service registry      |
| Open Web UI    | 3000  | HTTP     | LAN     | User-facing chat interface       |
| Tokenizer      | 12345 | HTTP     | Cluster | NPU preprocessing                |
| llm-d vLLM     | 8000  | HTTP     | Cluster | GPU inference (via LoadBalancer) |

### Firewall Requirements

**On Pi 5 (Coordinator)**:
```bash
# K3s API
sudo ufw allow 6443/tcp comment "K3s API Server"

# Cluster communication
sudo ufw allow 10250/tcp comment "K3s kubelet"
sudo ufw allow 2379:2380/tcp comment "K3s etcd"

# User-facing services
sudo ufw allow 3000/tcp comment "Open Web UI"
sudo ufw allow 8100/tcp comment "Fluxibri API"
```

**On Worker Nodes (Laptop, Pi 2)**:
```bash
# K3s agent
sudo ufw allow 10250/tcp comment "K3s kubelet"

# Optional: Allow NodePort range if using NodePort services
sudo ufw allow 30000:32767/tcp comment "K3s NodePort range"
```

---

## Monitoring & Observability

### Health Check Commands

**Cluster Status**:
```bash
# Node health
kubectl get nodes -o wide

# System pods
kubectl get pods -n kube-system

# Service status
kubectl get svc --all-namespaces
```

**Fluxibri Services**:
```bash
# Pod status
kubectl get pods -n fluxibri -o wide

# Logs
kubectl logs -n fluxibri -l app=orchestrator --tail=100 -f

# Worker registration
kubectl logs -n fluxibri -l app=orchestrator | grep "worker registered"
```

**llm-d Services**:
```bash
# vLLM pod status
kubectl get pods -n llm-d-inference-scheduler

# Model loading progress
kubectl logs -n llm-d-inference-scheduler -l app=vllm -f | grep "Loading"

# GPU utilization (on laptop)
nvidia-smi dmon -s u
```

**Resource Utilization**:
```bash
# Node resources
kubectl top nodes

# Pod resources
kubectl top pods --all-namespaces

# GPU allocation
kubectl describe nodes | grep -A 10 "Allocated resources"
```

### Performance Metrics

**Target Latencies** (Time to First Token):
- **GPU vLLM** (llm-d): <500ms for 7B model
- **Fluxibri CPU**: <2s for small queries, <10s for complex
- **NPU Worker**: <1s for optimized axmodel layers
- **Direct Ollama**: <3s for qwen2.5:0.5b

**Throughput Goals**:
- **GPU vLLM**: 50-100 tokens/sec (7B model)
- **Fluxibri Distributed**: 20-30 tokens/sec aggregated
- **NPU Worker**: 15-25 tokens/sec (31 layers offloaded)

---

## Rollback & Disaster Recovery

### Phase 1 Rollback (Remove Laptop Worker)

```bash
# On laptop
sudo /usr/local/bin/k3s-agent-uninstall.sh

# On Pi 5
kubectl delete node <laptop-node-name>
```

### Phase 2 Rollback (Remove GPU Plugin)

```bash
kubectl delete -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml

kubectl label nodes ${LAPTOP_NODE} accelerator=cpu --overwrite
kubectl label nodes ${LAPTOP_NODE} gpu-vendor- gpu-count-
```

### Phase 2b Rollback (Remove llm-d)

```bash
cd ~/llm-d/guides/inference-scheduling
helmfile destroy -n llm-d-inference-scheduler

kubectl delete namespace llm-d-inference-scheduler
```

### Complete Cluster Reset

```bash
# On all worker nodes
sudo /usr/local/bin/k3s-agent-uninstall.sh

# On Pi 5 coordinator
sudo /usr/local/bin/k3s-uninstall.sh

# Clean up data
sudo rm -rf /var/lib/rancher/k3s
sudo rm -rf ~/.kube
```

---

## Troubleshooting Guide

### Common Issues

**1. Worker Node Won't Join Cluster**

**Symptoms**:
```bash
kubectl get nodes
# Only shows coordinator, missing worker
```

**Diagnosis**:
```bash
# On worker node
sudo journalctl -u k3s-agent -f

# Common errors:
# - "connection refused" → Firewall blocking port 6443
# - "unauthorized" → Wrong token
# - "cgroup not found" → Missing boot parameters
```

**Solution**:
```bash
# Check connectivity
ping 192.168.1.13
telnet 192.168.1.13 6443

# Verify token matches
echo $K3S_TOKEN
# On Pi 5: sudo cat /var/lib/rancher/k3s/server/node-token

# For cgroup error (Raspberry Pi only)
sudo nano /boot/firmware/cmdline.txt
# Add: cgroup_memory=1 cgroup_enable=memory
sudo reboot
```

---

**2. GPU Not Visible to Kubernetes**

**Symptoms**:
```bash
kubectl describe node ${LAPTOP_NODE} | grep gpu
# No output or "nvidia.com/gpu: 0"
```

**Diagnosis**:
```bash
# On laptop
nvidia-smi
# Should show GPU details

# Check device plugin
kubectl get pods -n kube-system | grep nvidia-device-plugin
# Should be Running
```

**Solution**:
```bash
# Verify driver loaded
lsmod | grep nvidia

# Reinstall device plugin
kubectl delete -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml
kubectl create -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml

# Check plugin logs
kubectl logs -n kube-system -l name=nvidia-device-plugin-ds -f
```

---

**3. llm-d Pod Stuck in Pending**

**Symptoms**:
```bash
kubectl get pods -n llm-d-inference-scheduler
# NAME    READY   STATUS    RESTARTS   AGE
# vllm-0  0/1     Pending   0          5m
```

**Diagnosis**:
```bash
kubectl describe pod vllm-0 -n llm-d-inference-scheduler
# Look for Events section:
# - "Insufficient nvidia.com/gpu" → No GPU available
# - "node(s) didn't match node selector" → Wrong labels
```

**Solution**:
```bash
# Verify GPU available
kubectl describe nodes | grep "nvidia.com/gpu"
# Should show: nvidia.com/gpu: 1

# Check node labels
kubectl get nodes --show-labels | grep accelerator=gpu

# Reduce GPU request in values-single-gpu.yaml
# Change replicas from 2 to 1
```

---

**4. Model Download Timeout**

**Symptoms**:
```bash
kubectl logs vllm-0 -n llm-d-inference-scheduler
# "Downloading model..." (stuck for 20+ minutes)
```

**Diagnosis**:
```bash
# Check HuggingFace token
kubectl get secret llm-d-hf-token -n llm-d-inference-scheduler -o yaml
# Verify HF_TOKEN base64 decoded correctly

# Test HF connectivity from pod
kubectl exec vllm-0 -n llm-d-inference-scheduler -- curl -I https://huggingface.co
```

**Solution**:
```bash
# Increase timeout, model may be large (15GB for 7B)
# Monitor download progress
kubectl logs vllm-0 -n llm-d-inference-scheduler -f | grep -i download

# Alternative: Pre-download model on laptop, mount as PVC
```

---

**5. Open Web UI Can't Reach Backends**

**Symptoms**: 
- "Connection failed" in Open Web UI when selecting Fluxibri/llm-d
- Models don't appear in dropdown

**Diagnosis**:
```bash
# Test endpoints from Pi 5
curl http://${FLUXIBRI_IP}:8100/v1/models
curl http://${LLM_D_IP}/v1/models

# Check service IPs
kubectl get svc -n fluxibri
kubectl get svc -n llm-d-inference-scheduler
```

**Solution**:
```bash
# Verify LoadBalancer IPs assigned
kubectl get svc --all-namespaces | grep LoadBalancer

# If <pending>, K3s ServiceLB may need restart
kubectl rollout restart deployment -n kube-system servicelb

# Alternative: Use NodePort instead of LoadBalancer
kubectl patch svc api-server -n fluxibri -p '{"spec":{"type":"NodePort"}}'
```

---

## Success Validation Checklist

### Phase 1 Complete ✓
- [ ] 2 nodes in `kubectl get nodes` (Pi 5 + Laptop)
- [ ] Both nodes show `Ready` status
- [ ] Laptop labeled with `worker`, `hardware=laptop`, `accelerator=cpu`
- [ ] Test pod scheduled successfully on laptop

### Phase 2 Complete ✓
- [ ] `kubectl describe node ${LAPTOP_NODE}` shows `nvidia.com/gpu: 1`
- [ ] NVIDIA device plugin running in kube-system
- [ ] GPU test pod logs show `nvidia-smi` output
- [ ] Node labels updated: `accelerator=gpu`, `gpu-vendor=nvidia`

### Phase 2b Complete ✓
- [ ] vLLM pod running on GPU node
- [ ] `kubectl logs` shows "vLLM engine started successfully"
- [ ] Test API call returns valid completion
- [ ] GPU memory allocated (nvidia-smi shows usage)

### Phase 3 Complete ✓
- [ ] All Fluxibri pods `Running` in namespace
- [ ] `curl http://<api-ip>:8100/v1/models` returns model list
- [ ] Worker registration logs show Pi 5 NPU + Laptop CPU workers
- [ ] Orchestrator health check passes

### Phase 4 Complete ✓
- [ ] Open Web UI shows 3 selectable backends
- [ ] Test query succeeds on Fluxibri backend
- [ ] Test query succeeds on llm-d GPU backend
- [ ] Test query succeeds on direct Ollama backend
- [ ] Model dropdown populated from all backends

---

## Timeline & Dependencies

```
Day 1 (2025-11-03):
  ✅ Phase 0: K3s control-plane on Pi 5 (COMPLETED)
  🚀 Phase 1: Laptop CPU worker (IN PROGRESS)
  ⏳ Fluxibri build completing in background

Day 2 (2025-11-04):
  🎮 Phase 2: GPU installation on laptop
  🧠 Phase 2b: llm-d deployment with GPU
  🔧 Phase 3: Fluxibri services deployment

Day 2-3 (2025-11-04/05):
  🌐 Phase 4: Open Web UI multi-backend configuration
  ✅ End-to-end testing

Future (TBD):
  🔌 Phase 5: Raspberry Pi 2 worker (optional)
  📊 Performance optimization
  🔐 TLS/mTLS hardening for production
```

---

## References

- **K3s Documentation**: https://docs.k3s.io/
- **llm-d Repository**: https://github.com/llm-d/llm-d (v0.3.0)
- **Istio Gateway**: https://istio.io/latest/docs/setup/install/
- **NVIDIA Device Plugin**: https://github.com/NVIDIA/k8s-device-plugin
- **Fluxibri Architecture**: `docs/technical/architecture/ARCHITECTURE_CURRENT.md`
- **Worker Setup Guide**: `docs/how-to/deploy/K3s_Worker_Node_Setup.md`
- **Quick Reference**: `docs/how-to/deploy/K3s_Worker_Quick_Start.md`

---

## Appendix: Environment Variables

### Critical Environment Variables (for .env.local)

```bash
# K3s Configuration
K3S_URL="https://192.168.1.13:6443"
K3S_TOKEN="K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c"

# Fluxibri Services
ORCHESTRATOR_ADDR="orchestrator.fluxibri.svc.cluster.local:9000"
RETRIEVER_ADDR="retriever.fluxibri.svc.cluster.local:9001"
REDIS_URL="redis://redis.fluxibri.svc.cluster.local:6379/0"

# llm-d Configuration
LLM_D_ENDPOINT="http://vllm.llm-d-inference-scheduler.svc.cluster.local:8000"

# HuggingFace
HF_TOKEN="hf_YOUR_TOKEN_HERE"

# Open Web UI
OPENAI_API_BASE_URLS="http://<fluxibri-lb-ip>:8100;http://<llm-d-lb-ip>"
OPENAI_API_KEYS="dummy;dummy"
OLLAMA_BASE_URL="http://192.168.1.13:11434"
```

---

**Last Updated**: 2025-11-03  
**Author**: AI Assistant (Fluxibri Multi-Node Deployment)  
**Status**: Phase 1 In Progress (Laptop CPU Worker)
