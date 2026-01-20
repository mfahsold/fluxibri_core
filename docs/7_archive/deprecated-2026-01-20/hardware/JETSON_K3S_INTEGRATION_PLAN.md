---
title: "NVIDIA Jetson K3s Integration Plan"
updated: 2026-01-09
---

# NVIDIA Jetson K3s Integration Plan

**Status**: 🔵 Planning Phase
**Target Device**: NVIDIA Jetson at 192.168.1.155 (hostname: codeaijetson-desktop.lan)
**Date**: 2025-11-09
**Objective**: Add Jetson as GPU-accelerated worker node to Fluxibri K3s cluster

---

## Executive Summary

The NVIDIA Jetson at 192.168.1.155 is **reachable and responsive** with SSH access available. This document provides a step-by-step plan to integrate it into the Fluxibri K3s cluster as a GPU-accelerated worker node.

**Current Cluster Status**:
- Control Plane: 192.168.1.12 (Raspberry Pi 5) - **UNREACHABLE** from worker nodes
- GPU Worker: 192.168.1.215 (Laptop with Axera NPU) - Currently running Docker services
- CPU Worker: 192.168.1.37 (ThinkPad x1 Carbon)
- Pi Worker: 192.168.1.220 (Raspberry Pi)
- **NEW**: 192.168.1.155 (NVIDIA Jetson) - Ready for integration

---

## Pre-Integration Checklist

### Prerequisites Verification

**On Jetson (192.168.1.155)**:
- [ ] SSH access: `ssh codeai@192.168.1.155` (password required)
- [ ] Network connectivity: `ping 192.168.1.1` (gateway)
- [ ] NVIDIA GPU present: `nvidia-smi` command available
- [ ] Container runtime installed (Docker or containerd)
- [ ] K3s prerequisites met (Linux kernel 3.10+, 512MB RAM free)

**Current Status**:
- ✅ Network reachable: `ping 192.168.1.155` responds (RTT: ~50-300ms)
- ✅ SSH port open: `nc -zv 192.168.1.155 22` succeeds
- ✅ DNS resolution: `codeaijetson-desktop.lan` resolves correctly
- ⚠️ SSH credentials: Requires interactive password input (need manual SSH or passwordless setup)

---

## Phase 1: Network & Connectivity (Priority: CRITICAL)

### 1.1 Resolve Coordinator Unreachability

**Current Issue**: Control plane at 192.168.1.12 is unreachable from worker nodes

**Diagnostics to Run** (on current machine 192.168.1.215):

```bash
# Test coordinator connectivity
ping -c 3 192.168.1.12
traceroute 192.168.1.12

# Check if network interface is correct
ip addr show | grep 192.168
ip route show

# Check if Flannel networking is interfering
ip link show | grep flannel

# Test from different machines
# From Jetson: ssh -c "ping 192.168.1.12"
# From ThinkPad: ssh user@192.168.1.37 "ping 192.168.1.12"

# Check if coordinator is actually online
nmap -p 22,6443,8080 192.168.1.12
```

**Root Causes to Investigate**:
1. Coordinator is powered off or rebooting
2. Network cable disconnected or WiFi association lost
3. Firewall rules blocking 192.168.x.x traffic
4. Routing issue in Flannel VXLAN configuration
5. IP conflict or DHCP lease expired

**Resolution Steps**:
1. Verify coordinator is powered on and connected to network
2. Check coordinator's WiFi or Ethernet connection
3. Restart K3s on coordinator: `sudo systemctl restart k3s`
4. Verify K3s API is accessible: `curl -k https://192.168.1.12:6443/healthz`
5. If still unreachable, may need to physically check coordinator

### 1.2 Establish Jetson Network Identity

