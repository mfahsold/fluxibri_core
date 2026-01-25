---
title: "NVIDIA Jetson K3s Integration - Quick Start Guide"
updated: 2026-01-09
---

# NVIDIA Jetson K3s Integration - Quick Start Guide

**🚀 Start Here**: This is the executive action plan. See `JETSON_K3S_INTEGRATION_PLAN.md` for detailed documentation.

---

## Current Status

| Component | Status | Details |
|-----------|--------|---------|
| Jetson Reachable | ✅ Yes | <JETSON_IP>5 responds to ping (RTT: ~50-300ms) |
| SSH Available | ✅ Yes | Port 22 open, password auth required |
| DNS Resolution | ✅ Yes | `jetson-worker.lan` resolves correctly |
| Coordinator | 🔴 Unreachable | <CONTROL_PLANE_IP> - BLOCKER for full cluster ops |
| Frontend Services | ✅ Running | Open WebUI (3000), n8n (5678), PostgreSQL |

---

## Immediate Action Items (Next 24 Hours)

### 1. Diagnose Coordinator Issue (CRITICAL)
**Time: 15 minutes**

```bash
# Quick diagnostics
ping -c 5 <CONTROL_PLANE_IP>
traceroute <CONTROL_PLANE_IP>
nmap -p 22,6443,8080 <CONTROL_PLANE_IP>

# Try from another node
ssh user@<WORKER_AMD64_IP> "ping <CONTROL_PLANE_IP>"  # ThinkPad
ssh user@<IP> "ping <CONTROL_PLANE_IP>" # Pi worker

# Check local networking
ip addr show
ip route show
```

**If Coordinator Is Online**:
- Proceed to Jetson integration
- Plan: 4 hours for full integration

**If Coordinator Is Offline**:
- Power on coordinator
- Wait 2-3 minutes for K3s to start
- Verify API: `curl -k https://<CONTROL_PLANE_IP>:6443/healthz`

### 2. Set Up Jetson SSH Access (MANUAL)
**Time: 5 minutes**

```bash
# You need to do this manually (interactive password input)
ssh <user>@<JETSON_IP>5
# Enter password when prompted

# Then stay in that session and follow Phase 2 steps below
```

### 3. Quick Jetson Setup (Phase 2)
**Time: 30 minutes**

**On Jetson (via SSH)**:

```bash
# Step 1: Verify GPU
nvidia-smi
# Expected: Shows NVIDIA GPU info

# Step 2: Install prerequisites
sudo apt-get update
sudo apt-get install -y curl wget git docker.io

# Step 3: Install NVIDIA container toolkit
curl https://nvidia.github.io/libnvidia-container/gpgkey | sudo apt-key add -
distribution=$(. /etc/os-release;echo $ID$VERSION_ID)
curl -s -L https://nvidia.github.io/libnvidia-container/$distribution/libnvidia-container.list | \
  sudo tee /etc/apt/sources.list.d/nvidia-container-toolkit.list
sudo apt-get update
sudo apt-get install -y nvidia-container-toolkit

# Step 4: Configure Docker
sudo nvidia-ctk runtime configure --runtime=docker
sudo systemctl restart docker

# Step 5: Verify GPU in containers
docker run --rm --gpus all ubuntu nvidia-smi
```

### 4. Join Cluster (Phase 3)
**Time: 10 minutes**

**Get token from coordinator** (if online):
```bash
# On coordinator (<CONTROL_PLANE_IP>)
sudo cat /var/lib/rancher/k3s/server/agent-token
# Copy the output: K10abc123def456...
```

**On Jetson**:
```bash
# Download and run join script
git clone https://github.com/[repo] /tmp/fluxibri
cd /tmp/fluxibri/scripts/cluster
sudo chmod +x join_k3s_cluster.sh

# Join cluster (replace token and URL)
sudo ./join_k3s_cluster.sh https://<CONTROL_PLANE_IP>:6443 "K10abc123def456..."

# Monitor progress
sudo journalctl -xeu k3s-agent.service -f
```

