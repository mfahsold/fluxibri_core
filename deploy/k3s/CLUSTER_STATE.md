# Cluster State

This file documents your cluster configuration. Update it with your actual node information.

## Quick Status Check

```bash
kubectl get nodes -o wide
kubectl top nodes
```

## Node Template

| Role | Hostname | IP | Architecture | GPU | Status |
|------|----------|----|--------------| --- |--------|
| Control Plane | your-control-plane | 192.168.x.x | arm64/amd64 | - | Ready |
| Worker | your-worker-1 | 192.168.x.x | amd64 | NVIDIA/AMD | Ready |
| Worker | your-worker-2 | 192.168.x.x | arm64 | - | Ready |

## Configuration

See `config-global.yaml.example` for cluster configuration template.

## Health Checks

```bash
# Check all nodes
make cluster-doctor

# Check specific services
kubectl get pods -A | grep -v Running
```