```bash
# On Jetson (via SSH)
hostname
hostname -I

# Add to /etc/hosts on all nodes for DNS resolution
# Already resolved via reverse DNS: codeaijetson-desktop.lan

# Update cluster DNS (CoreDNS ConfigMap on K3s control plane)
kubectl edit configmap -n kube-system coredns
# Add entry:
# codeaijetson.fluxibri.lan:  192.168.1.155
```

**Result**: Jetson accessible as `codeaijetson-desktop.lan` or `192.168.1.155`

---

## Phase 2: Jetson Preparation (OS & Drivers)

### 2.1 SSH Access Setup (MANUAL STEP REQUIRED)

Since interactive password input is needed, **you will need to**:

```bash
# Option A: Manual SSH to Jetson
ssh codeai@192.168.1.155
# Enter password when prompted

# Option B: Set up SSH key-based authentication
ssh-copy-id -i ~/.ssh/id_rsa.pub codeai@192.168.1.155
# Then configure passwordless sudo
```

**After gaining SSH access, stay logged in for remaining steps**

### 2.2 Verify NVIDIA GPU & CUDA

```bash
# Check GPU availability
nvidia-smi

# Check CUDA version
nvcc --version

# Check cuDNN
dpkg -l | grep cudnn

# Expected output: NVIDIA Jetson has GPU cores ready for inference
```

### 2.3 Install Container Runtime (NVIDIA Container Toolkit)

```bash
# Install NVIDIA Container Toolkit (enables GPU access in containers)
curl https://nvidia.github.io/libnvidia-container/gpgkey | sudo apt-key add -
distribution=$(. /etc/os-release;echo $ID$VERSION_ID)
curl -s -L https://nvidia.github.io/libnvidia-container/$distribution/libnvidia-container.list | \
  sudo tee /etc/apt/sources.list.d/nvidia-container-toolkit.list

sudo apt-get update
sudo apt-get install -y nvidia-container-toolkit

# Configure Docker/containerd to use NVIDIA runtime
sudo nvidia-ctk runtime configure --runtime=docker
sudo systemctl restart docker

# Verify GPU is accessible to containers
docker run --rm --gpus all ubuntu nvidia-smi
```

### 2.4 Install K3s Agent Prerequisites

```bash
# Install required packages
sudo apt-get update
sudo apt-get install -y curl wget git

# Create K3s directories
sudo mkdir -p /var/lib/rancher/k3s/storage
sudo chmod 0755 /var/lib/rancher/k3s/storage
```

---

## Phase 3: K3s Agent Installation

### 3.1 Get K3s Token from Coordinator

**On Coordinator (192.168.1.12)** (when reachable):

```bash
# Get the agent token
sudo cat /var/lib/rancher/k3s/server/agent-token
# Output will be: K10abc123def456...

# Get K3s API endpoint
curl -k https://localhost:6443/healthz
# (or directly access via: https://192.168.1.12:6443)
```

**If Coordinator Unreachable**:
- The token may need to be obtained through secure means
- Alternative: Temporarily connect a different reachable node to get token

### 3.2 Join Jetson to K3s Cluster

**On Jetson (192.168.1.155)**:

```bash
# Download join script from repository
cd /home/codeai
git clone https://github.com/[user]/fluxibri-core.git
cd fluxibri-core/scripts/cluster

# Make script executable
chmod +x join_k3s_cluster.sh

# Join the cluster (replace with actual token and URL)
sudo ./join_k3s_cluster.sh https://192.168.1.12:6443 "K10abc123def456..."

# Monitor join progress
sudo journalctl -xeu k3s-agent.service -f

# Verify node status (wait 30-60 seconds for node registration)
sudo kubectl get nodes -o wide
# Should show: codeaijetson-desktop NotReady (then Ready after initialization)
```

### 3.3 Verify K3s Agent Status

