---
title: "Fluxibri Base Services Status"
summary: Current status of core Docker/Kubernetes services and next steps
updated: 2025-12-02
---

**Last Updated:** 2025-12-02

## 🎯 Recent Fixes (2025-12-02)

### ✅ Montage-AI NetworkPolicy Fix

**Problem:** Montage-AI Web-UI returned "502 Bad Gateway" despite pod running correctly.

**Root Cause:** The `default-deny-ingress` NetworkPolicy blocked all ingress traffic to the montage-ai namespace. Without an explicit policy allowing Traefik to reach the pods, the Ingress Controller couldn't forward requests.

**Solution:** Created `allow-traefik-ingress` NetworkPolicy:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-traefik-ingress
  namespace: montage-ai
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/name: montage-ai
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: kube-system
      podSelector:
        matchLabels:
          app.kubernetes.io/name: traefik
    ports:
    - protocol: TCP
      port: 5000
```

**Benefits:**

- ✅ Montage-AI now accessible at `http://montage-ai.fluxibri.lan`
- ✅ Security maintained: Only Traefik can reach the pods, not arbitrary external traffic
- ✅ Pattern established for other namespaces with NetworkPolicies

### ✅ Traefik Node Pinning (Temporary Workaround)

**Problem:** Cross-node pod communication fails in the cluster.

**Workaround:** Traefik is pinned to `codeai-fluxibriserver` where most critical services run:

```bash
kubectl patch deployment traefik -n kube-system \
  -p '{"spec":{"template":{"spec":{"nodeSelector":{"kubernetes.io/hostname":"codeai-fluxibriserver"}}}}}'
```

**Impact:** Services on `codeai-fluxibriserver` work reliably. Services on other nodes require NodePort or similar workarounds.

### ✅ Montage-AI OOM Mitigation

**Problem:** Montage-AI jobs wurden nach ~20% Fortschritt durch einen OOMKill beendet (Exit Code 137) auf `codeai-fluxibriserver`.

**Fix:**

- Memory-Limit des Pods von 8Gi → 16Gi, Request auf 4Gi angehoben
- `MAX_CONCURRENT_JOBS` auf 1 reduziert
- Clip-Enhance-Parallelisierung deaktiviert (`PARALLEL_ENHANCE=false`, `MAX_PARALLEL_JOBS=2`, `FFMPEG_THREADS=4`)

**Erwartetes Ergebnis:** Weniger Parallelität + mehr Headroom vermeiden Kernel-OOM, Jobs sollten durchlaufen. Falls weiter OOM: FFMPEG_THREADS/Parallelisierung weiter reduzieren oder Limit erhöhen.

---

## 📊 Services Overview

| Service           | Status    | URL                             | Version        | Latest  | Notes                  |
| ----------------- | --------- | ------------------------------- | -------------- | ------- | ---------------------- |
| **KubeAI**        | ✅ Running | `kubeai.fluxibri.lan/openai/v1` | v0.22.1        | v0.23.0 | Upstream image         |
| **Open WebUI**    | ✅ Running | `openwebui.fluxibri.lan`        | **0.6.40**     | 0.6.40  | ✅ Updated 2025-11-29   |
| **n8n**           | ✅ Running | `n8n.fluxibri.lan`              | :latest (auto) | 1.122.4 | Auto-updates           |
| **ComfyUI**       | ✅ Running | `comfyui.fluxibri.lan`          | v1 (custom)    | -       | Custom image           |
| **SearXNG**       | ✅ Running | `searxng.fluxibri.lan`          | :latest (auto) | -       | Auto-updates           |
| **Grafana**       | ✅ Running | `grafana.fluxibri.lan`          | 12.3.0         | 12.3.0  | ✅ Current              |
| **Prometheus**    | ✅ Running | `prometheus.fluxibri.lan`       | v3.7.3         | v3.8.0  | ⏫ Update available     |
| **Headscale**     | ✅ Running | `headscale.fluxibri.lan`        | 0.27.1         | 0.27.1  | ✅ Current              |
| **MinIO**         | ✅ Running | `minio.fluxibri.lan`            | -              | -       | Object storage         |
| **Model Manager** | ✅ Running | `models.fluxibri.lan`           | -              | -       | Model download/routing |
| **Montage-AI**    | ✅ Running | `montage-ai.fluxibri.lan`       | 0.1.1          | -       | Video editing AI       |

