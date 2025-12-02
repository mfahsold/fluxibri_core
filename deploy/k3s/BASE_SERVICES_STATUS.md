---
title: "Fluxibri Base Services Status"
summary: Current status of core Docker/Kubernetes services and next steps
updated: 2025-11-29
---

**Last Updated:** 2025-11-29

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

### Minor Issues

1. **ImagePullBackOff** on some svclb pods - Not critical, affects only certain nodes
2. **Immich server** - CrashLoopBackOff (optional service, not core)
3. **Debug pods** - High restart counts (expected for debug workloads)

### Resolved

- ✅ n8n PostgreSQL connection - Was intermittent, now stable
- ✅ CoreDNS configuration - Fixed duplicate hosts plugin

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
