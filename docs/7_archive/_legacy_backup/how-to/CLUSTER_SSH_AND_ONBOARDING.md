# Fluxibri Cluster SSH Setup & Onboarding Guide

## Cluster Overview

### Architecture
- **Control Plane**: raspillm8850 (192.168.1.13)
- **Worker Nodes**:
  - codeai-fluxibriserver (192.168.1.215)
  - codeai-services-laptop (192.168.1.37) - ThinkPad X1 Carbon
  - codeai-services-pi (192.168.1.220) - Raspberry Pi 5
  - codeaijetson-desktop (192.168.1.155) - Jetson GPU worker

### Current Services
- **Frontend**: fluxibri.lan (splash screen)
- **AI/ML Services**:
  - Open WebUI: openwebui.fluxibri.lan
  - ComfyUI: comfyui.fluxibri.lan
  - Depth Anything V3: depth-anything.fluxibri.lan
  - KubeAI: kubeai.fluxibri.lan
- **Automation**: n8n.fluxibri.lan
- **Monitoring**:
  - Grafana: grafana.fluxibri.lan
  - Prometheus: prometheus.fluxibri.lan
  - Alertmanager: alertmanager.fluxibri.lan

---

## SSH Configuration

### Quick Access
Your SSH config is located at `~/.ssh/config` and provides easy aliases:

```bash
# Access control plane
ssh control-plane
# or
ssh master

# Access workers
ssh jetson          # GPU worker
ssh fluxibri-server # Worker 1
ssh services-pi     # Raspberry Pi 5
```

### SSH Config Features
- **Connection multiplexing**: Reuses existing connections for speed
- **Keep-alive**: Prevents disconnections
- **ForwardAgent**: Allows key forwarding through jump hosts

### Troubleshooting SSH Issues

#### Can't connect to a host?
```bash
# 1. Check if host is reachable
ping 192.168.1.13

# 2. Check SSH service on remote host (from another working connection)
ssh control-plane "systemctl status sshd"

# 3. Clear known_hosts if key changed
ssh-keygen -R 192.168.1.13

# 4. Test connection with verbose output
ssh -v control-plane
```

#### Connection hangs or times out?
```bash
# Kill hung SSH multiplexed connection
ssh -O exit control-plane

# Remove socket file if it's stuck
rm ~/.ssh/sockets/*
```

---

## Kubectl Access

### Local Setup (Already Configured)
Your laptop is now configured to run kubectl commands directly:

```bash
# These commands work from your laptop now
kubectl get nodes
kubectl get pods -A
kubectl logs -n kubeai-system <pod-name>
```

### Update kubectl config if needed
```bash
# Copy fresh config from control plane
scp control-plane:/etc/rancher/k3s/k3s.yaml ~/.kube/config

# Update server address to use control plane IP
sed -i 's/127.0.0.1/192.168.1.13/g' ~/.kube/config
```

---

## Onboarding New Nodes to the Cluster

### Prerequisites
- Node must be on the same network (192.168.1.x)
- SSH access configured
- K3s compatible OS (Ubuntu, Debian, etc.)

### Step 1: Get Node Token
```bash
# On control plane
ssh control-plane "sudo cat /var/lib/rancher/k3s/server/node-token"
# Save this token - you'll need it
```

### Step 2: Install K3s on New Node
```bash
# SSH to the new node
ssh <new-node-ip>

# Install K3s agent (replace TOKEN with actual token from Step 1)
curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.13:6443 \
  K3S_TOKEN=<TOKEN> \
  sh -s - agent

# Verify installation
sudo systemctl status k3s-agent
```

### Step 3: Verify Node Joined
```bash
# From your laptop or control plane
kubectl get nodes

# Should show new node in Ready state (may take 1-2 minutes)
```

### Step 4: Label Node (Optional)
```bash
# Add role labels for scheduling
kubectl label node <node-name> node-role.kubernetes.io/worker=worker

# Add custom labels for GPU, storage, etc.
kubectl label node <node-name> gpu=nvidia  # For GPU nodes
kubectl label node <node-name> storage=fast  # For SSD nodes
```

### Step 5: Add to SSH Config
Edit `~/.ssh/config` and add:
```
Host <friendly-name>
    HostName <node-ip>
    User codeai
    ForwardAgent yes
    ServerAliveInterval 60
    ServerAliveCountMax 3
```

---

## Common Operations

### Check Cluster Health
```bash
# Node status
kubectl get nodes

# All pods across namespaces
kubectl get pods -A

# Services and ingresses
kubectl get svc,ingress -A

# Resource usage
kubectl top nodes
kubectl top pods -A
```

