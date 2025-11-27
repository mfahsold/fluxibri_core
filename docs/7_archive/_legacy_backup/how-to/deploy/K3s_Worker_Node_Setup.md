---
title: "K3s Worker Node Setup Guide"
summary: Complete guide to add a second Raspberry Pi as K3s worker node to existing cluster
updated: 2025-11-03
---

# K3s Worker Node Setup Guide

This guide walks you through adding a **second Raspberry Pi** as a worker node to your existing K3s cluster.

## Prerequisites

- **Coordinator Node (Pi 5)**: Already running K3s v1.33.5 with Istio
- **Worker Node (Pi 2)**: Fresh Raspberry Pi with Ubuntu/Raspberry Pi OS
- **Network**: Both Pi's on same LAN with static IPs
- **Hardware**: 
  - Pi 5 Coordinator: 192.168.1.13 (example - use your actual IP)
  - Pi 2 Worker: 192.168.1.14 (example - assign new static IP)

---

## Step 1: Prepare Worker Node

### 1.1 Set Static IP Address

On the **NEW Pi 2**, configure static IP:

```bash
# Edit netplan (Ubuntu) or dhcpcd.conf (Raspberry Pi OS)
sudo nano /etc/netplan/50-cloud-init.yaml  # Ubuntu
# OR
sudo nano /etc/dhcpcd.conf  # Raspberry Pi OS

# Example netplan config:
network:
  version: 2
  ethernets:
    eth0:
      dhcp4: false
      addresses:
        - 192.168.1.14/24  # Your chosen static IP
      routes:
        - to: default
          via: 192.168.1.1  # Your router IP
      nameservers:
        addresses:
          - 8.8.8.8
          - 1.1.1.1

# Apply changes
sudo netplan apply  # Ubuntu
# OR
sudo systemctl restart dhcpcd  # Raspberry Pi OS

# Verify
ip addr show eth0
```

### 1.2 Enable cgroup Memory Support

**CRITICAL**: K3s requires cgroup memory support enabled in boot config.

```bash
# Backup current boot config
sudo cp /boot/firmware/cmdline.txt /boot/firmware/cmdline.txt.backup

# Add cgroup parameters (must be single line!)
sudo bash -c 'tr -d "\n" < /boot/firmware/cmdline.txt > /tmp/cmdline_oneline.txt && \
echo " cgroup_memory=1 cgroup_enable=memory" >> /tmp/cmdline_oneline.txt && \
cat /tmp/cmdline_oneline.txt > /boot/firmware/cmdline.txt'

# Verify it was added
cat /boot/firmware/cmdline.txt
# Should show: ...existing params... cgroup_memory=1 cgroup_enable=memory

# Reboot to apply
sudo reboot
```

### 1.3 Update System

After reboot, update the system:

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y curl wget git
```

---

## Step 2: Get K3s Join Token from Coordinator

On the **COORDINATOR NODE (Pi 5)**, get the join token:

```bash
# Get K3s node token
sudo cat /var/lib/rancher/k3s/server/node-token

# Example output:
# K10abc123def456ghi789::server:1234567890abcdef
```

**IMPORTANT**: Copy this token - you'll need it for Step 3!

---

## Step 3: Install K3s Agent on Worker Node

On the **NEW Pi 2**, install K3s as an agent (worker):

```bash
# Set variables (replace with your actual values!)
export K3S_URL="https://192.168.1.13:6443"  # Coordinator IP with K3s API port
export K3S_TOKEN="<paste-token-from-step-2-here>"  # Token from coordinator

# Install K3s agent
curl -sfL https://get.k3s.io | sh -s - agent \
  --server ${K3S_URL} \
  --token ${K3S_TOKEN}

# Check status
sudo systemctl status k3s-agent

# Expected output:
# ● k3s-agent.service - Lightweight Kubernetes
#      Loaded: loaded
#      Active: active (running)
```

---

## Step 4: Verify Worker Node Joined Cluster

On the **COORDINATOR NODE (Pi 5)**, verify the new worker:

```bash
kubectl get nodes

# Expected output:
# NAME           STATUS   ROLES                  AGE     VERSION
# raspillm8850   Ready    control-plane,master   30m     v1.33.5+k3s1
# raspi-worker   Ready    <none>                 2m      v1.33.5+k3s1
```

Check node details:

```bash
kubectl describe node raspi-worker | grep -A 5 "Allocatable"