## ✅ Successfully Implemented Features

### Container Registry (192.168.1.16:30500)

**Benefits:**

- Local image storage eliminates external registry dependencies
- Fast image pulls across all cluster nodes
- TLS-secured with self-signed certificates
- Integrated with K3s containerd via `registries.yaml`

**Configuration:**

- Images pushed via Docker on host node
- All nodes configured with `insecure_skip_verify: true` for internal registry
- NodePort 30500 for cluster-wide access

### Montage-AI Integration

**Features:**

- AI-powered video montage with beat-synchronized editing
- Web UI accessible at `http://montage-ai.fluxibri.lan`
- Runs on AMD GPU node for hardware-accelerated video processing
- Integrated with KubeAI Ollama for Creative Director LLM

**Configuration:**

- Custom Docker image in local registry
- NetworkPolicy allows only Traefik ingress
- PVCs for input/output/music/assets storage
- Resource limits: 2-8GB RAM, 1-4 CPU

### Traefik Ingress Controller

**Benefits:**

- Automatic SSL/TLS termination
- HTTP/HTTPS routing via hostnames
- Let's Encrypt integration for certificates
- Dashboard for monitoring routes

**Configuration:**

- Currently pinned to `codeai-fluxibriserver` due to CNI issues
- LoadBalancer service with NodePorts 31601 (HTTP) and 32716 (HTTPS)

### KubeAI Model Management

**Features:**

- Unified API for multiple LLM backends (Ollama, vLLM)
- Automatic model loading and scaling
- OpenAI-compatible API at `/openai/v1`
- Model routing based on hardware capabilities

### Prometheus + Grafana Monitoring

**Benefits:**

- Full cluster observability
- Pre-built dashboards for K3s, node metrics, GPU usage
- Alert rules for resource exhaustion
- Long-term metrics storage

### Shared Model Storage (NFS)

**Configuration:**

- 500Gi PVC for AI models shared across all nodes
- Prevents duplicate model downloads
- Enables model warm-start across pods

## 🖥️ Cluster Nodes

| Node                             | Role          | Status  | Hardware            | IP            |
| -------------------------------- | ------------- | ------- | ------------------- | ------------- |
| **raspillm8850**                 | Control Plane | ✅ Ready | Pi 5 16GB           | 192.168.1.12  |
| **codeai-fluxibriserver**        | Worker        | ✅ Ready | AMD RX 7900 XTX     | 192.168.1.16  |
| **codeaijetson-desktop**         | Worker        | ✅ Ready | Jetson (NVIDIA GPU) | 192.168.1.15  |
| **pi-worker-1**                  | Worker        | ✅ Ready | Pi 5 16GB           | 192.168.1.17  |
| **matthias-thinkpad-t14s-gen-6** | Worker        | ✅ Ready | Laptop              | 192.168.1.237 |
| **codeai-worker-amd64**          | Worker        | ✅ Ready | Ubuntu x86_64       | 192.168.1.37  |

## 💾 Storage Configuration

| PVC                     | Capacity    | Purpose          | Status  |
| ----------------------- | ----------- | ---------------- | ------- |
| **shared-models-cache** | 500Gi (NFS) | Shared AI models | ✅ Bound |
| **minio-storage**       | 300Gi       | Object storage   | ✅ Bound |
| **axera-models**        | 20Gi        | NPU models       | ✅ Bound |
| **comfyui-data**        | 20Gi        | ComfyUI outputs  | ✅ Bound |
| **open-webui**          | 5Gi         | WebUI state      | ✅ Bound |
| **postgres-n8n-pvc**    | 5Gi         | n8n database     | ✅ Bound |

## 🤖 AI Models

### KubeAI Models

- `qwen3-axera-1-7b` - Axera NPU optimized

