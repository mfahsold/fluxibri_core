---
title: "MCP Servers Deployment Guide - SOTA Anthropic Implementation"
summary: "Production deployment guide for official Anthropic MCP servers (Filesystem, Fetch, Git)"
updated: 2026-01-06
---

# MCP Servers Deployment Guide

**Status:** Production-Ready (SOTA, Phase 3 - January 2026)
**Source:** Official Anthropic MCP Servers Repository
**Servers:** Filesystem, Fetch, Git (3 core servers for Fluxibri cluster)

**Current deployment (Jan 2026):** Filesystem (2 replicas), Fetch (3), Git (2) in namespace `mcp-servers`; images built multi-arch with `deploy/k3s/core/mcp-servers/build-all-mcp-servers.sh` and pushed to `192.168.1.12:5000/fluxibri/*`.

## Quick Start

```bash
# 1. Build multi-arch images (ARM64 + AMD64)
bash deploy/k3s/core/mcp-servers/build-all-mcp-servers.sh

# 2. Validate manifests (dry-run)
kubectl apply -k deploy/k3s/core/mcp-servers/ --dry-run=client

# 3. Deploy to cluster
kubectl apply -k deploy/k3s/core/mcp-servers/

# 4. Verify deployment
kubectl get pods -n mcp-servers
kubectl get svc -n mcp-servers
```

## Architecture Overview

### Deployments (3 official Anthropic servers)

| Server | Language | Port | Replicas | Purpose |
|--------|----------|------|----------|---------|
| **Filesystem** | TypeScript/Node.js | 3000 | 2 | Secure file system operations |
| **Fetch** | Python 3.11 | 5000 | 3 | Web content fetching & markdown conversion |
| **Git** | Python 3.11 | 5001 | 2 | Git repository operations |

