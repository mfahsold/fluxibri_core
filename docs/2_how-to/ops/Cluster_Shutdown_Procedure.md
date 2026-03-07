---
title: "Cluster Shutdown Procedure"
summary: "Safe graceful shutdown of K3s cluster nodes"
updated: 2026-01-09
---

# Cluster Shutdown Procedure

**How to safely power down the cluster without data loss.**

## ⚠️ Before You Start

- ✅ All workloads are stateless or have backups
- ✅ PersistentVolumes use `Retain` policy (not `Delete`)
- ✅ No active deployments in progress
- ✅ Maintenance window communicated

## 📋 Shutdown Order

### 1. Drain Worker Nodes (Graceful)

```bash
# Drain each worker node (evicts pods gracefully)
kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data

# Verify no user pods remaining
kubectl get pods -A --field-selector spec.nodeName=<node-name>
```

**Repeat for all 6 worker nodes:** <NFS_SERVER_IP>, <IP>, <WORKER_AMD64_IP>, <JETSON_IP>7, <WORKER_T14S_IP>, <JETSON_IP>

### 2. Stop K3s Agent (Workers)

```bash
# SSH to each worker
ssh <user>@<worker-ip>
sudo systemctl stop k3s-agent
```

### 3. Stop K3s Server (Control Plane)

```bash
# SSH to control plane
ssh <user>@<CONTROL_PLANE_IP>
sudo systemctl stop k3s

# Verify stopped
sudo systemctl status k3s
```

### 4. Power Down Nodes

```bash
# Workers
ssh <user>@<worker-ip> "sudo poweroff"

# Control plane (last)
ssh <user>@<CONTROL_PLANE_IP> "sudo poweroff"
```

## 🔄 Startup Order

### 1. Power On Control Plane First

```bash
# Wait for K3s to start (2-3 minutes)
ssh <user>@<CONTROL_PLANE_IP>
sudo systemctl status k3s

# Verify etcd ready
sudo k3s kubectl get nodes
```

### 2. Power On Workers

```bash
# Start all workers
# K3s agent will auto-connect to control plane

# Verify nodes rejoining
kubectl get nodes --watch
```

### 3. Uncordon Nodes

```bash
# Re-enable scheduling on each node
kubectl uncordon <node-name>

# Verify all nodes Ready
kubectl get nodes
```

### 4. Verify Pod Recovery

```bash
# Check all pods running
kubectl get pods -A

# Check DaemonSets deployed
kubectl get ds -A

# Test service endpoints
kubectl get endpoints -A
```

## 🚨 Emergency Shutdown (Unplanned Power Loss)

If cluster loses power ungracefully:

1. **Power on control plane first**
2. **Wait 5 minutes** for etcd quorum
3. **Check etcd health:**
   ```bash
   sudo k3s kubectl get nodes
   sudo journalctl -u k3s -f
   ```
4. **If etcd corrupted, restore from backup** (see Cluster_Backup_Procedure.md)
5. **Power on workers after etcd verified healthy**

## 🔗 See Also

- [Cluster Backup Procedure](Cluster_Backup_Procedure.md) - Regular backups
- [Cluster Power Cycle Runbook](Cluster_Power_Cycle_Runbook.md) - Troubleshooting power issues
- [Health Check Guide](HEALTH_CHECK_GUIDE.md) - Post-startup validation