**From coordinator** (verify):
```bash
# Check node status
sudo kubectl get nodes -o wide
# Should show: jetson-worker Ready after ~30 seconds
```

---

## Expected Timeline

| Phase | Duration | Blocker |
|-------|----------|---------|
| Diagnose Coordinator | 15 min | None (parallel) |
| SSH to Jetson | 5 min | Manual interaction needed |
| Install Prerequisites | 20 min | Internet speed |
| Join K3s Cluster | 10 min | Coordinator reachable |
| Install GPU Plugin | 5 min | Node joined cluster |
| Deploy GPU Workloads | 30 min | GPU plugin running |
| **Total** | **~1.5 hours** | Coordinator connectivity |

---

## Success Checklist

After following the steps above, verify:

```bash
# On coordinator
sudo kubectl get nodes
# Look for: jetson-worker   Ready

sudo kubectl describe node jetson-worker
# Look for: nvidia.com/gpu: 1

sudo kubectl get daemonset -n kube-system nvidia-device-plugin
# Look for: READY 1/1 or RUNNING 1/1
```

---

## If Something Goes Wrong

### Problem: K3s Agent Won't Start
```bash
# On Jetson
sudo journalctl -xeu k3s-agent.service -n 50

# Most common: Wrong token or unreachable API
# Solution: Clean up and retry
sudo /usr/local/bin/k3s-agent-uninstall.sh
sudo rm -rf /var/lib/rancher/k3s
# Then re-run join script with correct token
```

### Problem: GPU Not Detected
```bash
# On Jetson
nvidia-smi  # Should show GPU

# If blank, check:
sudo lspci | grep -i nvidia
nvidia-smi --list-gpus

# Try container GPU access:
docker run --rm --gpus all nvidia/cuda:12.0-runtime nvidia-smi
```

### Problem: Node Joined But GPU Resources Not Available
```bash
# Check device plugin
kubectl get daemonset -n kube-system nvidia-device-plugin
kubectl logs -n kube-system -l app=nvidia-device-plugin

# May need to manually restart plugin or reconfigure
```

---

## Next Steps After Integration

1. **Deploy ComfyUI to Jetson**
   - Manifest: `deploy/k3s/comfyui-jetson.yaml` (create)
   - Estimated time: 15 minutes

2. **Deploy llama.cpp RPC Server (GPU Inference)**
   - Manifest: `deploy/k3s/llama-box/rpc-worker-jetson.yaml` (or use StatefulSet)
   - Port: 50052 (gRPC) / 8000 (HTTP API)
   - Estimated time: 20 minutes

3. **Deploy Backend Services**
   - Deploy: api_server, redis, searxng, llama-rpc-server
   - Estimated time: 45 minutes

4. **Complete Integration Testing**
   - Test GPU workloads
   - Test Open WebUI with Jetson models
   - Estimated time: 30 minutes

---

## Files You'll Need

- **Integration Plan**: `JETSON_K3S_INTEGRATION_PLAN.md` (detailed reference)
- **Join Script**: `scripts/cluster/join_k3s_cluster.sh` (run on Jetson)
- **Node Prep**: `scripts/k3s/prepare_local_path_storage.sh` (run after join)

---

## Support

If stuck on any step:
1. Check detailed plan: `JETSON_K3S_INTEGRATION_PLAN.md`
2. Review troubleshooting section in the detailed plan
3. Verify all prerequisites in Phase 1 are met
4. Check K3s documentation: https://docs.k3s.io/

---

**Estimated Total Time**: 1.5-2 hours (with Coordinator reachable)
**Difficulty**: Moderate (some manual SSH required)
**Risk**: Low (can be reverted cleanly)

**Start with**: Diagnosing coordinator → Setting up Jetson SSH → Running quick setup above
