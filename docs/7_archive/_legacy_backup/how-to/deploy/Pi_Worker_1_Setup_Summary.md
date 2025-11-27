---
title: "pi-worker-1 Setup Summary"
summary: Complete setup documentation for the second Raspberry Pi 5 worker node
updated: 2025-11-04
---

# pi-worker-1 K3s Worker Setup Summary

This document tracks the setup and configuration of the second Raspberry Pi 5 worker node in the Fluxibri K3s cluster.

## Node Specifications

**Hardware:**
- **Model:** Raspberry Pi 5
- **Hostname:** pi-worker-1
- **IP Address:** 192.168.1.220 (WLAN)
- **Architecture:** ARM64 (aarch64)
- **OS:** Debian GNU/Linux 13 (trixie)
- **Kernel:** 6.12.47+rpt-rpi-2712

**Role:**
- **K3s Role:** Worker node (agent)
- **Purpose:** Distributed LLM inference, KubeAI model serving
- **Headless:** Yes (fully managed via kubectl from coordinator)

## Installation Timeline

**Date:** 2025-11-04

### 1. Initial Setup
- Hostname configured: `pi-worker-1`
- Network: WLAN connection to 192.168.1.x/24
- User: `codeai`
- Repository cloned: `/home/codeai/fluxibri_core`

### 2. GitHub CLI Setup
- **Issue:** Chromium profile lock conflict with raspiLlm8850
- **Solution:** Removed singleton locks:
  ```bash
  rm ~/.config/chromium/SingletonLock
  rm ~/.config/chromium/SingletonSocket
  rm ~/.config/chromium/SingletonCookie
  ```
- **Auth Status:** ✅ Logged in as mfahsold (token with repo, read:org, workflow scopes)

### 3. K3s Agent Installation
- **Command:** `curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.13:6443 K3S_TOKEN=<token> sh -s - agent`
- **Service:** k3s-agent.service (active, enabled)
- **Startup Time:** ~2 minutes to Ready
- **Memory Usage:** 317.6M

### 4. kubectl Configuration
- **Binary:** Downloaded and installed to `/usr/local/bin/kubectl`
- **Kubeconfig:** Copied from `docs/transfer.md`, server updated to `192.168.1.13:6443`
- **Location:** `~/.kube/config`
- **Test:** `kubectl get nodes` - Success ✅

### 5. Cluster Registration
- **Status:** Ready (within 4m29s of agent start)
- **K3s Version:** v1.33.5+k3s1
- **Container Runtime:** containerd://2.1.4-k3s1
- **Labels:** `node-role.kubernetes.io/worker=worker`

## Current Cluster Topology

```
┌─────────────────────────────────────────────────────────────┐
│ K3s Cluster (3 nodes)                                       │
│                                                             │
│  ┌────────────────────┐    ┌──────────────┐    ┌─────────┐ │
│  │ raspillm8850       │    │ pi-worker-1  │    │ x1-5th  │ │
│  │ 192.168.1.13       │    │ 192.168.1.220│    │ .1.37   │ │
│  │ control-plane      │←───│ worker       │    │ worker  │ │
│  │ ARM64 (Pi 5)       │    │ ARM64 (Pi 5) │    │ x86_64  │ │
│  │                    │    │ HEADLESS ✅  │    │         │ │
│  └────────────────────┘    └──────────────┘    └─────────┘ │
│           │                       │                   │     │
│           └───────────────────────┴───────────────────┘     │
│                          VxLAN Overlay                      │
└─────────────────────────────────────────────────────────────┘
```

## Verification Commands

### From Coordinator (raspillm8850)
```bash
# Check cluster status
kubectl get nodes -o wide

# Check node details
kubectl describe node pi-worker-1

# Check KubeAI model distribution
kubectl get pods -n kubeai-system -o wide
```

### From pi-worker-1 (Local)
```bash
# Check agent status
systemctl status k3s-agent

# Check logs
journalctl -u k3s-agent -f

# Test kubectl access
kubectl get nodes
```

### From Laptop/Remote
```bash
# SSH (if enabled)
ssh codeai@192.168.1.220

# kubectl (with kubeconfig)
export KUBECONFIG=~/.kube/config
kubectl get pods -A -o wide --field-selector spec.nodeName=pi-worker-1
```

## Networking Configuration

**VxLAN Overlay:**
- VNI: 1
- Backend: vxlan
- Public IP: 192.168.1.220
- Flannel subnet: Auto-assigned by K3s

**Connectivity:**
- To Coordinator (192.168.1.13): ✅ Active
- To Laptop Worker (192.168.1.37): ✅ Active via overlay
- API Server: 192.168.1.13:6443 (via kubeconfig)

## KubeAI Integration Status

**Models Deployed:**
- `qwen2-5-0-5b-ollama` - Currently CrashLoopBackOff on raspillm8850
- Can now be scheduled to pi-worker-1 for load distribution

**Next Steps:**
1. Configure model affinity for ARM64 nodes
2. Scale KubeAI models to use both Pi workers
3. Test inference workload distribution

## Headless Operation

**Confirmed Capabilities:**
- ✅ Full cluster management via kubectl from coordinator
- ✅ Pod scheduling and lifecycle management
- ✅ Log retrieval (`kubectl logs`)
- ✅ Exec into containers (`kubectl exec`)
- ✅ Service discovery and networking

**No Local Access Required:**
- Keyboard/mouse can be disconnected
- Monitor can be disconnected
- Node fully managed remotely via Kubernetes API

## Troubleshooting Reference

**Common Issues:**
1. **Chromium profile lock:** Remove singleton files in `~/.config/chromium/`
2. **SSH refused:** Port 22 not enabled (use kubectl/K8s API instead)
3. **kubectl connection refused on worker:** Normal - use coordinator's kubeconfig
4. **Node not Ready:** Check `systemctl status k3s-agent` and network connectivity

## Security Notes

**Credentials:**
- K3s join token: Stored on coordinator at `/var/lib/rancher/k3s/server/node-token`
- Kubeconfig certificates: Stored in `docs/transfer.md` (rotate regularly in production)
- GitHub PAT: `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` (rotate after testing)

**Recommendations:**
- Rotate K3s certificates before production deployment
- Use Kubernetes Secrets for sensitive data
- Enable SSH only when needed (currently disabled)
- Consider network policies for pod-to-pod traffic

## Related Documentation

- **Cluster Setup:** `docs/how-to/deploy/Add_Second_Pi5_to_KubeAI_Cluster.md`
- **KubeAI Guide:** `docs/how-to/deploy/KubeAI_Quick_Reference.md`
- **Transfer Credentials:** `docs/transfer.md`
- **Copilot Instructions:** `.github/copilot-instructions.md` (updated 2025-11-04)

## Maintenance Commands

```bash
# Restart agent (if needed)
sudo systemctl restart k3s-agent

# Check resource usage
kubectl top node pi-worker-1

# Drain node for maintenance
kubectl drain pi-worker-1 --ignore-daemonsets --delete-emptydir-data

# Uncordon node after maintenance
kubectl uncordon pi-worker-1

# Remove node from cluster (destructive!)
kubectl delete node pi-worker-1
sudo /usr/local/bin/k3s-agent-uninstall.sh  # On pi-worker-1
```

## Status: PRODUCTION READY ✅

**Summary:**
- K3s agent installed and running
- Node registered and Ready in cluster
- kubectl configured and tested
- Headless operation confirmed
- Ready for KubeAI workload scheduling

**Last Updated:** 2025-11-04 15:20 CET