# You should see CPU, memory, and pods capacity
```

---

## Step 5: Label Worker Node (Optional but Recommended)

Add labels to help the **KubeAI scheduler** (and optional Petals workers)
route workloads correctly:

```bash
# On COORDINATOR node
kubectl label nodes raspi-worker node-role.kubernetes.io/worker=worker
kubectl label nodes raspi-worker hardware=raspberry-pi
kubectl label nodes raspi-worker accelerator=cpu  # or npu if it has Axera NPU

# Verify labels
kubectl get nodes --show-labels
```

---

## Step 6: Test Worker Node

Deploy a test pod to verify the worker node works:

```bash
# On COORDINATOR node
kubectl run test-nginx --image=nginx:alpine --restart=Never

# Wait a few seconds, then check
kubectl get pods -o wide

# Expected output shows pod running on one of the nodes:
# NAME         READY   STATUS    NODE
# test-nginx   1/1     Running   raspi-worker

# Cleanup
kubectl delete pod test-nginx
```

---

## Troubleshooting

### Worker Node Not Joining

**Check firewall on coordinator:**
```bash
# On Pi 5, allow K3s ports
sudo ufw allow 6443/tcp  # Kubernetes API
sudo ufw allow 10250/tcp # Kubelet
```

**Check K3s agent logs on worker:**
```bash
sudo journalctl -u k3s-agent -f
```

**Common error: "Unable to connect to server"**
- Verify coordinator IP is correct (`ping 192.168.1.13`)
- Verify K3s is running on coordinator (`sudo systemctl status k3s`)
- Check token is correct (no extra spaces)

### Worker Node Status "NotReady"

**Check cgroup is enabled:**
```bash
cat /proc/cgroups | grep memory
# Should show: memory ... 1 1 1 (enabled)
```

**If not, reboot after fixing cmdline.txt in Step 1.2**

### Pods Not Scheduling on Worker

**Check node taints:**
```bash
kubectl describe node raspi-worker | grep Taints
# Should be: Taints: <none>

# If tainted, remove:
kubectl taint nodes raspi-worker <taint-key>-
```

---

## Next Steps

After worker node is ready:

1. **Add more workers** (laptop, third Pi, etc.) using same process
2. **Deploy KubeAI GPU workers** once a laptop/desktop with GPU joins
   (Helm chart under `deploy/k3s/kubeai-*`)
3. **Scale workloads** across all nodes

---

## Quick Reference Commands

```bash
# On Coordinator (Pi 5):
kubectl get nodes                    # List all nodes
kubectl describe node <node-name>    # Node details
sudo cat /var/lib/rancher/k3s/server/node-token  # Get join token

# On Worker (Pi 2):
sudo systemctl status k3s-agent      # Check agent status
sudo journalctl -u k3s-agent -f      # View agent logs
sudo systemctl restart k3s-agent     # Restart agent

# Remove worker from cluster (if needed):
# On worker:
sudo /usr/local/bin/k3s-agent-uninstall.sh

# On coordinator:
kubectl delete node <node-name>
```

---

## Architecture After Adding Worker

```
┌──────────────────────────────────────────────┐
│           K3s Cluster (v1.33.5)             │
├──────────────────────────────────────────────┤
│                                              │
│  Coordinator (Pi 5) - 192.168.1.13          │
│  ├─ K3s Control Plane                       │
│  ├─ Istio Gateway                           │
│  ├─ kubectl / helm                          │
│  └─ Can also run workloads                  │
│                                              │
│  Worker 1 (Pi 2) - 192.168.1.14            │
│  ├─ K3s Agent                               │
│  ├─ CPU workloads                           │
│  └─ NPU workloads (if Axera NPU present)    │
│                                              │
│  Worker 2 (Laptop) - 192.168.1.X (future)  │
│  ├─ K3s Agent                               │
│  ├─ GPU workloads (NVIDIA/AMD)              │
│  └─ vLLM via KubeAI gateway                 │
└──────────────────────────────────────────────┘
```

---

## References

- [K3s Official Docs - Agent Configuration](https://docs.k3s.io/installation/configuration#configuration-with-install-script)
- [K3s GitHub - ARM64 Installation](https://github.com/k3s-io/k3s)
- [Kubernetes Nodes Documentation](https://kubernetes.io/docs/concepts/architecture/nodes/)
