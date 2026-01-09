---
title: "Kubernetes Deployment Manifests"
updated: 2026-01-09
---

# Kubernetes Deployment Manifests

This directory contains Kubernetes manifests for deploying Fluxibri services.

## Structure

```text
deploy/k8s/
├── namespace.yaml           # Namespace: fluxibri-system
├── configmaps/
│   ├── backend-config.yaml  # Backend definitions
│   └── orchestrator-config.yaml
├── core/
│   ├── orchestrator.yaml    # Orchestrator StatefulSet + Service
│   ├── api-server.yaml      # API Server Deployment + Service
│   └── retriever.yaml       # Retriever Deployment + Service
├── backends/
│   ├── vllm.yaml            # vLLM StatefulSet + Service (GPU)
│   ├── ollama.yaml         # ollama Deployment + Service
│   └── ollama.yaml          # Ollama Deployment + Service
├── shared/
│   ├── redis.yaml           # Redis StatefulSet + PVC
│   └── embed-server.yaml    # Embed Server Deployment
└── ingress/
    └── api-ingress.yaml     # Ingress for external access
```

## Quick Start

### Prerequisites

- Kubernetes 1.28+
- kubectl configured
- (Optional) NVIDIA GPU nodes with device plugin

### Deploy Core Services

```bash
# Create namespace
kubectl apply -f namespace.yaml

# Deploy shared services
kubectl apply -f shared/

# Deploy core services
kubectl apply -f core/

# Deploy backends (CPU-only)
kubectl apply -f backends/ollama.yaml
kubectl apply -f backends/ollama.yaml

# Deploy backends (GPU - requires NVIDIA nodes)
kubectl apply -f backends/vllm.yaml
```

### Verify Deployment

```bash
# Check all pods running
kubectl get pods -n fluxibri-system

# Check services
kubectl get svc -n fluxibri-system

# Check logs
kubectl logs -n fluxibri-system deployment/api-server -f
```

### Expose API

```bash
# Option 1: Port-forward (dev)
kubectl port-forward -n fluxibri-system svc/api-server 8100:8100

# Option 2: Ingress (production)
kubectl apply -f ingress/api-ingress.yaml
```

## Configuration

### Backend Definitions

Edit `configmaps/backend-config.yaml` to configure backends:

```yaml
backends:
  - name: vllm_gpu
    type: vllm
    endpoint: http://vllm-service:8000
    hardware:
      gpu: nvidia
```

### Resource Limits

Default resource allocations:

- **API Server**: 512Mi RAM, 500m CPU
- **Orchestrator**: 1Gi RAM, 1 CPU
- **Retriever**: 2Gi RAM, 1 CPU
- **vLLM**: 16Gi RAM, 4 CPU, 1 GPU
- **Redis**: 2Gi RAM, 1 CPU

Adjust in individual manifests as needed.

## Scaling

### Manual Scaling

```bash
# Scale API server
kubectl scale deployment api-server -n fluxibri-system --replicas=3

# Scale ollama backend
kubectl scale deployment ollama -n fluxibri-system --replicas=2
```

### Auto-Scaling (HPA)

```bash
# Enable HPA for API server
kubectl autoscale deployment api-server -n fluxibri-system \
  --cpu-percent=70 \
  --min=2 \
  --max=10
```

## Monitoring

### Prometheus Integration

Add ServiceMonitor for Prometheus scraping:

```bash
kubectl apply -f monitoring/servicemonitor.yaml
```

### Grafana Dashboards

Import dashboards from `monitoring/dashboards/`.

## Troubleshooting

### Pods Not Starting

```bash
# Check events
kubectl get events -n fluxibri-system --sort-by='.lastTimestamp'

# Check pod logs
kubectl logs -n fluxibri-system <pod-name>

# Describe pod for resource issues
kubectl describe pod -n fluxibri-system <pod-name>
```

### GPU Issues

```bash
# Verify GPU node labels
kubectl get nodes -l nvidia.com/gpu=true

# Check NVIDIA device plugin
kubectl get pods -n kube-system -l name=nvidia-device-plugin-ds
```

### Service Communication

```bash
# Test internal DNS
kubectl run -it --rm debug --image=busybox -n fluxibri-system -- nslookup orchestrator

# Test connectivity
kubectl run -it --rm debug --image=curlimages/curl -n fluxibri-system -- \
  curl http://api-server:8100/health
```

## References

- [Fluxibri Kubernetes Architecture](../../docs/technical/architecture/Kubernetes_Architecture.md)
- [llm-d Integration Guide](../../docs/how-to/deploy/LLM_D_Integration_Guide.md)
- [Helm Chart](../helm/fluxibri/README.md)