```bash
# Check agent service
sudo systemctl status k3s-agent.service

# Check kubelet logs
sudo journalctl -xeu k3s-agent.service | tail -50

# If failed, check common issues:
# 1. Token expired or incorrect
# 2. API endpoint not reachable
# 3. Container runtime not properly configured
# 4. Disk space insufficient

# Troubleshoot if needed
sudo /usr/local/bin/k3s-agent-uninstall.sh  # Clean slate
sudo ./join_k3s_cluster.sh https://192.168.1.12:6443 "K10abc123..."  # Retry
```

---

## Phase 4: GPU Resource Configuration

### 4.1 Detect GPU Type

```bash
# On Jetson
nvidia-smi --query-gpu=name --format=csv,noheader
# Expected: NVIDIA Jetson Orin / Xavier / AGX / etc.

# Get GPU device ID
lspci | grep -i nvidia
# Expected: NVIDIA memory controller or similar
```

### 4.2 Install GPU Device Plugin

**Option A: NVIDIA GPU Device Plugin (Recommended for Jetson)**

```bash
# On Jetson node or via kubectl from coordinator
kubectl apply -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/main/nvidia-device-plugin.yml

# Verify deployment
kubectl get daemonset -n kube-system nvidia-device-plugin

# Check available GPU resources
kubectl describe node codeaijetson-desktop | grep -A5 "Allocated resources"
# Should show: nvidia.com/gpu: 1 (or higher)
```

**Option B: Custom Device Plugin (if NVIDIA plugin has issues)**

```bash
# Use ROCm pattern (already in cluster) but modify for NVIDIA
# See: /home/codeai/fluxibri_core/deploy/k3s/kubeai-resource-profiles-enhanced.yaml
```

### 4.3 Configure Node Labels for GPU Scheduling

```bash
# Label the Jetson node as GPU worker
kubectl label nodes codeaijetson-desktop accelerator=nvidia-gpu
kubectl label nodes codeaijetson-desktop hardware-type=jetson
kubectl label nodes codeaijetson-desktop compute-capability=high-performance

# Verify labels
kubectl get nodes --show-labels | grep jetson

# Later, use in Pod specs:
# nodeSelector:
#   accelerator: nvidia-gpu
# or
# affinity:
#   nodeAffinity:
#     requiredDuringSchedulingIgnoredDuringExecution:
#       nodeSelectorTerms:
#       - matchExpressions:
#         - key: accelerator
#           operator: In
#           values:
#           - nvidia-gpu
```

### 4.4 Test GPU Scheduling

```bash
# Create test pod
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: Pod
metadata:
  name: gpu-test-jetson
spec:
  nodeSelector:
    accelerator: nvidia-gpu
  containers:
  - name: cuda-test
    image: nvidia/cuda:12.0-runtime-ubuntu22.04
    command: ["nvidia-smi"]
    resources:
      limits:
        nvidia.com/gpu: 1
  restartPolicy: Never
EOF

# Monitor pod execution
kubectl logs -f gpu-test-jetson
# Expected output: NVIDIA GPU information from Jetson's GPU

# Verify GPU was actually used
kubectl describe pod gpu-test-jetson | grep -i gpu
```

---

## Phase 5: Deploy GPU-Accelerated Services

### 5.1 Deploy ComfyUI to Jetson

**Jetson Configuration**:
- GPU: NVIDIA Jetson (supports CUDA-based image generation)
- Memory: Configure vLLM or stable-diffusion to fit Jetson's VRAM
- Models: Use smaller models optimized for edge devices

**Deployment Steps**:

