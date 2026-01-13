---
title: "Kubernetes Deployment Workflow"
summary: "Standard workflow for deploying applications to K3s cluster"
updated: 2026-01-09
---

# Kubernetes Deployment Workflow

**Canonical deployment patterns for Fluxibri K3s cluster.**

## 🎯 Deployment Philosophy

- **Declarative:** All manifests in Git (GitOps-ready)
- **Kustomize:** Use overlays, not duplicate YAMLs
- **Validation:** Dry-run before apply
- **Monitoring:** Prometheus ServiceMonitor for all services

## 📦 Standard Deployment Process

### 1. Prepare Manifests

```bash
# Directory structure
deploy/k3s/<service>/
├── kustomization.yaml    # Kustomize config
├── deployment.yaml       # Pod template
├── service.yaml          # Network exposure
├── configmap.yaml        # Config (optional)
└── servicemonitor.yaml   # Prometheus scrape (optional)
```

### 2. Validate Locally

```bash
# Check YAML syntax
make validate

# Dry-run (see what would change)
kubectl apply -k deploy/k3s/<service>/ --dry-run=client

# Diff against cluster
kubectl diff -k deploy/k3s/<service>/
```

### 3. Deploy to Cluster

```bash
# Apply with Kustomize
kubectl apply -k deploy/k3s/<service>/

# Watch rollout
kubectl rollout status deployment/<service-name>

# Verify pods running
kubectl get pods -l app=<service-name>
```

### 4. Verify Deployment

```bash
# Check service endpoints
kubectl get endpoints <service-name>

# Test internal connectivity
kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- \
  curl http://<service-name>.<namespace>.svc.cluster.local

# Check metrics endpoint
curl http://<service-ip>:<port>/metrics
```

## 🔄 Update Workflow

```bash
# Update image tag in kustomization.yaml
images:
  - name: <service>
    newName: 192.168.1.12:5000/<service>
    newTag: v2

# Apply update
kubectl apply -k deploy/k3s/<service>/

# Monitor rollout
kubectl rollout status deployment/<service-name>

# Rollback if needed
kubectl rollout undo deployment/<service-name>
```

## 🏗️ Multi-Arch Build Pattern

```bash
# Build for ARM64 + AMD64
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/<service>:latest \
  --push \
  .

# Verify in registry
curl -s http://192.168.1.12:5000/v2/<service>/tags/list
```

## 🎛️ Resource Tiers

Use standard resource profiles from config-global.yaml:

```yaml
# Lightweight services
resources:
  requests: {cpu: 100m, memory: 256Mi}
  limits: {cpu: 500m, memory: 1Gi}

# GPU workloads
resources:
  requests: {cpu: 1, memory: 4Gi}
  limits: {cpu: 16, memory: 32Gi}
```

## 🔍 Troubleshooting Deployments

```bash
# Pod not starting
kubectl describe pod <pod-name>
kubectl logs <pod-name>

# Image pull errors
kubectl get events --sort-by=.metadata.creationTimestamp

# Resource constraints
kubectl top nodes
kubectl describe node <node-name>

# Force restart
kubectl rollout restart deployment/<service-name>
```

## 🔗 See Also

- [DX_Quick_Reference.md](../dev/DX_Quick_Reference.md) - Copy-paste deployment commands
- [DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md](../../3_reference/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md) - Multi-arch builds
- [Registry_TLS_Complete_Setup.md](../setup/Registry_TLS_Complete_Setup.md) - Registry configuration
- [Service_Troubleshooting_Quick_Start.md](Service_Troubleshooting_Quick_Start.md) - Debug broken services