### Available Model Configurations

- `qwen2-5-1.5b-jetson.yaml` - Jetson GPU
- `qwen2-5-3b-gpu.yaml` - GPU workloads
- `qwen2-5-3b-pi5.yaml` - Raspberry Pi 5
- `qwen2-5-coder-14b-amd.yaml` - AMD GPU coding
- `raptor-mini.yaml` - Lightweight inference

## 🔧 Known Issues

### 🔴 Critical: Cross-Node CNI Communication Broken

**Symptom:** Pods on one node cannot reach pods on other nodes via Pod IPs or ClusterIPs.

**Evidence:**

- Traefik (on codeai-fluxibriserver) can reach pods on the same node ✅
- Traefik cannot reach pods on other nodes ❌
- Service ClusterIPs don't work across nodes ❌

**Root Cause:** K3s Flannel VXLAN networking is not functioning correctly. This could be caused by:

1. Firewall rules blocking UDP 8472 (VXLAN)
2. MTU mismatch between nodes
3. Flannel backend state corruption

**Workaround:** Pin all critical services (Traefik + backends) to the same node.

**TODO:** See "Future Fixes" section below.

### 🟡 Warning: DiskPressure on codeai-worker-amd64

**Status:** Node has `DiskPressure` taint preventing new pods from scheduling.

**Impact:** Cannot schedule new workloads on this node.

**Solution:** Clean up disk space or expand storage.

### 🟡 Warning: K3s Version Inconsistency

| Node                | K3s Version      | Containerd        |
| ------------------- | ---------------- | ----------------- |
| codeai-worker-amd64 | v1.33.**6**+k3s1 | 2.1.**5**-k3s1.33 |
| All other nodes     | v1.33.**5**+k3s1 | 2.1.**4**-k3s1    |

**Risk:** Version mismatch can cause subtle incompatibilities.

**TODO:** Upgrade all nodes to v1.33.6+k3s1.

### Minor Issues

1. **ImagePullBackOff** on some svclb pods - Not critical, affects only certain nodes
2. **Immich server** - CrashLoopBackOff (optional service, not core)
3. **Debug pods** - High restart counts (expected for debug workloads)

### Resolved

- ✅ n8n PostgreSQL connection - Was intermittent, now stable
- ✅ CoreDNS configuration - Fixed duplicate hosts plugin
- ✅ Montage-AI 502 Bad Gateway - Fixed with NetworkPolicy (2025-12-02)

---

## 📋 TODO: SOTA Configuration Fixes

### Priority 1: Fix Cross-Node CNI (CRITICAL)

**Issue:** Flannel VXLAN overlay network broken between nodes.

**Diagnostic Steps:**

```bash
# 1. Check Flannel pods
kubectl get pods -n kube-system -l app=flannel

# 2. Test VXLAN connectivity (UDP 8472)
# On each node:
sudo tcpdump -i any port 8472

# 3. Check flannel.1 interface
ip addr show flannel.1

# 4. Verify node-to-node ping
ping -c 3 <other_node_pod_subnet_gateway>
```

**Fix Options:**

1. **Option A: Restart k3s on all nodes**

   ```bash
   # On master:
   sudo systemctl restart k3s

   # On workers:
   sudo systemctl restart k3s-agent
   ```

2. **Option B: Switch to Wireguard backend (more reliable)**

   ```bash
   # Edit /etc/rancher/k3s/config.yaml on master:
   flannel-backend: wireguard-native
   ```

3. **Option C: Use host-gw instead of VXLAN**

   ```bash
   flannel-backend: host-gw
   ```

### Priority 2: NetworkPolicies for All Namespaces

**Issue:** Most namespaces have no NetworkPolicies, leaving them open.

**Affected Namespaces (no policies):**

- cert-manager
- default
- headscale
- immich
- kube-system
- kubeai-system
- monitoring
- registry

**Template for adding Traefik Ingress policy:**

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-traefik-ingress
  namespace: <NAMESPACE>
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: kube-system
      podSelector:
        matchLabels:
          app.kubernetes.io/name: traefik