### Access Service Logs
```bash
# Recent logs
kubectl logs -n kubeai-system <pod-name>

# Follow logs in real-time
kubectl logs -n kubeai-system <pod-name> -f

# Previous container logs (if pod crashed)
kubectl logs -n kubeai-system <pod-name> --previous
```

### Restart a Service
```bash
# Restart deployment (creates new pods)
kubectl rollout restart deployment/<name> -n <namespace>

# Example: Restart Grafana
kubectl rollout restart deployment/monitoring-grafana -n monitoring
```

### Access Service Directly (Port Forward)
```bash
# Forward local port to service
kubectl port-forward -n kubeai-system svc/grafana 3000:80

# Access at http://localhost:3000
```

---

## Troubleshooting

### Pod is Pending
```bash
# Check events
kubectl describe pod <pod-name> -n <namespace>

# Common causes:
# - No node has required resources
# - Node selector doesn't match any node
# - PVC not bound
```

### Pod is CrashLooping
```bash
# Check logs
kubectl logs <pod-name> -n <namespace>
kubectl logs <pod-name> -n <namespace> --previous

# Check resource limits
kubectl describe pod <pod-name> -n <namespace>
```

### Can't Access Ingress
```bash
# Verify ingress exists
kubectl get ingress -n <namespace>

# Check ingress controller
kubectl get pods -n ingress-nginx

# Test DNS resolution
nslookup grafana.fluxibri.lan

# Check if port 80/443 are accessible
curl -v http://grafana.fluxibri.lan
```

### Node is NotReady
```bash
# Check node details
kubectl describe node <node-name>

# SSH to node and check k3s
ssh <node> "sudo systemctl status k3s-agent"

# Check logs
ssh <node> "sudo journalctl -u k3s-agent -f"
```

---

## Security Best Practices

### SSH Key Management
```bash
# Generate SSH key if you don't have one
ssh-keygen -t ed25519 -C "fluxibri-cluster"

# Copy key to all nodes
ssh-copy-id control-plane
ssh-copy-id jetson
# ... etc for all nodes

# Disable password authentication (after keys work!)
# Edit /etc/ssh/sshd_config on each node:
# PasswordAuthentication no
```

### Kubectl Access Control
```bash
# Don't share your ~/.kube/config file
# Create service accounts for applications
kubectl create serviceaccount <name> -n <namespace>

# Grant specific permissions only
kubectl create rolebinding <name> --serviceaccount=<namespace>:<sa-name> --role=<role>
```

---

## Quick Reference

### Service URLs
| Service | URL | Status |
|---------|-----|--------|
| Frontend | http://fluxibri.lan | ✅ Running |
| Open WebUI | http://openwebui.fluxibri.lan | ✅ Running |
| ComfyUI | http://comfyui.fluxibri.lan | ✅ Running |
| Depth Anything V3 | http://depth-anything.fluxibri.lan | ✅ Running |
| n8n | http://n8n.fluxibri.lan | ✅ Running |
| Grafana | http://grafana.fluxibri.lan | ✅ Running |
| Prometheus | http://prometheus.fluxibri.lan | ✅ Running |

### Node IPs
| Node | IP | Role |
|------|-----|------|
| raspillm8850 | 192.168.1.13 | Control Plane |
| codeai-fluxibriserver | 192.168.1.215 | Worker |
| codeai-services-laptop | 192.168.1.37 | Worker |
| codeai-services-pi | 192.168.1.220 | Worker |
| codeaijetson-desktop | 192.168.1.155 | GPU Worker |

### Useful Commands
```bash
# Quick cluster overview
kubectl get nodes,pods -A

# Watch pod status
kubectl get pods -A -w

# Get all resources in namespace
kubectl get all -n kubeai-system

# Check certificate expiry
kubectl get certificates -A

# Force delete stuck pod
kubectl delete pod <name> -n <namespace> --force --grace-period=0

# Drain node for maintenance
kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data

# Mark node schedulable again
kubectl uncordon <node-name>
```

---

## Maintenance Schedule

### Regular Tasks
- **Daily**: Check `kubectl get pods -A` for any issues
- **Weekly**: Review `kubectl top nodes` for resource usage
- **Monthly**: Update K3s: `curl -sfL https://get.k3s.io | sh -`
- **Quarterly**: Review and rotate credentials

---

## Getting Help

### Logs
- K3s server logs: `sudo journalctl -u k3s -f` (on control plane)
- K3s agent logs: `sudo journalctl -u k3s-agent -f` (on workers)
- Pod logs: `kubectl logs <pod> -n <namespace>`

### Metrics
- Grafana: http://grafana.fluxibri.lan
- Prometheus: http://prometheus.fluxibri.lan

### Documentation
- K3s docs: https://docs.k3s.io
- Kubernetes docs: https://kubernetes.io/docs
- This repo: /home/codeai/fluxibri_core/docs/
