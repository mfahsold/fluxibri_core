---
title: "Fluxibri Cluster - Current State Documentation"
updated: 2026-01-13
---

# Fluxibri Cluster - Current State Documentation

Single Source of Truth for nodes, IPs, and endpoints. Other docs must link here instead of duplicating.

> **⚠️ WICHTIG:** Diese Datei ist die einzige Quelle für Cluster-IPs und Hostnames.
> Hardcode diese Werte NIEMALS in anderen Dokumenten oder Code!

**Last Updated:** 2026-01-13
**Cluster Version:** K3s v1.34.3+k3s1 (all nodes)
**Status:** 8 nodes total (all Ready), fully harmonized cluster
**Harmonization:** Complete - passwordless SSH/sudo, baseline packages, automated updates

---

## 📊 Cluster Overview

### Nodes

| Node | Role | IP | Status | SSH User | CPU | RAM | GPU | OS |
|------|------|-----|--------|----------|-----|-----|-----|-----|
| **raspillm8850** | Control Plane/Master | 192.168.1.12 | Ready | codeai | 4 | 16GB | - | Debian 13 (6.12.47) |
| **codeai-fluxibriserver** | Worker | 192.168.1.16 | Ready | codeai | 8 | 47GB | AMD RX 7900 XTX | Ubuntu 24.04 (6.14.0) |
| **codeaijetson-desktop** | Worker | 192.168.1.15 | Ready | codeaijetson | 6 | 7.4GB | NVIDIA Jetson | Ubuntu 22.04 (5.15.148) |
| **codeai-worker-amd64** | Worker | 192.168.1.37 | Ready | codeai | 4 | 15GB | - | Ubuntu 24.04 (6.14.0) |
| **codeai-esprimo-q958** | Worker | 192.168.1.157 | Ready | codeai | 8 | 31GB | - | Ubuntu 24.04 (6.14.0) |
| **codeai-thinkpad-t14s-gen-6** | Worker | 192.168.1.237 | Ready | codeai | 12 | 29GB | - | Ubuntu 25.10 (6.17.0-qcom-x1e) |
| **pi-worker-1** | Worker | 192.168.1.17 | Ready | codeai | 4 | 16GB | - | Debian 13 (6.12.47) |
| **codeai** | Worker | 192.168.1.240 | Ready | codeai | 12 | 16GB | - | Ubuntu 24.04 (6.14.0) |

### GPU Resources

- **AMD GPU:** 1x Radeon RX 7900 XTX (24GB VRAM) on `codeai-fluxibriserver`
  - Resource: `amd.com/gpu: 1`
  - Driver: AMDGPU with ROCm support
  - Device Plugin: `rocm/k8s-device-plugin:latest`

- **NVIDIA GPU:** 1x Jetson GPU on `codeaijetson-desktop`
  - Resource: `nvidia.com/gpu: 1`
  - Driver: Tegra (5.15.148)
  - Device Plugin: `nvcr.io/nvidia/k8s-device-plugin:v0.14.1`

### Networking

- **Control Plane:** 192.168.1.12:6443
- **Registry (extern):** `http://registry.registry.svc.cluster.local:5000` (HTTP-only, kein TLS seit 2026-01-13)
- **Registry (intern):** `http://10.43.173.243:5000` (ClusterIP für Pod-Pulls)
- **Load Balancer IPs:** 192.168.1.12, 192.168.1.15, 192.168.1.16, 192.168.1.17, 192.168.1.37
- **Ingress Controller:** Traefik (LoadBalancer)
- **DNS:** CoreDNS with resilient fallback configuration

### DNS Resilience

All nodes configured with fallback DNS via `/etc/rancher/k3s/resolv.conf`:

- Primary: 8.8.8.8 (Google)
- Secondary: 1.1.1.1 (Cloudflare)
- Tertiary: 192.168.1.1 (Router)

See: `deploy/k3s/core/networking/dns-resilience/`

---

## 🔧 Cluster Harmonization (2026-01-11)

### Overview
All 8 cluster nodes are fully harmonized with consistent configuration, packages, and automation.

### Authentication
- **Passwordless SSH:** Configured across all nodes using shared SSH keys
- **Passwordless Sudo:** All users have NOPASSWD sudo access for automation
- **SSH Key:** RSA 4096-bit, fingerprint: SHA256:oMQ0EqaQ2tdxWOaICieOmrVra8pU+Ze6qjMH3ZtsuE0

### Baseline Packages
All nodes have identical baseline packages installed:
- **System Tools:** curl, wget, git, jq, htop, iotop, sysstat, sysbench
- **Networking:** net-tools, iperf3
- **Stress Testing:** stress-ng
- **Docker:** Removed (K3s compatibility)