```

### Priority 3: TLS for All Ingresses

**Issue:** 7 Ingresses missing TLS configuration:

- kubeai-system/comfyui-ingress → comfyui.fluxibri.lan
- kubeai-system/kubeai-ingress → kubeai.fluxibri.lan
- kubeai-system/minio-ingress → minio.fluxibri.lan
- kubeai-system/model-manager-ingress → models.fluxibri.lan
- kubeai-system/splash-screen → fluxibri.lan
- monitoring/kube-prometheus-stack-grafana → grafana.fluxibri.lan
- montage-ai/montage-ai-web → montage-ai.fluxibri.lan

**Fix:** Add TLS using existing wildcard certificate:

```yaml
spec:
  tls:
  - hosts:
    - <hostname>.fluxibri.lan
    secretName: fluxibri-wildcard-tls
```

### Priority 4: Resource Limits

**Issue:** Many pods have no resource limits, risking node exhaustion.

**Affected:** cert-manager, immich, most kube-system pods

**Solution:** Add LimitRange to each namespace:

```yaml
apiVersion: v1
kind: LimitRange
metadata:
  name: default-limits
spec:
  limits:
  - default:
      memory: "512Mi"
      cpu: "500m"
    defaultRequest:
      memory: "128Mi"
      cpu: "100m"
    type: Container
```

### Priority 5: Upgrade K3s to Consistent Version

**Current State:**

- 5 nodes on v1.33.5+k3s1
- 1 node on v1.33.6+k3s1

**Fix:**

```bash
# On each node (one at a time):
curl -sfL https://get.k3s.io | INSTALL_K3S_VERSION=v1.33.6+k3s1 sh -
```

---

## 📋 Next Steps

### Immediate Actions

1. **Connect nodes to Headscale mesh**

   ```bash
   # On each node, install tailscale first:
   curl -fsSL https://tailscale.com/install.sh | sh

   # Then connect to Headscale:
   sudo tailscale up --login-server http://headscale.fluxibri.lan:8080 \
     --authkey ccf74d7e755e17e0d0699ce0ede48c290225ef2ab477ee3b
   ```

2. **Deploy additional KubeAI models**

   ```bash
   kubectl apply -f deploy/k3s/kubeai/models/
   ```

3. **Verify all ingress endpoints**

   ```bash
   curl -k https://openwebui.fluxibri.lan
   curl -k https://n8n.fluxibri.lan
   curl -k https://kubeai.fluxibri.lan/v1/models
   ```

### Optimization Tasks

1. **GPU workload scheduling** - Ensure ComfyUI uses AMD GPU
2. **Model caching** - Verify shared-models-cache is mounted across pods
3. **Monitoring alerts** - Configure Prometheus alerting rules

### Future Enhancements

1. **Tailscale/Headscale integration** - Remote access via mesh VPN
2. **Immich** - Photo management (fix CrashLoopBackOff)
3. **KEDA scaling** - Auto-scale AI workloads based on queue depth

## 🚀 Quick Commands

```bash
# Check all services
kubectl get pods -A | grep -v "Running\|Completed"

# Check ingress routes
kubectl get ingress -A

# View KubeAI models
kubectl get models -n kubeai-system

# Check model manager logs
kubectl logs -n kubeai-system deployment/model-manager

# Restart a service
kubectl rollout restart deployment/<name> -n kubeai-system
```

## 📁 Directory Structure

```text
deploy/k3s/
├── apps/
│   ├── comfyui/          # Image generation
│   ├── n8n/              # Workflow automation
│   ├── open-webui/       # Chat interface
│   ├── searxng/          # Web search
│   └── shared-storage/   # Model storage config
├── core/
│   ├── monitoring/       # Prometheus/Grafana
│   ├── networking/       # Ingress, DNS
│   ├── storage/          # PVCs, storage classes
│   └── traefik/          # Ingress controller
├── kubeai/
│   ├── models/           # Model CRDs
│   └── vllm/             # vLLM configs
└── BASE_SERVICES_STATUS.md  # This file
```
