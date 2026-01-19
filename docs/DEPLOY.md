---
title: "Deploy to Fluxibri"
summary: "The ONE canonical way to deploy your app to the cluster"
updated: 2026-01-19
---

# Deploy to Fluxibri

> **This is the canonical deployment guide.** One workflow, three commands.

## Prerequisites

- Docker with Buildx (`docker buildx version`)
- kubectl with cluster access (`kubectl get nodes`)
- Your app with a `Dockerfile`

## The Golden Path

```bash
# From your app directory:

# 1. BUILD (multi-arch image)
make -C ~/fluxibri_core/deploy/k3s build-app \
  APP=myapp \
  DOCKERFILE=./Dockerfile

# 2. DEPLOY
kubectl apply -k ~/fluxibri_core/deploy/k3s/apps/myapp/

# 3. VERIFY
kubectl get pods -l app=myapp
```

**That's it.** Your app is running on the cluster.

---

## Quick Reference

| Task | Command |
|------|---------|
| Build image | `make build-app APP=myapp` |
| Deploy app | `kubectl apply -k deploy/k3s/apps/myapp/` |
| Check status | `kubectl get pods -l app=myapp` |
| View logs | `kubectl logs -l app=myapp -f` |
| Shell into pod | `kubectl exec -it deploy/myapp -- /bin/sh` |
| Delete app | `kubectl delete -k deploy/k3s/apps/myapp/` |

---

## Step-by-Step

### 1. Create App Directory

```bash
# Copy the template
cp -r deploy/k3s/templates/app deploy/k3s/apps/myapp

# Edit the deployment
vim deploy/k3s/apps/myapp/deployment.yaml
```

### 2. Build Multi-Arch Image

```bash
# Build for AMD64 + ARM64 (runs on all cluster nodes)
make -C deploy/k3s build-app APP=myapp DOCKERFILE=./Dockerfile

# Or manually (get registry dynamically):
REGISTRY=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'):30500
docker buildx build \
  --builder fluxibri \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/myapp:latest \
  --push \
  .
```

### 3. Deploy to Cluster

```bash
kubectl apply -k deploy/k3s/apps/myapp/
```

### 4. Verify

```bash
# Check pod status
kubectl get pods -l app=myapp -w

# Check logs
kubectl logs -l app=myapp -f

# Test service (if exposed)
curl http://<node-ip>:<nodeport>/
```

---

## Using Cluster Services

### LLM Inference (llama.cpp)

Die LLM Inference basiert auf **llama.cpp** (migriert von EXO im Januar 2026).

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1",
    api_key="not-needed"  # llama.cpp benoetigt keinen API-Key
)

response = client.chat.completions.create(
    model="llama-3.2-3b",
    messages=[{"role": "user", "content": "Hello!"}]
)
```

**CLI-Zugriff:**
```bash
# Health-Check
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/health

# Chat Completion
curl -X POST http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "llama-3.2-3b", "messages": [{"role": "user", "content": "Hello!"}]}'
```

Siehe `deploy/k3s/llama-box/MIGRATION.md` fuer vollstaendige Details.

### Private Registry

```bash
# Get registry URL from cluster
REGISTRY=$(kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}'):5000
# Or use NodePort (accessible from outside cluster)
REGISTRY_NODEPORT=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'):30500

# Push image
docker push $REGISTRY_NODEPORT/myapp:latest

# List images
curl http://$REGISTRY_NODEPORT/v2/_catalog | jq
```

---

## Troubleshooting

| Problem | Solution |
|---------|----------|
| Image pull failed | Check registry: `make -C deploy/k3s registry-status` |
| Pod pending | Check resources: `kubectl describe pod <name>` |
| Pod crashing | Check logs: `kubectl logs <pod> --previous` |
| Service unreachable | Check endpoints: `kubectl get endpoints` |
| Cluster health | Run: `make -C deploy/k3s cluster-doctor` |

---

## Detailed Documentation

For advanced topics, see:
- [Developer Onboarding](2_how-to/dev/Developer_Onboarding.md) - Full setup guide
- [DX Quick Reference](2_how-to/dev/DX_Quick_Reference.md) - All commands
- [llama-box Migration](../deploy/k3s/llama-box/MIGRATION.md) - LLM inference details

---

*One path. Three commands. Ship it.*