### Automation
- **Daily Updates:** Automated system package updates via CronJob
- **Health Monitoring:** Continuous cluster health checks
- **Configuration Drift:** Automatic harmonization enforcement

### Scripts
- `scripts/ops/setup-passwordless-ssh.sh` - SSH key distribution
- `scripts/ops/harmonize-cluster-packages.sh` - Package harmonization
- `scripts/ops/update-system-packages.sh` - Automated updates
- `scripts/ops/configure-passwordless-sudo.sh` - Sudo configuration

### CronJob Automation
Daily maintenance runs automatically:
```yaml
# deploy/k3s/iac/cluster-maintenance-cronjob.yaml
schedule: "0 2 * * *"  # Daily at 2 AM
jobs:
  - system-updates
  - package-harmonization
  - health-checks
```

---

## 🏗️ Infrastructure Components

### Core System Components

#### Namespaces

```text
cert-manager      - TLS certificate management
default           - Default namespace (searxng, test pods)
kube-system       - Kubernetes system components
kubeai-system     - AI/ML workloads (Exo, Open WebUI, n8n)
monitoring        - Prometheus, Grafana
```

#### Storage

- **Local Path Provisioner:** Default storage class
- **SMB Storage:** Available for shared storage
- **Jetson SSD Storage:** Local SSD on Jetson node
- **Axera Models Storage:** Dedicated storage for Axera models
- **Local SSD (codeai):** `/mnt/local-ssd1` (ext4, 1.8TB), StorageClass `local-ssd1` (no-provisioner), PV `pv-local-ssd1` (1800Gi) bound to node `codeai`

#### Monitoring Stack

- **Prometheus:** Metrics collection
- **Grafana:** Visualization and dashboards
  - URL: http://grafana.fluxibri.lan
  - Ingress: Traefik + TLS
- **Node Exporter:** Node-level metrics
- **Kube State Metrics:** Kubernetes object metrics
- **AlertManager:** Alert management

#### Certificate Management

- **Cert-Manager:** v1.x
- **Self-Signed Issuer:** For internal TLS
- Configured for automatic certificate generation

---

## 🤖 AI/ML Workloads

### Exo Inference System

**Namespace:** `kubeai-system`

#### Deployments

1. **Exo DaemonSet (`exo-node`)**
   - Purpose: Distributed inference across heterogeneous nodes
   - Status: Running

2. **Open WebUI**
   - URL: http://openwebui.fluxibri.lan
   - Status: Running (StatefulSet)
   - Storage: Persistent volume for pipelines

3. **n8n Workflow Automation**
   - URL: http://n8n.fluxibri.lan
   - Status: Running
   - Database: postgres-n8n

4. **ComfyUI**
   - Status: Partially Running (Router/Webhook operational)
   - Requires: GPU resources
   - Scale-to-zero: Configured with KEDA

5. **Depth Anything V3**
   - Status: Running
   - Purpose: Depth estimation model
   - Node: codeai-fluxibriserver

6. **SearXNG**
   - URL: http://searxng.fluxibri.lan
   - Status: Running
   - Purpose: Meta search engine

7. **Splash Screen**
   - URL: http://fluxibri.lan
   - Status: Running
   - Purpose: Dashboard/landing page

#### Models

Exo manages supported models (HF repos) and stores shards in `/models/exo`.
Axera NPU artifacts remain staged under `/models/axera`:
- `qwen3-4b-axera`

---

## 🔧 Recent Changes (2025-11-24)

### Fixed Issues

1. **CoreDNS CrashLoopBackOff**
   - **Problem:** Duplicate `hosts` plugin in CoreDNS configuration
   - **Root Cause:** `coredns-custom` ConfigMap had conflicting hosts block
   - **Solution:**
     - Merged custom hosts into main NodeHosts
     - Deleted `coredns-custom` ConfigMap
     - Restarted CoreDNS pod
   - **Status:** ✅ Resolved - CoreDNS running stable

2. **Jetson Node Offline**
   - **Problem:** Node NotReady, no network connectivity
   - **Root Cause:** Physical/network issue
   - **Solution:** Manual restart by user
   - **Status:** ✅ Resolved - Node Ready

3. **AMD GPU Not Available**
   - **Problem:** AMD RX 7900 XTX not exposed as Kubernetes resource
   - **Root Cause:**
     - No AMD GPU device plugin deployed
     - Node had wrong label (accelerator=nvidia)
   - **Solution:**
     - Deployed AMD GPU Device Plugin (`rocm/k8s-device-plugin`)
     - Added correct label: `amd.com/gpu=present`
     - Verified GPU detection with rocm-smi
   - **Status:** ✅ Resolved - GPU available as `amd.com/gpu: 1`

---

## 📝 Configuration Files

### CoreDNS Configuration

**Location:** ConfigMap `coredns` in namespace `kube-system`