```bash
# Create GPU workload on Jetson
cat <<EOF | kubectl apply -f -
apiVersion: apps/v1
kind: Deployment
metadata:
  name: comfyui
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: comfyui
  template:
    metadata:
      labels:
        app: comfyui
    spec:
      nodeSelector:
        accelerator: nvidia-gpu
      containers:
      - name: comfyui
        image: ghcr.io/comfyanonymous/comfyui:latest
        ports:
        - containerPort: 8188
        resources:
          limits:
            nvidia.com/gpu: 1
            memory: "4Gi"
          requests:
            memory: "2Gi"
        volumeMounts:
        - name: models
          mountPath: /models
        - name: outputs
          mountPath: /outputs
      volumes:
      - name: models
        persistentVolumeClaim:
          claimName: comfyui-models
      - name: outputs
        emptyDir: {}
---
apiVersion: v1
kind: Service
metadata:
  name: comfyui
spec:
  selector:
    app: comfyui
  ports:
  - protocol: TCP
    port: 8188
    targetPort: 8188
  type: LoadBalancer
EOF

# Verify deployment
kubectl get deployment comfyui
kubectl logs -f deployment/comfyui
```

### 5.2 Deploy vLLM (Inference) to Jetson

```bash
# vLLM optimized for Jetson GPUs
cat <<EOF | kubectl apply -f -
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vllm-jetson
  namespace: kubeai-system
spec:
  replicas: 1
  selector:
    matchLabels:
      app: vllm-jetson
  template:
    metadata:
      labels:
        app: vllm-jetson
    spec:
      nodeSelector:
        accelerator: nvidia-gpu
      containers:
      - name: vllm
        image: vllm/vllm-openai:latest
        env:
        - name: MODEL_NAME
          value: "meta-llama/Llama-3.1-8B-Instruct"  # Adjust for Jetson VRAM
        - name: VLLM_GPU_MEMORY_UTILIZATION
          value: "0.7"  # Conservative for Jetson
        - name: CUDA_VISIBLE_DEVICES
          value: "0"
        ports:
        - containerPort: 8000
        resources:
          limits:
            nvidia.com/gpu: 1
            memory: "8Gi"
          requests:
            nvidia.com/gpu: 1
            memory: "4Gi"
      restartPolicy: Always
EOF

# Access vLLM API
kubectl port-forward -n kubeai-system svc/vllm-jetson 8000:8000
# API available at: http://localhost:8000/v1/chat/completions
```

---

## Phase 6: Backend Services Deployment

### 6.1 Deploy Missing Dependencies

**Current Status**: Open WebUI and n8n are running on Docker locally but cannot reach:
- `api_server:8100` (llm-d gateway)
- `redis:6379` (caching)
- `searxng:8080` (web search)
- `ollama:11434` (embedding models)

**Deployment Strategy**:

```bash
# Option A: Deploy all services to K3s cluster (Recommended)
# Services will be accessible via ClusterIP or Ingress

# Option B: Deploy to Docker Compose on current machine
# Then configure K3s services to route to Docker network bridge

# Option C: Hybrid approach
# - Keep frontend services (OpenWebUI, n8n) on Docker locally
# - Deploy backend services (api_server, ollama, redis) to K3s
# - Configure networking between Docker and K3s networks
```

**Recommended Approach**: Deploy all to K3s for consistency and scalability

### 6.2 Restore Cluster Connectivity First

**BLOCKER**: Cannot deploy to K3s until coordinator is reachable

**Workaround**: Use local Docker Compose to complete Open WebUI/n8n setup

```bash
# On current machine (192.168.1.215)
cd /home/codeai/fluxibri_core/deploy/compose

# Identify missing services from current docker-compose.yml
docker-compose config | grep "image:" | sort -u

# Start all services (skipping orchestrator)
# Note: Will need to work around REGISTRY=registry.registry.svc.cluster.local:5000 issue
```

---

## Phase 7: Monitoring & Verification

### 7.1 Cluster Status Dashboard

```bash
# From coordinator (when reachable)
kubectl get nodes -o wide
kubectl get pods -A
kubectl top nodes
kubectl top pods -A

# Monitor Jetson specifically
kubectl get node codeaijetson-desktop -o yaml
kubectl describe node codeaijetson-desktop
kubectl logs -n kube-system -l node=codeaijetson-desktop
```

### 7.2 GPU Metrics

