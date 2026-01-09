---
title: "Add Second Raspberry Pi 5 to KubeAI Cluster"
summary: Step-by-step guide to add another Pi 5 worker node to existing K3s cluster running KubeAI for distributed LLM inference
updated: 2025-11-04
status: "COMPLETED ✅ - pi-worker-1 successfully added on 2025-11-04"
---

# Add Second Raspberry Pi 5 to KubeAI Cluster

> **✅ STATUS: COMPLETED - 2025-11-04**  
> This guide was successfully executed. The second Pi 5 (`pi-worker-1` @ 192.168.1.220) is now running as a K3s worker node.  
> See [`Pi_Worker_1_Setup_Summary.md`](./Pi_Worker_1_Setup_Summary.md) for the actual implementation details.

This guide shows how to add a **second Raspberry Pi 5** to your existing K3s cluster running KubeAI for distributed CPU/NPU-based LLM inference.

## Current Cluster Architecture

**Before** (your current setup):
```
┌─────────────────────────────────────────────────────────────┐
│ K3s Cluster                                                 │
│                                                             │
│ [Pi 5: raspillm8850]          [Laptop: x1-carbon-5th]      │
│ - Role: control-plane         - Role: worker               │
│ - IP: 192.168.1.12           - IP: 192.168.1.37            │
│ - CPU: 4 cores (ARM64)       - CPU: 4 cores (x86_64)       │
│ - Services:                  - Services:                   │
│   * KubeAI operator            * Open Web UI              │
│   * Ollama models (ARM64)      * (available for x86 pods) │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

**After** (adding second Pi 5):
```
┌────────────────────────────────────────────────────────────────────┐
│ K3s Cluster                                                        │
│                                                                    │
│ [Pi 5: raspillm8850]    [Pi 5 #2: NEW]    [Laptop: x1-carbon]    │
│ - control-plane         - worker           - worker               │
│ - 192.168.1.12         - 192.168.1.??     - 192.168.1.37          │
│ - ARM64 (4 cores)      - ARM64 (4 cores)  - x86_64 (4 cores)      │
│ - KubeAI operator      - Ollama pods      - Ollama/vLLM pods      │
│                        - NPU workloads?                            │
└────────────────────────────────────────────────────────────────────┘
```

---

## Prerequisites

### Hardware Requirements
- **Second Raspberry Pi 5** (any variant: 4GB/8GB RAM)
- **Power supply**: Official 27W USB-C adapter recommended
- **Network**: Ethernet cable or WiFi (Ethernet strongly recommended for stability)
- **Storage**: microSD card (32GB+ recommended) or NVMe SSD via PCIe HAT

### Network Requirements
- Both Pi 5's on **same LAN subnet** (e.g., 192.168.1.0/24)
- **Static IP** for new Pi 5 (assign via router DHCP reservation or manual config)
- Firewall ports open on coordinator (Pi 5 #1):
  - `6443/tcp` - Kubernetes API server
  - `10250/tcp` - Kubelet API

### Software Requirements
- **OS**: Ubuntu 24.04 LTS for Raspberry Pi OR Raspberry Pi OS (Debian 13/Trixie)
- **Kernel**: 6.12.47+ (for NPU support) or stock Ubuntu kernel
- **K3s version**: Must match coordinator (currently v1.33.5+k3s1)

---

## Step 1: Prepare the New Pi 5

### 1.1 Flash OS and Boot

1. Download **Ubuntu 24.04 LTS for Raspberry Pi** (recommended for KubeAI):
   - URL: https://ubuntu.com/download/raspberry-pi
   - Choose: **64-bit server** image

2. Flash to microSD/SSD using **Raspberry Pi Imager**:
   - Enable SSH
   - Set username/password
   - Configure WiFi (if not using Ethernet)

3. Boot the Pi 5 and SSH in:
   ```bash
   # From your laptop
   ssh ubuntu@<new-pi-ip>  # Default: ubuntu/ubuntu, will prompt to change password
   ```

### 1.2 Set Static IP Address

**Recommended**: Use router DHCP reservation (easier, survives OS reinstalls)

**Alternative** - Manual static IP on Pi:

```bash
# Edit netplan config (Ubuntu)
sudo nano /etc/netplan/50-cloud-init.yaml

# Add this configuration (adjust IPs for your network):
network:
  version: 2
  ethernets:
    eth0:
      dhcp4: false
      addresses:
        - 192.168.1.15/24  # Choose unused IP in your subnet
      routes:
        - to: default
          via: 192.168.1.1  # Your router IP
      nameservers:
        addresses:
          - 8.8.8.8
          - 1.1.1.1

# Apply changes
sudo netplan apply

# Verify
ip addr show eth0 | grep "inet "
# Should show: inet 192.168.1.15/24
```

### 1.3 Enable cgroup Memory Support

**CRITICAL**: K3s requires cgroup v2 memory support enabled at boot.

```bash
# Backup current boot config
sudo cp /boot/firmware/cmdline.txt /boot/firmware/cmdline.txt.backup

# Add cgroup parameters (MUST be single line!)
sudo bash -c 'tr -d "\n" < /boot/firmware/cmdline.txt > /tmp/cmdline_oneline.txt && \
echo " cgroup_memory=1 cgroup_enable=memory" >> /tmp/cmdline_oneline.txt && \
cat /tmp/cmdline_oneline.txt > /boot/firmware/cmdline.txt'

# Verify it was added
cat /boot/firmware/cmdline.txt
# Should end with: ... cgroup_memory=1 cgroup_enable=memory

# Reboot to apply
sudo reboot
```

**After reboot**, verify cgroup is enabled:

```bash
# SSH back in after reboot
ssh ubuntu@192.168.1.15

# Check cgroup
cat /proc/cgroups | grep memory
# Expected output:
# memory  0  120  1
#         ^       ^
#         |       |
#         |       +-- 1 = enabled
#         +-- cgroup controllers
```

### 1.4 Update System

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y curl wget git htop

# Optional: Install K3s prerequisites
sudo apt install -y iptables apparmor apparmor-utils
```

---

## Step 2: Get K3s Join Token from Coordinator

On the **COORDINATOR PI 5** (raspillm8850, 192.168.1.12):

```bash
# Get K3s server token
sudo cat /var/lib/rancher/k3s/server/node-token

# Example output:
# K10a1b2c3d4e5f6g7h8i9j0::server:1234567890abcdef1234567890abcdef
```

**IMPORTANT**: 
- Copy this **entire token** (including `::server:` part)
- Keep it secure - anyone with this token can join your cluster
- Token is stored at: `/var/lib/rancher/k3s/server/node-token`

---

## Step 3: Install K3s Agent on New Pi 5

On the **NEW PI 5** (192.168.1.15):

```bash
# Set variables (replace with your actual values!)
export K3S_URL="https://192.168.1.12:6443"  # Coordinator IP + K3s API port
export K3S_TOKEN="PASTE_YOUR_TOKEN_HERE"    # Token from Step 2

# Install K3s agent (worker mode)
curl -sfL https://get.k3s.io | sh -s - agent \
  --server ${K3S_URL} \
  --token ${K3S_TOKEN}

# Check installation status
sudo systemctl status k3s-agent

# Expected output:
# ● k3s-agent.service - Lightweight Kubernetes
#      Loaded: loaded (/etc/systemd/system/k3s-agent.service; enabled)
#      Active: active (running) since Mon 2025-11-04 09:30:00 UTC; 10s ago
```

**Troubleshooting**:

If `k3s-agent.service` fails to start:

```bash
# Check logs
sudo journalctl -u k3s-agent -n 50 --no-pager

# Common issues:
# 1. "failed to get CA certs" → Check K3S_URL and network connectivity
# 2. "invalid token" → Verify token copied correctly (no extra spaces/newlines)
# 3. "connection refused" → Check firewall on coordinator (port 6443)
```

---

## Step 4: Verify New Worker Joined Cluster

On the **COORDINATOR PI 5** (192.168.1.12):

```bash
# List all nodes
kubectl get nodes -o wide

# Expected output (should show 3 nodes now):
# NAME                            STATUS   ROLES                  AGE   VERSION        INTERNAL-IP
# raspillm8850                    Ready    control-plane,master   12h   v1.33.5+k3s1   192.168.1.12
# codeai-thinkpad-x1-carbon-5th   Ready    <none>                 11h   v1.33.5+k3s1   192.168.1.37
# raspi5-2                        Ready    <none>                 30s   v1.33.5+k3s1   192.168.1.15
```

Check node details:

```bash
# Get new node's name
NEW_NODE=$(kubectl get nodes --no-headers | grep 192.168.1.15 | awk '{print $1}')
echo "New node name: $NEW_NODE"

# Describe new node
kubectl describe node $NEW_NODE | grep -A 10 "Allocatable"

# Expected output shows:
# Allocatable:
#   cpu:                4
#   ephemeral-storage:  ...
#   memory:             ~3.8Gi (4GB) or ~7.8Gi (8GB)
#   pods:               110
```

---

## Step 5: Label and Configure New Worker

Add labels to help KubeAI scheduler route workloads appropriately:

```bash
# On COORDINATOR node (replace raspi5-2 with actual node name)
NEW_NODE="raspi5-2"  # Use actual name from kubectl get nodes

# Standard labels
kubectl label nodes $NEW_NODE node-role.kubernetes.io/worker=worker
kubectl label nodes $NEW_NODE hardware=raspberry-pi
kubectl label nodes $NEW_NODE kubernetes.io/arch=arm64

# Accelerator label (adjust based on your Pi 5 variant)
kubectl label nodes $NEW_NODE accelerator=cpu  # Standard Pi 5

# OR if you have NPU enabled (Axera AX650N):
# kubectl label nodes $NEW_NODE accelerator=npu
# kubectl label nodes $NEW_NODE axera.com/npu=ax650n

# Verify labels
kubectl get nodes $NEW_NODE --show-labels
```

**Optional**: Add node-specific taints for dedicated workloads:

```bash
# Example: Reserve this node for LLM inference only
kubectl taint nodes $NEW_NODE workload=llm-inference:NoSchedule

# To remove taint later:
# kubectl taint nodes $NEW_NODE workload=llm-inference:NoSchedule-
```

---

## Step 6: Deploy Test Workload

Verify the new worker can run pods:

```bash
# Deploy test pod with ARM64 nodeSelector
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: Pod
metadata:
  name: test-nginx-arm64
  namespace: default
spec:
  nodeSelector:
    kubernetes.io/arch: arm64
  containers:
  - name: nginx
    image: nginx:alpine
    resources:
      requests:
        cpu: 100m
        memory: 128Mi
EOF

# Wait for pod to start
kubectl wait --for=condition=Ready pod/test-nginx-arm64 --timeout=60s

# Verify it's running on new node
kubectl get pod test-nginx-arm64 -o wide

# Expected output:
# NAME                READY   STATUS    NODE
# test-nginx-arm64    1/1     Running   raspi5-2  # Your new node!

# Cleanup
kubectl delete pod test-nginx-arm64
```

---

## Step 7: Configure KubeAI for Multi-Node Deployment

Now that you have 2 ARM64 Pi 5's + 1 x86_64 laptop, configure KubeAI to distribute Ollama workloads:

### 7.1 Update KubeAI Models for Multi-Replica Scaling

Edit your existing Ollama model configuration:

```bash
# On coordinator
kubectl edit model qwen2-5-0-5b-ollama -n kubeai-system
```

Change scaling parameters:

```yaml
spec:
  minReplicas: 2        # Run on both Pi 5's
  maxReplicas: 3        # Allow scaling to laptop if needed
  targetRequests: 50    # Scale earlier (was 100)
```

**Or** apply updated configuration:

```bash
# Update deploy/k3s/kubeai-ollama-models.yaml with new scaling
kubectl apply -f deploy/k3s/kubeai-ollama-models.yaml
```

### 7.2 Verify Multi-Node Deployment

```bash
# Check model pods distribution
kubectl get pods -n kubeai-system -o wide -l model=qwen2-5-0-5b-ollama

# Expected output (after scaling):
# NAME                                    NODE
# model-qwen2-5-0-5b-ollama-xxx-abc      raspillm8850    # Original Pi 5
# model-qwen2-5-0-5b-ollama-xxx-def      raspi5-2        # New Pi 5!
```

---

## Step 8: Configure Open Web UI (Optional)

If you're using Open Web UI for chat interface, update it to see all models:

```bash
# Restart Open Web UI to refresh model list
kubectl rollout restart statefulset/open-webui -n kubeai-system

# Wait for restart
kubectl wait --for=condition=Ready pod/open-webui-0 -n kubeai-system --timeout=120s

# Get Open Web UI URL (if using NodePort)
kubectl get svc open-webui -n kubeai-system
```

Access Open Web UI at: `http://192.168.1.37:3000` (or your laptop's IP)

---

## Architecture Best Practices

### Recommended Node Roles

For **optimal performance** with 2 Pi 5's + 1 laptop:

```
┌─────────────────────────────────────────────────────────────┐
│ Workload Distribution Strategy                             │
├─────────────────────────────────────────────────────────────┤
│ Pi 5 #1 (raspillm8850):                                    │
│   - K3s control plane                                      │
│   - KubeAI operator                                        │
│   - Ollama model pods (ARM64, always-on)                   │
│   - Lightweight inference (Qwen 0.5B, TinyLlama)           │
│                                                             │
│ Pi 5 #2 (NEW):                                             │
│   - K3s worker only                                        │
│   - Ollama model pods (ARM64, scale-to-demand)             │
│   - NPU workloads (if Axera enabled)                       │
│   - Energy-efficient 24/7 availability                     │
│                                                             │
│ Laptop (x1-carbon):                                        │
│   - K3s worker (on-demand)                                 │
│   - vLLM CPU pods (x86_64 only)                            │
│   - Larger models (7B+, requires more RAM)                 │
│   - Development/testing workloads                          │
│   - OK to sleep/shutdown when not needed                   │
└─────────────────────────────────────────────────────────────┘
```

### Power Efficiency

**24/7 Base Load** (2 Pi 5's):
- Idle: ~10W total (5W each)
- Light inference (Qwen 0.5B): ~15W total
- Heavy inference (both Pi's busy): ~25W total

**On-Demand Boost** (laptop joins):
- Idle: +15W (total ~25W)
- Heavy inference: +45W (total ~70W)

**Cost Analysis** (Germany electricity ~€0.30/kWh):
- Base 24/7 (2 Pi 5's): ~€32/year
- +Laptop 8h/day: +€40/year
- Total: ~€72/year for 3-node cluster

---

## Troubleshooting

### Worker Node Not Joining

**Symptom**: `k3s-agent` fails to start or node doesn't appear in `kubectl get nodes`

**Diagnosis**:
```bash
# On NEW Pi 5
sudo journalctl -u k3s-agent -n 100 --no-pager | grep -i error

# Common errors:
# 1. "failed to get CA certs" → Network issue or wrong K3S_URL
# 2. "invalid token" → Token copied incorrectly
# 3. "connection refused" → Firewall blocking port 6443
```

**Fix - Check network connectivity**:
```bash
# From NEW Pi 5, test reach coordinator
ping -c 3 192.168.1.12

# Test K3s API port
curl -k https://192.168.1.12:6443
# Should return: "404 page not found" or similar (means port is open)
```

**Fix - Firewall on coordinator**:
```bash
# On COORDINATOR Pi 5
sudo ufw status

# If firewall is active, allow K3s ports:
sudo ufw allow 6443/tcp comment 'K3s API server'
sudo ufw allow 10250/tcp comment 'Kubelet API'
sudo ufw reload
```

### Node Status "NotReady"

**Symptom**: Node shows in `kubectl get nodes` but STATUS is "NotReady"

**Diagnosis**:
```bash
kubectl describe node <node-name> | grep -A 20 "Conditions:"
# Look for:
# - MemoryPressure: True → Not enough memory
# - DiskPressure: True → Disk almost full
# - PIDPressure: True → Too many processes
# - Ready: False → Check kubelet logs
```

**Fix - Check kubelet**:
```bash
# On worker node
sudo systemctl status k3s-agent
sudo journalctl -u k3s-agent -f

# Restart if needed
sudo systemctl restart k3s-agent
```

### Pods Not Scheduling on New Node

**Symptom**: Pods stay "Pending" or all schedule on old nodes

**Diagnosis**:
```bash
kubectl describe pod <pod-name> -n kubeai-system | grep -A 10 "Events:"
# Look for:
# - "Insufficient cpu" → Node doesn't have enough CPU
# - "Insufficient memory" → Node doesn't have enough RAM
# - "node(s) didn't match Pod's node affinity/selector" → Labels mismatch
```

**Fix - Check node resources**:
```bash
kubectl describe node <new-node> | grep -A 10 "Allocated resources:"

# If heavily loaded, scale down other pods:
kubectl scale deployment <name> --replicas=0 -n <namespace>
```

### Different K3s Versions

**Symptom**: New node joins but pods fail with "version mismatch" errors

**Fix - Match K3s version**:
```bash
# Check coordinator version
kubectl version --short
# Server Version: v1.33.5+k3s1

# On new worker, install specific version:
curl -sfL https://get.k3s.io | INSTALL_K3S_VERSION=v1.33.5+k3s1 sh -s - agent \
  --server https://192.168.1.12:6443 \
  --token "YOUR_TOKEN"
```

---

## Next Steps

After successfully adding the second Pi 5:

1. **Test distributed inference**:
   ```bash
   # Send multiple concurrent requests to KubeAI
   for i in {1..10}; do
     curl -X POST http://10.43.88.2/v1/chat/completions \
       -H "Content-Type: application/json" \
       -d '{"model":"qwen2-5-0-5b-ollama","messages":[{"role":"user","content":"Hello '${i}'"}]}' &
   done
   wait
   
   # Check which nodes handled the load
   kubectl top pods -n kubeai-system
   ```

2. **Monitor cluster health**:
   - See: `docs/2_how-to/deploy/K3s_Monitoring_Guide.md`
   - Install Prometheus + Grafana for metrics
   - Track inference latency and throughput

3. **Enable NPU acceleration** (if Pi 5 has Axera AX650N):
  - See: `docs/7_archive/research/Axera_NPU_Integration_Research.md`
   - Configure NPU-specific models
   - Benchmark NPU vs CPU performance

4. **Configure GitOps** (for easier cluster management):
   - See: `docs/2_how-to/deploy/K3s_GitOps_Guide.md`
   - Use Flux or ArgoCD to manage deployments
   - Store cluster configs in Git

---

## Related Documentation

- **General worker setup**: `docs/2_how-to/deploy/K3s_Worker_Node_Setup.md`
- **Quick commands**: `docs/2_how-to/deploy/K3s_Worker_Quick_Start.md`
- **KubeAI configuration**: `docs/2_how-to/deploy/KubeAI_CPU_Worker_Setup.md`
- **Multi-node best practices**: `docs/2_how-to/deploy/K3s_Best_Practices.md`
- **Monitoring guide**: `docs/2_how-to/deploy/K3s_Monitoring_Guide.md`

---

## Summary Checklist

Before you start:
- [ ] Second Pi 5 flashed with Ubuntu 24.04 LTS
- [ ] Static IP assigned (via DHCP reservation or manual config)
- [ ] Both Pi's on same network, can ping each other
- [ ] K3s token copied from coordinator

Installation steps:
- [ ] Enable cgroup memory in boot config + reboot
- [ ] Install K3s agent with coordinator URL and token
- [ ] Verify node appears in `kubectl get nodes` as Ready
- [ ] Label node with role/hardware/accelerator labels
- [ ] Test pod deployment with nodeSelector

Post-installation:
- [ ] Update KubeAI models for multi-replica scaling
- [ ] Monitor pod distribution across nodes
- [ ] Test distributed inference performance
- [ ] Document actual node IPs and names for your setup

**Estimated time**: 30-45 minutes (including OS flash and reboots)

**Difficulty**: Intermediate (requires SSH, basic Kubernetes knowledge)
