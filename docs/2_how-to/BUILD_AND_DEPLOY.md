---
title: "Build & Deployment Guide - Single Source of Truth"
summary: "Complete reference for building and deploying Fluxibri services"
updated: 2026-01-09
---

# Build & Deployment Guide

**Status:** ✅ Production-ready  
**Audience:** Developers, DevOps, AI agents  
**Prerequisites:** kubectl access, Docker buildx

---

## Quick Start (5 Minutes)

```bash
# 1. Configure kubectl (one-time setup)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# 2. Verify cluster access
kubectl get nodes  # Should show 7 nodes Ready

# 3. Deploy core services
kubectl apply -k deploy/k3s/core/

# 4. Deploy MCP servers
kubectl apply -k deploy/k3s/core/mcp-servers/

# 5. Verify deployment
kubectl get pods -A | grep -E "mcp-|registry|postgres"
```

---

## 📦 Building Images

### Prerequisites

```bash
# Ensure buildx is available
docker buildx version

# Verify registry access
curl http://192.168.1.12:5000/v2/_catalog

# Check HTTP registry config is present
cat /etc/docker/daemon.json
# Should contain: "insecure-registries": ["192.168.1.12:5000"]
```

### Multi-Arch Build Pattern (Canonical)

**For MCP Servers:**

```bash
# Build specific server (filesystem example)
cd deploy/k3s/core/mcp-servers

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder insecure-multiarch \
  --push \
  -t 192.168.1.12:5000/fluxibri/mcp-filesystem:latest \
  -f Dockerfile.filesystem \
  /home/codeai/fluxibri_core
```

**For Exo (GPU-accelerated):**

```bash
cd /home/codeai/fluxibri_core

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --builder insecure-multiarch \
  --push \
  -t 192.168.1.12:5000/fluxibri/exo:latest \
  -f Dockerfile.exo-cached \
  .
```

**Build Performance:**
- Initial build: ~60 seconds (layer caching)
- Cached rebuild: <2 seconds
- Multi-arch: Native builds on correct nodes (no emulation)

### Registry Configuration

**HTTP Registry (Current Setup):**

```yaml
# /etc/rancher/k3s/registries.yaml (on all nodes)
mirrors:
  "192.168.1.12:5000":
    endpoint:
      - "http://192.168.1.12:5000"

configs:
  "192.168.1.12:5000":
    tls:
      insecure_skip_verify: true
```

**Deploy to all nodes:**

```bash
scripts/ops/push-registries.sh
```

**Verify registry working:**

```bash
# List images
curl http://192.168.1.12:5000/v2/_catalog | jq '.repositories'

# Check specific image tags
curl http://192.168.1.12:5000/v2/fluxibri/mcp-postgres/tags/list | jq
```

### BuildKit Configuration

**buildkitd.toml (HTTP registry support):**

```toml
# Located at: /home/codeai/fluxibri_core/buildkitd.toml
[registry."192.168.1.12:5000"]
  http = true
  insecure = true
```

**Ensure builder uses config:**

```bash
# Create builder if not exists
docker buildx create \
  --name insecure-multiarch \
  --driver docker-container \
  --config /home/codeai/fluxibri_core/buildkitd.toml \
  --use

# Verify
docker buildx ls | grep insecure-multiarch
```

---

## 🚀 Deploying to Cluster

### Deployment Hierarchy (DRY)

```
deploy/k3s/
├── core/                    # Essential services
│   ├── registry/            # Container registry
│   ├── mcp-servers/         # AI agent MCP servers
│   ├── monitoring/          # Prometheus, Grafana, Kepler
│   └── networking/          # Traefik, ingress
├── apps/                    # User applications
│   ├── open-webui/          # LLM web interface
│   └── n8n/                 # Workflow automation
├── iac/                     # Infrastructure automation
│   ├── cleanup-cronjob/     # Weekly cleanup
│   └── host-baseline/       # DaemonSet monitoring
└── config-global.yaml       # Single source of truth
```

### Standard Deployment Pattern

**Using Kustomize (Recommended):**

```bash
# Deploy core infrastructure
kubectl apply -k deploy/k3s/core/

# Deploy specific service
kubectl apply -k deploy/k3s/core/mcp-servers/

# Deploy application layer
kubectl apply -k deploy/k3s/apps/
```

**Verify deployment:**

```bash
# Check all pods
kubectl get pods -A

# Check specific service
kubectl get pods -l app=mcp-postgres -o wide

# View logs
kubectl logs -f deployment/mcp-postgres
```

### Configuration Management (Single Source)

**File:** `deploy/k3s/config-global.yaml`