```bash
# From Jetson (SSH access)
nvidia-smi  # GPU utilization
nvtop       # Real-time GPU monitoring (if installed: sudo apt install nvtop)

# From K3s
# Monitor via Prometheus (if configured)
kubectl port-forward -n prometheus svc/prometheus 9090:9090
# Query: DCGM_FI_DEV_GPU_UTIL, DCGM_FI_DEV_FB_FREE, etc.
```

### 7.3 Application Testing

```bash
# Test ComfyUI on Jetson
curl -s http://jetson-ip:8188/api/system/status | jq .

# Test vLLM inference
curl -X POST http://jetson-ip:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama-3.1-8b",
    "messages": [{"role": "user", "content": "Hello"}],
    "max_tokens": 50
  }'

# Test Open WebUI can reach backend services
curl -s http://localhost:3000/api/config | jq .
```

---

## Implementation Timeline

### Week 1: Network & Preparation
- [ ] Day 1: Resolve coordinator connectivity issue
- [ ] Day 2: Set up Jetson SSH access and verify GPU
- [ ] Day 3: Install container runtime and K3s prerequisites
- [ ] Day 4: Install K3s agent on Jetson
- [ ] Day 5: Verify node joined cluster

### Week 2: GPU & Services
- [ ] Day 6: Install GPU device plugin
- [ ] Day 7: Test GPU scheduling
- [ ] Day 8: Deploy ComfyUI to Jetson
- [ ] Day 9: Deploy vLLM to Jetson
- [ ] Day 10: Verify GPU workloads running

### Week 3: Integration & Completion
- [ ] Day 11: Deploy backend services to K3s
- [ ] Day 12: Configure networking between Docker and K3s
- [ ] Day 13: Update Open WebUI/n8n to use K3s services
- [ ] Day 14: Full integration testing
- [ ] Day 15: Documentation and cleanup

---

## Troubleshooting Guide

### Issue 1: K3s Agent Won't Join
**Symptoms**: `k3s-agent` service fails, logs show "unauthorized", "connection refused"

**Solutions**:
1. Verify token is correct: `sudo cat /var/lib/rancher/k3s/server/agent-token` on coordinator
2. Verify API endpoint is reachable: `curl -k https://192.168.1.12:6443/healthz`
3. Check firewall: `sudo ufw status` (disable if blocking port 6443)
4. Clean up and retry: `sudo /usr/local/bin/k3s-agent-uninstall.sh && sudo ./join_k3s_cluster.sh ...`

### Issue 2: GPU Not Detected
**Symptoms**: `nvidia-smi` shows no GPU, device plugin reports 0 GPUs

**Solutions**:
1. Verify driver: `nvidia-smi --query-gpu=name --format=csv`
2. Check NVIDIA container toolkit: `docker run --rm --gpus all ubuntu nvidia-smi`
3. Restart container runtime: `sudo systemctl restart docker`
4. Check device permissions: `ls -la /dev/nvidia*`

### Issue 3: Pod Won't Schedule on GPU Node
**Symptoms**: Pod stuck in `Pending`, events show `no matching node selector`

**Solutions**:
1. Verify node has GPU label: `kubectl get nodes --show-labels | grep jetson`
2. Check GPU availability: `kubectl describe node codeaijetson-desktop | grep -i gpu`
3. Verify resource request: Pod must request `nvidia.com/gpu: 1` in limits
4. Check node selectors: Pod must have `nodeSelector: {accelerator: nvidia-gpu}`

### Issue 4: Container Runtime Not Using GPU
**Symptoms**: Pod runs but `nvidia-smi` shows 0% utilization

**Solutions**:
1. Verify image supports GPU: Use NVIDIA official image or one with CUDA
2. Check runtime configuration: `docker info | grep nvidia`
3. Verify environment: Add `--gpus all` to docker run commands
4. Check K3s container runtime config: Edit `/var/lib/rancher/k3s/agent/etc/containerd/config.toml`

---

## Critical Configuration Files

### Files to Update/Create