```yaml
NodeHosts: |
  192.168.1.12 raspillm8850 raspiLlm8850
  192.168.1.15 codeaijetson-desktop
  192.168.1.16 codeai-fluxibriserver codeai-FluxibriServer openwebui.fluxibri.lan grafana.fluxibri.lan searxng.fluxibri.lan exo.fluxibri.lan n8n.fluxibri.lan comfyui.fluxibri.lan mcpo.fluxibri.lan fluxibri.lan
  192.168.1.17 pi-worker-1
  192.168.1.37 codeai-worker-amd64
  192.168.1.237 matthias-thinkpad-t14s-gen-6 matthias-ThinkPad-T14s-Gen-6
   192.168.1.240 codeai
```

### Node Labels

```bash
# AMD GPU Node
kubectl label node codeai-fluxibriserver amd.com/gpu=present

# NVIDIA GPU Node (Jetson)
kubectl label node codeaijetson-desktop accelerator=nvidia

# Additional labels
codeai-fluxibriserver: capability=high-perf, device=server, node.fluxibri.dev/tier=services
codeai: fluxibri.ai/gpu-enabled=false, fluxibri.ai/tier=cpu
```

---

## 🚨 Known Issues

### Active Issues

1. **n8n CrashLoopBackOff**
   - Readiness probe failing
   - Port 5678 not reachable
   - **Impact:** n8n workflow automation unavailable
   - **Priority:** Medium

2. **ComfyUI Not Starting**
   - Multiple pods in Pending/CrashLoopBackOff
   - **Possible causes:**
     - Resource constraints
     - Image pull issues
     - GPU scheduling conflicts
   - **Impact:** ComfyUI unavailable
   - **Priority:** Medium

3. **Qwen3 Axera Model CrashLoopBackOff**
   - 461+ restarts in 38h
   - Running on raspillm8850
   - **Impact:** Axera-optimized model unavailable
   - **Priority:** Low

### Ingress Issues

Some frontends return 404:
- Open WebUI ingress configuration issue
- SearXNG ingress configuration issue

**Note:** Services are running but ingress routing needs verification.

---

## 📦 Resource Allocation

### GPU Allocation

| Node | GPU Type | Total | Allocated | Available |
|------|----------|-------|-----------|-----------|
| codeai-fluxibriserver | amd.com/gpu | 1 | 0 | 1 |
| codeaijetson-desktop | nvidia.com/gpu | 1 | 0 | 1 |

### CPU/Memory (Top Consumers)

```
Node: raspillm8850 (Master)
  CPU: 62m (1%)
  Memory: 8276Mi (51%)

Node: matthias-thinkpad-t14s-gen-6
  CPU: 732m (6%)
  Memory: 10449Mi (34%)
```

---

## 🔐 Security & Secrets

- **External Secrets Operator:** Configured
- **Vault Integration:** Available (`fluxibri-vault`)
- **TLS:** Managed by cert-manager with self-signed issuer
- **RBAC:** Configured for Grafana and other services

---

## 📊 Monitoring & Observability

### Dashboards

- **Grafana:** http://grafana.fluxibri.lan
- **Prometheus:** http://prometheus.fluxibri.lan
- **AlertManager:** http://alertmanager.fluxibri.lan

### Metrics Collection

- Node-level metrics via node-exporter
- Kubernetes metrics via kube-state-metrics
- Custom VLLM metrics configured
- Ollama metrics service monitor
- AMD GPU metrics (via ROCm)

---

## 🔄 Maintenance & Operations

### Backup Strategy

Backup directory: `/home/matthias/fluxibri_core/deploy/k3s/_backups`

### Update Procedures

1. **Node Updates:** Rolling updates supported
2. **Application Updates:** Via kubectl apply or Helm
3. **K3s Updates:** Requires manual intervention

### Disaster Recovery

- Cluster state snapshot: `/tmp/cluster-snapshot.yaml`
- IaC configuration: `/home/matthias/fluxibri_core/deploy/k3s/`

---

## 🎯 Next Steps & Recommendations

See [IAC_IMPROVEMENTS.md](./IAC_IMPROVEMENTS.md) for detailed recommendations on Infrastructure as Code improvements.

---

## 📞 Quick Reference Commands

```bash
# Node status
kubectl get nodes -o wide

# GPU resources
kubectl describe node codeai-fluxibriserver | grep -A 5 "Capacity:"
kubectl describe node codeaijetson-desktop | grep -A 5 "Capacity:"

# All workloads
kubectl get pods --all-namespaces -o wide

# Ingress routes
kubectl get ingress --all-namespaces

# CoreDNS logs
kubectl logs -n kube-system -l k8s-app=kube-dns

# GPU device plugins
kubectl get pods -n kube-system | grep "gpu\|nvidia"

# Resource usage
kubectl top nodes
kubectl top pods --all-namespaces
```