```yaml
# Registry configuration
registry:
  host: "192.168.1.12"
  port: 5000
  url: "192.168.1.12:5000"

# Resource tiers
resources:
  tiers:
    minimal:
      requests: {cpu: 10m, memory: 32Mi}
      limits: {cpu: 100m, memory: 128Mi}
    gpu:
      requests: {cpu: 1, memory: 4Gi}
      limits: {cpu: 16, memory: 32Gi}

# Labels (standard)
labels:
  kubernetes:
    app.kubernetes.io/name: ""
    app.kubernetes.io/version: ""
    app.kubernetes.io/component: ""
    app.kubernetes.io/part-of: "fluxibri"
```

**Usage in Kustomization:**

```yaml
# kustomization.yaml
images:
  - name: mcp-postgres
    newName: 192.168.1.12:5000/fluxibri/mcp-postgres
    newTag: latest

resources:
  - deployment.yaml
  - service.yaml
```

### Update Running Services

```bash
# Rebuild image
docker buildx build --platform linux/amd64,linux/arm64 \
  --push -t 192.168.1.12:5000/fluxibri/mcp-postgres:latest \
  -f Dockerfile.postgres .

# Force restart (pulls new image)
kubectl rollout restart deployment/mcp-postgres

# Watch rollout
kubectl rollout status deployment/mcp-postgres

# Verify new pods
kubectl get pods -l app=mcp-postgres
```

---

## 🎯 Common Workflows

### Workflow 1: Build New MCP Server

```bash
# 1. Create Dockerfile
cat > deploy/k3s/core/mcp-servers/Dockerfile.myserver <<'EOF'
FROM python:3.11-slim
RUN pip install --no-cache-dir mcp myserver-package
RUN useradd -m -u 9999 mcp
USER mcp
CMD ["python", "-m", "mcp_server_myserver"]
EOF

# 2. Build multi-arch
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --push \
  -t 192.168.1.12:5000/fluxibri/mcp-myserver:latest \
  -f deploy/k3s/core/mcp-servers/Dockerfile.myserver \
  /home/codeai/fluxibri_core

# 3. Create deployment
cat > deploy/k3s/core/mcp-servers/myserver-deployment.yaml <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-myserver
  labels:
    app: mcp-myserver
    fluxibri.ai/component: mcp
spec:
  replicas: 2
  selector:
    matchLabels:
      app: mcp-myserver
  template:
    metadata:
      labels:
        app: mcp-myserver
    spec:
      containers:
      - name: mcp-myserver
        image: 192.168.1.12:5000/fluxibri/mcp-myserver:latest
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
EOF

# 4. Deploy
kubectl apply -f deploy/k3s/core/mcp-servers/myserver-deployment.yaml

# 5. Verify
kubectl get pods -l app=mcp-myserver
```

### Workflow 2: Deploy Customer Project

```bash
# 1. Create namespace
kubectl create namespace customer-abc

# 2. Create Kustomization
cat > deploy/k3s/apps/customer-abc/kustomization.yaml <<'EOF'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: customer-abc

images:
  - name: customer-app
    newName: 192.168.1.12:5000/customer-abc/app
    newTag: v1.0.0

resources:
  - deployment.yaml
  - service.yaml
  - ingress.yaml
EOF

# 3. Deploy
kubectl apply -k deploy/k3s/apps/customer-abc/

# 4. Verify
kubectl get all -n customer-abc
```

### Workflow 3: Debug Failed Deployment

```bash
# 1. Check pod status
kubectl get pods -A | grep -v Running

# 2. Describe failing pod
kubectl describe pod <pod-name>

# 3. View logs
kubectl logs -f <pod-name>

# 4. Check events
kubectl get events --sort-by=.metadata.creationTimestamp | tail -20

# 5. Exec into pod (if running)
kubectl exec -it <pod-name> -- /bin/sh

# 6. Check image pull issues
kubectl describe pod <pod-name> | grep -A 10 "Failed to pull image"

# 7. Verify registry access
curl http://192.168.1.12:5000/v2/_catalog
```

---

## 📊 Build & Deploy Checklist

### Before Building

- [ ] Registry accessible: `curl http://192.168.1.12:5000/v2/_catalog`
- [ ] Buildx configured: `docker buildx ls | grep insecure-multiarch`
- [ ] buildkitd.toml present: `cat buildkitd.toml | grep "http = true"`
- [ ] Dockerfile syntax valid: `docker build --dry-run -f Dockerfile .`

### Before Deploying

