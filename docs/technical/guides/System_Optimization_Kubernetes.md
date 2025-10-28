---
title: "System Optimization for Kubernetes Cluster"
summary: Swap increase and memory tuning for stable kind cluster deployment with llm-d
updated: 2025-10-28
---

# System Optimization for Kubernetes Cluster

**Date**: October 28, 2025  
**Issue**: System instability during first kind cluster deployment attempt  
**Solution**: Increase swap space from 4GB to 16GB

---

## 🚨 Problem Analysis

**Symptoms**:
- System instability during Kubernetes cluster startup
- High memory pressure (only 3.8GB RAM available, 1.8GB swap used)
- Docker containers competing for limited memory

**Root Cause**:
- 15GB RAM system running multiple Docker containers
- Original 4GB swap insufficient for Kubernetes workload
- kind cluster + llm-d + vLLM + Open WebUI = high memory demand

---

## ✅ Solution Applied

**Swap Increase**: 4GB → 16GB (1× RAM size, standard for servers)

**Steps Taken**:
1. Created swap increase script (`scripts/increase_swap.sh`)
2. Executed with root privileges: `sudo bash scripts/increase_swap.sh 16`
3. Restarted Docker daemon: `sudo systemctl restart docker`
4. Reloaded systemd: `sudo systemctl daemon-reload`

**New System Status**:
```
Memory:  15GB total, 12GB used, 3.2GB available
Swap:    16GB total, 0GB used (fresh allocation)
Disk:    82GB free (sufficient for workload)
```

---

## 🔧 Optimizations Applied

**1. Swap Size**: 16GB (4× increase)
- **Before**: 4GB swap (45% utilized under pressure)
- **After**: 16GB swap (0% utilized, plenty of headroom)

**2. Swappiness Tuning**: 60 → 10
- **Before**: `vm.swappiness=60` (aggressive swap usage)
- **After**: `vm.swappiness=10` (prefer RAM, use swap only when needed)
- **Persistence**: Added to `/etc/sysctl.conf` for reboot survival

**3. Swap File Location**: `/swap.img` → `/swapfile`
- Standard Linux swap location for better compatibility
- Persistent across reboots (added to `/etc/fstab`)

---

## 📊 Expected Impact

**Memory Headroom**:
- **Before**: 3.8GB available (critical pressure)
- **After**: 3.2GB RAM + 16GB swap = 19.2GB total headroom

**Kubernetes Cluster Stability**:
- kind control plane: ~2GB RAM
- llm-d vLLM pods (3 tiers): ~4-8GB RAM (depends on model size)
- Open WebUI: ~500MB RAM
- Orchestrator + API: ~500MB RAM
- **Total estimated**: 7-11GB RAM + swap for buffers

**Safety Margin**: 16GB swap provides **2× headroom** for peak workloads

---

## 🚀 Next Steps (kind Cluster Deployment)

**Validation Checklist**:
- [ ] Verify swap persists after reboot: `swapon --show`
- [ ] Monitor memory during kind cluster deployment: `watch -n 1 free -h`
- [ ] Check Docker memory limits: `docker stats`
- [ ] Validate no OOM kills: `dmesg | grep -i oom`

**Deployment Command** (when ready):
```bash
# Start kind cluster with llm-d (Phase 3 Task 8)
cd deploy/k8s
kubectl apply -f envoy-gateway/
kubectl apply -f llm-d/
kubectl apply -f fluxibri/

# Monitor pods
watch kubectl get pods -A
```

**Monitoring During Deployment**:
```bash
# Terminal 1: Memory usage
watch -n 1 free -h

# Terminal 2: Swap usage
watch -n 1 swapon --show

# Terminal 3: Docker stats
docker stats

# Terminal 4: System logs
sudo dmesg -w | grep -E 'oom|memory|swap'
```

---

## 🔍 Troubleshooting

**If system still becomes unstable**:

1. **Reduce kind cluster resources**:
   ```bash
   # Edit kind config to limit resources
   kind: Cluster
   apiVersion: kind.x-k8s.io/v1alpha4
   nodes:
   - role: control-plane
     kubeadmConfigPatches:
     - |
       kind: ClusterConfiguration
       controllerManager:
         extraArgs:
           "node-monitor-grace-period": "40s"
   ```

2. **Limit Docker container memory**:
   ```yaml
   # In docker-compose.yml
   services:
     orchestrator:
       mem_limit: 512m
       memswap_limit: 1g
   ```

3. **Stop non-essential services**:
   ```bash
   # Stop local Ollama/LocalAI if running
   docker compose -f deploy/compose/docker-compose.yml stop ollama localai
   ```

4. **Increase swap further** (if 82GB disk space available):
   ```bash
   sudo bash scripts/increase_swap.sh 32  # 32GB swap (2× RAM)
   ```

---

## 📋 Script Reference

**Location**: `scripts/increase_swap.sh`

**Usage**:
```bash
# Default: 16GB swap
sudo bash scripts/increase_swap.sh

# Custom size: 32GB swap
sudo bash scripts/increase_swap.sh 32

# Check current swap
swapon --show
free -h
```

**Features**:
- ✅ Safely turns off existing swap before creating new
- ✅ Updates `/etc/fstab` for persistence across reboots
- ✅ Tunes `vm.swappiness` to 10 (prefer RAM)
- ✅ Validates available disk space before creating swap file
- ✅ Uses `dd` for compatibility with all filesystems

---

## 🎯 Success Criteria

**Swap Increase Successful If**:
- ✅ `swapon --show` shows 16GB swap file at `/swapfile`
- ✅ `free -h` shows 16GB total swap
- ✅ `cat /etc/fstab` contains `/swapfile none swap sw 0 0`
- ✅ `sysctl vm.swappiness` returns `vm.swappiness = 10`
- ✅ Docker daemon restarted without errors

**kind Cluster Deployment Ready If**:
- ✅ Memory available: >3GB RAM free
- ✅ Swap available: >15GB swap free
- ✅ No OOM kills in recent logs: `dmesg | grep -i oom` returns empty
- ✅ Docker stats show healthy containers (no memory thrashing)

---

**Last Updated**: 2025-10-28  
**Applied By**: AI Assistant  
**Validated By**: System status checks (free -h, swapon --show)