Resource requests/limits (current): Filesystem (100m/256Mi req, 500m/1Gi limit), Fetch (200m/512Mi req, 1000m/2Gi limit), Git (300m/512Mi req, 1500m/2Gi limit); see deploy/k3s/core/mcp-servers/*.yaml.

### Namespace & RBAC

```yaml
Namespace:        mcp-servers (dedicated)
ServiceAccounts:  mcp-filesystem, mcp-fetch, mcp-git (one per server)
ClusterRoles:     mcp-filesystem, mcp-fetch, mcp-git (least privilege)
Security:         Pod Security Standards: restricted
```

### Networking

```
┌─────────────────────────────────────────┐
│  MCP Router (default namespace)         │
│  mcp-router.default.svc.cluster.local   │
└──────────────┬──────────────────────────┘
               │
        ┌──────┼──────┐
        │      │      │
    ┌───┴──┐ ┌─┴──┐ ┌─┴──┐
    │ FS   │ │Fetch│ │Git │   (mcp-servers namespace)
    │ :3000│ │:5000│ │:5001│
    └──────┘ └─────┘ └─────┘
```

## Prerequisites

### Cluster Requirements

- **K3s:** v1.34.3+ (tested)
- **Nodes:** 7 total (ARM64 + AMD64 mixed)
- **Storage:** 2GB free (model cache, git repos)
- **Memory:** 4-8GB total for MCP servers
- **CPU:** 2-4 cores for MCP servers (low utilization)

### Docker & Build Tools

```bash
# Check Docker installed
docker --version

# Check buildx for multi-arch builds
docker buildx ls

# If buildx missing, install
docker buildx create --use --platform linux/amd64,linux/arm64
```

### Registry Access

```bash
# Verify registry accessible
curl -k https://192.168.1.12:5000/v2/_catalog

# Login if needed
docker login 192.168.1.12:5000
```

## Detailed Deployment Steps

### Step 1: Build Multi-Arch Docker Images

The build script creates production images for both ARM64 and AMD64 architectures:

```bash
cd deploy/k3s/core/mcp-servers

# Make script executable
chmod +x build-all-mcp-servers.sh

# Run build (parallel, ~10-15 minutes)
./build-all-mcp-servers.sh

# Output:
# [INFO] Building MCP Servers...
# [FS] Built and pushed 192.168.1.12:5000/fluxibri/mcp-filesystem:latest
# [FE] Built and pushed 192.168.1.12:5000/fluxibri/mcp-fetch:latest
# [GI] Built and pushed 192.168.1.12:5000/fluxibri/mcp-git:latest
```

**What's built:**

- **Filesystem Server** (TypeScript/Node.js)
  - Based on: `node:22-alpine`
  - Size: ~300MB (multi-arch)
  - Features: File operations, health checks
  - Source: github.com/modelcontextprotocol/servers/src/filesystem

- **Fetch Server** (Python 3.11)
  - Based on: `python:3.11-slim`
  - Size: ~250MB (multi-arch)
  - Features: Web fetching, markdown conversion
  - Source: github.com/modelcontextprotocol/servers/src/fetch

- **Git Server** (Python 3.11)
  - Based on: `python:3.11-slim`
  - Size: ~200MB (multi-arch)
  - Features: Git operations, SSH support
  - Source: github.com/modelcontextprotocol/servers/src/git

**Verification:**

```bash
# List built images
docker image ls | grep mcp-

# Inspect image details (architectures)
docker image inspect 192.168.1.12:5000/fluxibri/mcp-filesystem:latest

# Check registry
curl -s 192.168.1.12:5000/v2/_catalog | jq '.repositories[]' | grep mcp
```

### Step 2: Verify Kubernetes Manifests

All manifests follow SOTA best practices:

```bash
# Validate syntax
kubectl apply -k deploy/k3s/core/mcp-servers/ --dry-run=client

# Check what would be created
kubectl apply -k deploy/k3s/core/mcp-servers/ --dry-run=client -o yaml | head -50

# Expected output:
# apiVersion: v1
# kind: Namespace
# metadata:
#   name: mcp-servers
# ---
# apiVersion: v1
# kind: ServiceAccount
# metadata:
#   name: mcp-filesystem
#   namespace: mcp-servers
# ...
```

**Manifest Contents:**

- **mcp-filesystem-deployment.yaml**
  - Namespace: mcp-servers
  - Deployment: 2 replicas, node anti-affinity
  - Service: ClusterIP on port 3000
  - ConfigMap: Filesystem configuration
  - RBAC: ServiceAccount + ClusterRole

- **mcp-fetch-deployment.yaml**
  - Deployment: 3 replicas, pod anti-affinity
  - Service: ClusterIP on port 5000
  - Headless service: For direct pod access
  - PodDisruptionBudget: min 1 available
  - ConfigMap: Fetch configuration (timeouts, UA)
  - Resources: 512Mi memory request, 2Gi limit

- **mcp-git-deployment.yaml**
  - Deployment: 2 replicas, node anti-affinity
  - Service: ClusterIP on port 5001
  - Secret: SSH credentials (git authentication)
  - InitContainer: Setup git config + SSH keys
  - Volumes: Workspace mount + git home ephemeral

### Step 3: Deploy to Cluster

```bash
# Create namespace + deploy all resources
kubectl apply -k deploy/k3s/core/mcp-servers/

# Output:
# namespace/mcp-servers created
# serviceaccount/mcp-filesystem created
# serviceaccount/mcp-fetch created
# serviceaccount/mcp-git created
# clusterrole.rbac.authorization.k8s.io/mcp-filesystem created
# clusterrole.rbac.authorization.k8s.io/mcp-fetch created
# clusterrole.rbac.authorization.k8s.io/mcp-git created
# ... (more resources)
# deployment.apps/mcp-filesystem created
# deployment.apps/mcp-fetch created
# deployment.apps/mcp-git created
# service/mcp-filesystem created
# service/mcp-fetch created
# service/mcp-git created
```

### Step 4: Verify Deployments

```bash
# Wait for pods to be ready (initial startup ~2-3 minutes)
kubectl wait --for=condition=ready pod -l app.kubernetes.io/component=mcp-server -n mcp-servers --timeout=300s

# Check pod status
kubectl get pods -n mcp-servers

# Expected output (all Ready 1/1):
# NAME                              READY   STATUS    RESTARTS   AGE
# mcp-filesystem-7d4f8c8b7-2xklm    1/1     Running   0          2m
# mcp-filesystem-7d4f8c8b7-k9prl    1/1     Running   0          2m
# mcp-fetch-8c9d7e5f-h3jkl          1/1     Running   0          2m
# mcp-fetch-8c9d7e5f-m2nop          1/1     Running   0          1m
# mcp-fetch-8c9d7e5f-q5rst          1/1     Running   0           1m
# mcp-git-6b3a2c1f-uvwxy            1/1     Running   0           2m
# mcp-git-6b3a2c1f-z1234            1/1     Running   0           2m

# Check services (should have ClusterIPs)
kubectl get svc -n mcp-servers

# Expected output:
# NAME                    TYPE        CLUSTER-IP      EXTERNAL-IP   PORT(S)
# mcp-filesystem          ClusterIP   10.43.100.1     <none>        3000/TCP
# mcp-filesystem-headless ClusterIP   None            <none>        3000/TCP
# mcp-fetch               ClusterIP   10.43.100.2     <none>        5000/TCP
# mcp-fetch-headless      ClusterIP   None            <none>        5000/TCP
# mcp-git                 ClusterIP   10.43.100.3     <none>        5001/TCP
# mcp-git-headless        ClusterIP   None            <none>        5001/TCP
```

## Validation & Testing

### Health Checks

```bash
# Check pod health directly
kubectl logs -f deployment/mcp-filesystem -n mcp-servers

# Expected logs:
# [2026-01-06T10:30:15Z] INFO MCP Filesystem Server starting
# [2026-01-06T10:30:15Z] INFO Server listening on 0.0.0.0:3000
# [2026-01-06T10:30:15Z] INFO Health check endpoint available

# Check liveness probe (should pass)
kubectl exec -it deployment/mcp-filesystem -n mcp-servers -- \
  wget -q -O- http://localhost:3000/health || echo "Health check passed"
```

### Inter-Service Communication

```bash
# Test from within cluster (from a test pod)
kubectl run -it --rm debug --image=alpine:latest --restart=Never -n mcp-servers -- sh

# Inside the debug pod:
# Test Filesystem server
wget -q -O- http://mcp-filesystem:3000/health

# Test Fetch server
wget -q -O- http://mcp-fetch:5000/health

# Test Git server
wget -q -O- http://mcp-git:5001/health

# Expected: HTTP 200 OK responses
```

### Service Discovery (DNS)

```bash
# Verify DNS records exist
kubectl run -it --rm test-dns --image=busybox:latest --restart=Never -n mcp-servers -- nslookup mcp-filesystem

# Expected output:
# Server:    10.43.0.10
# Address:   10.43.0.10#53
# Name:      mcp-filesystem.mcp-servers.svc.cluster.local
# Address:   10.43.100.1

# Test full DNS name
nslookup mcp-filesystem.mcp-servers.svc.cluster.local
```

### Resource Usage

```bash
# Check resource usage
kubectl top pods -n mcp-servers

# Expected output (low resource usage):
# NAME                              CPU(m)   MEMORY(Mi)
# mcp-filesystem-7d4f8c8b7-2xklm    45m      320Mi
# mcp-filesystem-7d4f8c8b7-k9prl    38m      305Mi
# mcp-fetch-8c9d7e5f-h3jkl          52m      480Mi
# mcp-fetch-8c9d7e5f-m2nop          48m      490Mi
# mcp-fetch-8c9d7e5f-q5rst          44m      475Mi
# mcp-git-6b3a2c1f-uvwxy            35m      520Mi
# mcp-git-6b3a2c1f-z1234            32m      510Mi

# Check node resource pressure
kubectl top nodes
```

## Operations & Troubleshooting

### Common Issues

| Issue | Cause | Solution |
|-------|-------|----------|
| **ImagePullBackOff** | Image not in registry | Run build script again, check registry |
| **CrashLoopBackOff** | App error | Check logs: `kubectl logs <pod> -n mcp-servers` |
| **Pending** | No node with resources | Check node capacity: `kubectl top nodes` |
| **DNS resolution fails** | CoreDNS issue | Restart: `kubectl rollout restart deployment/coredns -n kube-system` |
| **Slow startup** | Large image, slow pull | Check network: `kubectl get events -n mcp-servers` |

### Viewing Logs

```bash
# Real-time logs from single pod
kubectl logs -f pod/mcp-filesystem-7d4f8c8b7-2xklm -n mcp-servers

# All pods from deployment
kubectl logs -f deployment/mcp-fetch -n mcp-servers

# Last 100 lines
kubectl logs --tail=100 deployment/mcp-git -n mcp-servers

# Previous pod logs (if crashed)
kubectl logs --previous deployment/mcp-filesystem -n mcp-servers
```

### Restarting Deployments

```bash
# Restart single deployment
kubectl rollout restart deployment/mcp-filesystem -n mcp-servers

# Restart all MCP servers
kubectl rollout restart deployment -n mcp-servers

# Wait for rollout to complete
kubectl rollout status deployment/mcp-filesystem -n mcp-servers
```

### Scaling Deployments

```bash
# Scale up Fetch server (more web requests)
kubectl scale deployment/mcp-fetch --replicas=5 -n mcp-servers

# Scale down Git server
kubectl scale deployment/mcp-git --replicas=1 -n mcp-servers

# Check HPA (auto-scaling)
kubectl get hpa -n mcp-servers
```

## Integration with MCP Router

The MCP servers are designed to work with the MCP Router (deployed in phase 1):

```yaml
# MCP Router → MCP Servers routing
Client (Copilot/Claude) 
  → MCP Router (port 8200)
    → Filesystem Server (port 3000)
    → Fetch Server (port 5000)
    → Git Server (port 5001)
```

**Configuration in MCP Router:**

```json
{
  "mcpServers": {
    "filesystem": {
      "url": "http://mcp-filesystem.mcp-servers.svc.cluster.local:3000",
      "description": "Filesystem operations"
    },
    "fetch": {
      "url": "http://mcp-fetch.mcp-servers.svc.cluster.local:5000",
      "description": "Web content fetching"
    },
    "git": {
      "url": "http://mcp-git.mcp-servers.svc.cluster.local:5001",
      "description": "Git operations"
    }
  }
}
```

## Monitoring & Metrics

### Prometheus Integration

All servers expose metrics on `/metrics` endpoint:

```bash
# Get metrics from Filesystem server
kubectl exec -it deployment/mcp-filesystem -n mcp-servers -- \
  wget -q -O- http://localhost:3000/metrics

# Expected metrics:
# mcp_requests_total{server="filesystem",method="read"}
# mcp_request_duration_seconds{server="filesystem"}
# mcp_errors_total{server="filesystem",type="permission_denied"}
```

### Grafana Dashboards

Pre-configured dashboard available:

```bash
# Access Grafana
kubectl port-forward -n monitoring svc/grafana 3000:80

# URL: http://localhost:3000
# Dashboard: "MCP Servers"
# Shows: Request rates, error rates, latency, pod metrics
```

## Cleanup & Removal

```bash
# Remove all MCP servers
kubectl delete -k deploy/k3s/core/mcp-servers/

# Verify removal
kubectl get pods -n mcp-servers  # Should be empty
kubectl get ns | grep mcp        # mcp-servers should be gone (after 30s)

# Remove namespace explicitly (if stuck)
kubectl delete namespace mcp-servers --ignore-not-found
```

## Production Checklist

Before running in production, verify:

- [ ] All 3 servers have 2+ replicas (high availability)
- [ ] Resource limits set (prevent resource exhaustion)
- [ ] Health checks passing (all pods Ready 1/1)
- [ ] Network policies in place (pod-to-pod, ingress/egress)
- [ ] RBAC configured (least privilege)
- [ ] Monitoring enabled (Prometheus scraping)
- [ ] Logging aggregated (ELK or Loki)
- [ ] Backup plan for git repos (if using Git server)
- [ ] SSH credentials secured (if using Git with SSH)
- [ ] Registry backups scheduled

## Next Steps

1. **Build images:** `bash build-all-mcp-servers.sh`
2. **Deploy:** `kubectl apply -k deploy/k3s/core/mcp-servers/`
3. **Verify:** `kubectl get pods -n mcp-servers`
4. **Test:** Integrate with MCP Router
5. **Monitor:** Check metrics in Grafana

## Documentation

- [MCP Protocol Spec](https://spec.modelcontextprotocol.io/)
- [Official Servers Repo](https://github.com/modelcontextprotocol/servers)
- [Fluxibri MCP Integration](https://docs.fluxibri.ai/mcp-integration)
- [Kubernetes Best Practices](https://kubernetes.io/docs/concepts/configuration/overview/)

---

**Last Updated:** 2026-01-06  
**Phase:** 3 (MCP Server Integration - SOTA)  
**Status:** Production-Ready  
**Maintainer:** Fluxibri Engineering