- [ ] Kubectl access working: `kubectl get nodes`
- [ ] YAML syntax valid: `kubectl apply --dry-run=client -k deploy/k3s/core/`
- [ ] Images exist in registry: `curl http://192.168.1.12:5000/v2/<image>/tags/list`
- [ ] Secrets configured: `kubectl get secret <secret-name>`
- [ ] Namespace exists: `kubectl get namespace <ns>`

### After Deploying

- [ ] Pods running: `kubectl get pods -A | grep -v Running`
- [ ] Services accessible: `kubectl get svc -A`
- [ ] Logs clean: `kubectl logs -f deployment/<name>`
- [ ] Resources within limits: `kubectl top pods -A`
- [ ] No errors in events: `kubectl get events --sort-by=.metadata.creationTimestamp`

---

## 🔧 Troubleshooting

### Issue: Image Pull Failures

**Symptoms:**
```
Failed to pull image "192.168.1.12:5000/fluxibri/app:latest"
http: server gave HTTP response to HTTPS client
```

**Solution:**

```bash
# 1. Verify /etc/rancher/k3s/registries.yaml on ALL nodes
cat /etc/rancher/k3s/registries.yaml

# 2. Should contain HTTP config (see Registry Configuration section)

# 3. If missing, deploy registries.yaml
scripts/ops/push-registries.sh

# 4. Restart k3s on affected nodes
sudo systemctl restart k3s        # Control-plane
sudo systemctl restart k3s-agent  # Workers

# 5. Verify fix
kubectl delete pod <pod-name>  # Force recreation
```

### Issue: Build Fails with Cache Errors

**Symptoms:**
```
ERROR: failed to solve: failed to compute cache key
```

**Solution:**

```bash
# 1. Recreate builder with fresh config
docker buildx rm insecure-multiarch

docker buildx create \
  --name insecure-multiarch \
  --driver docker-container \
  --config /home/codeai/fluxibri_core/buildkitd.toml \
  --use

# 2. Retry build
docker buildx build --no-cache ...
```

### Issue: Kubectl Commands Fail

**Symptoms:**
```
Unable to connect to the server: x509: certificate is valid for...
```

**Solution:**

```bash
# Refresh kubeconfig with insecure-skip-tls-verify
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Verify
kubectl cluster-info
```

### Issue: Pod Stuck in Pending

**Diagnosis:**

```bash
# Check node resources
kubectl top nodes

# Check pod events
kubectl describe pod <pod-name> | grep -A 10 Events

# Common causes:
# - Insufficient CPU/memory → Scale down replicas
# - Node affinity not matched → Check nodeSelector
# - Taints not tolerated → Add tolerations
# - PVC not bound → Check storage class
```

---

## 📖 Additional Resources

### Documentation

- **DX Quick Reference:** [docs/2_how-to/dev/DX_Quick_Reference.md](DX_Quick_Reference.md)
- **MCP Deployment:** [docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md](../setup/MCP_SOTA_Open_Source_Deployment.md)
- **Registry Setup:** [docs/2_how-to/setup/Registry_TLS_Complete_Setup.md](../setup/Registry_TLS_Complete_Setup.md)
- **Architecture:** [AGENTS_V2.md](../../../AGENTS_V2.md)
- **Quick Wins:** [docs/3_reference/Low_Hanging_Fruits_Analysis_2026.md](../../3_reference/Low_Hanging_Fruits_Analysis_2026.md)

### Key Files

| File | Purpose |
|------|---------|
| `deploy/k3s/config-global.yaml` | Single source of truth for config |
| `buildkitd.toml` | HTTP registry support for BuildKit |
| `/etc/rancher/k3s/registries.yaml` | K3s registry configuration (all nodes) |
| `~/.kube/config` | Kubectl cluster access credentials |

### Commands Quick Reference

```bash
# Build
docker buildx build --platform linux/amd64,linux/arm64 --push -t REGISTRY/IMAGE:TAG -f Dockerfile .

# Deploy
kubectl apply -k deploy/k3s/CATEGORY/

# Update
kubectl rollout restart deployment/NAME

# Debug
kubectl logs -f deployment/NAME
kubectl describe pod POD-NAME
kubectl exec -it POD-NAME -- /bin/sh

# Registry
curl http://192.168.1.12:5000/v2/_catalog
curl http://192.168.1.12:5000/v2/IMAGE/tags/list
```

---

**Last Updated:** 2026-01-09  
**Status:** ✅ Production-ready  
**Cluster:** 7 nodes (192.168.1.12 control-plane)  
**Registry:** 192.168.1.12:5000 (HTTP)  

**Next:** See [DX_Quick_Reference.md](DX_Quick_Reference.md) for advanced workflows
