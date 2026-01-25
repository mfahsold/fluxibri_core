---
title: "Kubernetes Deployment Manifests"
updated: 2026-01-23
---

## Kubernetes Deployment Manifests (Legacy)

This directory contains legacy manifests for generic Kubernetes clusters.
The canonical deployment path is now [deploy/k3s/](../k3s/) with the
llama.cpp inference stack in [deploy/k3s/llama-box/](../k3s/llama-box/).

## Structure

```text
deploy/k8s/
├── namespace.yaml           # Namespace: fluxibri-system
└── configmaps/
  ├── backend-config.yaml  # Backend definitions
  └── orchestrator-config.yaml
```

## Quick Start

### Prerequisites

- Kubernetes 1.28+
- kubectl configured
- (Optional) NVIDIA GPU nodes with device plugin

### Deploy Core Namespace + ConfigMaps

```bash
# Create namespace
kubectl apply -f namespace.yaml

# Deploy configmaps
kubectl apply -f configmaps/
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

### Configuration

Backend definitions are stored in `configmaps/backend-config.yaml` and are
consumed by the orchestrator. For llama.cpp RPC deployments, follow the
canonical guide in [deploy/k3s/llama-box/](../k3s/llama-box/).

### Resource Limits

Default resource allocations are defined in the K3s manifests and global config.

## Scaling

### Manual Scaling

```bash
# Scale API server
kubectl scale deployment api-server -n fluxibri-system --replicas=3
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

- [LLM Inference Stack Guide](../../docs/3_reference/LLM_Inference_Stack_Guide.md)
- [Fluxibri Architecture](../../ARCHITECTURE.md)