1. **CoreDNS Configuration** (for Jetson DNS):
   - `/home/codeai/fluxibri_core/deploy/k3s/coredns-custom.yaml`
   - Add: `codeaijetson.fluxibri.lan:  192.168.1.155`

2. **Node Labels & Taints**:
   - Label nodes: `accelerator=nvidia-gpu`, `hardware-type=jetson`
   - Apply via: `kubectl label nodes ...`

3. **GPU Device Plugin**:
   - `/home/codeai/fluxibri_core/deploy/k3s/nvidia-device-plugin.yaml` (create)
   - Or apply: `kubectl apply -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/main/nvidia-device-plugin.yml`

4. **ComfyUI Deployment**:
   - Create: `/home/codeai/fluxibri_core/deploy/k3s/comfyui-jetson.yaml`
   - Jetson-specific configuration (smaller models, memory limits)

5. **vLLM Deployment**:
   - Create: `/home/codeai/fluxibri_core/deploy/k3s/vllm-jetson.yaml`
   - GPU memory optimization for Jetson

---

## Success Criteria

**Integration Complete When**:
- ✅ Jetson node shows `Ready` in `kubectl get nodes`
- ✅ GPU resources visible: `nvidia.com/gpu: 1` in node status
- ✅ Test pod successfully executes on Jetson GPU
- ✅ ComfyUI pod running and responding to API requests
- ✅ vLLM pod running and processing inference requests
- ✅ Open WebUI can reach backend services and models appear
- ✅ n8n workflows can call KubeAI via Jetson endpoints
- ✅ Monitoring shows Jetson GPU utilization

---

## References & Documentation

**Key Scripts**:
- Cluster join: `/home/codeai/fluxibri_core/scripts/cluster/join_k3s_cluster.sh`
- Node prep: `/home/codeai/fluxibri_core/scripts/k3s/prepare_local_path_storage.sh`
- HF secret: `/home/codeai/fluxibri_core/scripts/k3s/apply_hf_secret.sh`

**Deployment Specs**:
- ComfyUI: `/home/codeai/fluxibri_core/deploy/k3s/comfyui-deployment.yaml`
- vLLM: `/home/codeai/fluxibri_core/deploy/k3s/kubeai-models-optimized.yaml`
- Ingress: `/home/codeai/fluxibri_core/deploy/k3s/ingress-*.yaml`

**Documentation**:
- Cluster topology: `/home/codeai/fluxibri_core/docs/2_how-to/k8s/deployment_status_20251103.md`
- Network setup: `/home/codeai/fluxibri_core/docs/deployment/Multinode_Local_Network_Setup.md`
- GPU integration: `docs/2_how-to/deploy/COMFYUI_DEPLOYMENT_AND_INTEGRATION.md`

**External Resources**:
- NVIDIA GPU Device Plugin: https://github.com/NVIDIA/k8s-device-plugin
- K3s Documentation: https://docs.k3s.io/
- Jetson Documentation: https://docs.nvidia.com/jetson/

---

## Next Immediate Actions

1. **URGENT**: Resolve coordinator connectivity (192.168.1.12 unreachable)
   - Check if coordinator is powered on
   - Verify network connectivity
   - Restart K3s service

2. **Set up Jetson SSH access** (manual interaction needed)
   - SSH to Jetson with password
   - Enable passwordless sudo or set up SSH keys

3. **Obtain K3s agent token**
   - From coordinator: `sudo cat /var/lib/rancher/k3s/server/agent-token`
   - Securely transmit to Jetson

4. **Run cluster join script**
   - Execute on Jetson: `sudo ./join_k3s_cluster.sh https://192.168.1.12:6443 "K10..."`

5. **Verify node status**
   - From coordinator: `kubectl get nodes`
   - Should show `codeaijetson-desktop Ready`

---

**Document Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: Ready for Implementation
**Complexity**: Moderate (requires manual SSH steps)
