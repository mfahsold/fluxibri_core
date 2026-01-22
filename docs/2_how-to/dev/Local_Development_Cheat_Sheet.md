---
title: "Local Development Cheat Sheet"
summary: "One-page quick reference for local dev setup: K3s + Registry + Build → Deploy workflow"
updated: 2026-01-20
---

# Local Development Cheat Sheet

**TL;DR:** K3s (Kubernetes edge) + local Docker registry + NFS for models + Redis for queue. Build → push → deploy.

---

## 🚀 First-Time Setup (Run Once)

### 1. Install K3s
```bash
# Install K3s
sudo curl -sfL https://get.k3s.io | sh -

# Verify
sudo k3s kubectl get nodes
```

### 2. Configure K3s Registry Access
```bash
# Copy registry config to K3s
sudo cp deploy/k3s/registries.yaml /etc/rancher/k3s/

# Restart K3s
sudo systemctl restart k3s

# Wait for restart
sleep 5 && sudo k3s kubectl get nodes
```

### 3. Start Local Docker Registry
```bash
# Start registry + Redis + NFS stack
docker compose -f docker-compose.registry.yml up -d

# Verify registry is running
curl http://localhost:5000/v2/_catalog
```

⚠️ CI policy: `localhost:5000` is allowed for local-only docs/recipes and for `deploy/k3s/overlays/dev` only. Any change that adds `localhost:5000` to non‑dev overlays will be rejected by CI — run `make check-no-localhost-registries` locally before pushing.

If you see ImagePullBackOff on worker nodes, prefer pushing to the cluster registry (`registry.registry.svc.cluster.local:5000`) or use the port-forward fallback shown below.

### 4. Configure Buildx for Multi-Arch
```bash
# Create buildx builder with network=host (required for pushing to localhost:5000)
docker buildx create --name llmbuilder --use \
  --driver-opt env.HOME="$HOME" \
  --driver-opt network=host

# Bootstrap
docker buildx inspect --bootstrap
```

### 5. Setup Environment
```bash
# Create .env with registry and model cache paths
cat > .env << 'EOF'
REGISTRY_HOST=127.0.0.1
REGISTRY_PORT=5000
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
MODEL_CACHE=/mnt/nfs/models
REDIS_HOST=localhost
REDIS_PORT=6379
EOF

# For NFS mount (if using network NFS):
# sudo mount -t nfs <NFS_SERVER>:/models /mnt/nfs/models
```

---

## 🔄 Development Loop (Repeat for Each Change)

### Build → Push → Deploy
```bash
# 1. Build & push to local registry (all architectures)
fluxibri build

# or manually with buildx:
# docker buildx build --push -t ${REGISTRY}/montage-ai:latest .

# 2. Deploy to K3s
kubectl apply -f deploy/k3s/

# or specific namespace:
# kubectl apply -f deploy/k3s/montage-ai/ -n montage-ai

# 3. Watch rollout
kubectl rollout status deployment/montage-ai-web -n montage-ai

# 4. Check logs
kubectl logs -n montage-ai deploy/montage-ai-web -c montage-ai --tail=50 -f
```

### Alternative: Using devstack (Local Compose)
```bash
# Start dev environment with Compose
fluxibri devstack

# or manually:
docker compose --profile worker_small --profile orchestrator up -d

# Check status
docker compose ps
```

---

## ✅ Health Checks

```bash
# K3s: Check cluster
kubectl get nodes -o wide
kubectl get pods -A

# Check specific namespace
kubectl -n montage-ai get pods,deploy -o wide
kubectl -n montage-ai describe pod <POD_NAME>

# Check registry
curl http://localhost:5000/v2/_catalog | jq .

# Check Redis
docker exec -it redis-stack redis-cli PING

# Test service endpoint
curl -fsS http://localhost:3000/api/status | jq .
```

Preflight & DRY checklist (developer)

- Preferred (single‑dev): run the local scanner & fix helper before pushing:
  - `make scan-localhost`   # report non-dev `localhost:5000` usages in changed files
  - `make fix-localhost`    # apply safe replacements to changed files (excludes overlays/dev)
- CI: a manual GH Action is available for on-demand repo scans (Actions → "Scan PRs for non-dev localhost:5000 (manual)").
- Quick fixes:
  - Replace non-dev `localhost:5000` → `${REGISTRY:-registry.registry.svc.cluster.local:5000}` in k8s manifests
  - Push local-only images via port-forward: `kubectl -n registry port-forward svc/registry 5000:5000 &` then `docker buildx build --push -t localhost:5000/<image> .`
- DRY tip: if you find duplicated instructions in docs, create a short pointer to the canonical doc (see `.clinerules/DRY_GUIDELINES.md`).

---

## 🔧 Common Troubleshooting

### Port Already in Use
```bash
# Find and kill process on port 5000 (registry)
sudo lsof -i :5000 | awk 'NR==2 {print $2}' | xargs sudo kill -9

# or
sudo fuser -k 5000/tcp
```

### Buildx Push Fails to localhost:5000
```bash
# Problem: Network isolation in buildx
# Solution: Rebuild with network=host flag

docker buildx rm llmbuilder  # remove old builder
docker buildx create --name llmbuilder --use \
  --driver-opt network=host \
  --driver-opt env.HOME="$HOME"
docker buildx inspect --bootstrap
```

### K3s Can't Find Image in Registry
```bash
# Problem: registries.yaml not applied
# Solution: Verify and restart K3s

cat /etc/rancher/k3s/registries.yaml  # should reference localhost:5000
sudo systemctl restart k3s
sudo k3s kubectl get nodes  # wait until Ready
```

### Pod ImagePullBackOff
```bash
# Check image name in registry
curl http://localhost:5000/v2/_catalog | jq .

# Verify image tag matches deployment
kubectl get deployment -n montage-ai -o yaml | grep image:

# Manual pull test
docker pull localhost:5000/montage-ai:latest

# Restart pod to retry pull
kubectl delete pod -n montage-ai -l app=montage-ai
```

### NFS Mount Issues (Model Cache)
```bash
# Verify mount
mount | grep nfs  # should show MODEL_CACHE path

# Check space
df -h /mnt/nfs/models

# Test write permission
touch /mnt/nfs/models/test.txt && rm /mnt/nfs/models/test.txt

# Update deployment MODEL_CACHE env var if path changed
kubectl set env deployment/montage-ai MODEL_CACHE=/mnt/nfs/models
```

---

## 📋 Pre-Commit Checklist

Before committing code:

```bash
# 1. Build locally
fluxibri build

# 2. Run tests (if applicable)
# cd <service> && make test

# 3. Deploy to local K3s
kubectl apply -f deploy/k3s/

# 4. Smoke test
curl -fsS http://localhost:3000/api/status | jq .

# 5. Check logs for errors
kubectl logs -n montage-ai deploy/montage-ai-web --tail=20
```

---

## 📚 Related Guides (For Depth)

| Topic | Guide |
|-------|-------|
| K3s installation & configuration | [K3s_Setup.md](../guides/K3s_Setup.md) |
| Local infrastructure (NFS, Redis) | [Local_Infra_Setup.md](../guides/Local_Infra_Setup.md) |
| Docker registry setup | [LocalContainerRegistry.md](../guides/LocalContainerRegistry.md) |
| Troubleshooting | [Application_Troubleshooting.md](../troubleshooting/Application_Troubleshooting.md) |
| Build & deploy patterns | [Build_Deploy_Guide.md](../build/Build_Deploy_Guide.md) |

---

## 🎯 Quick Command Reference

```bash
# Full setup (one-liner, for fresh machine)
sudo curl -sfL https://get.k3s.io | sh - && \
sudo cp deploy/k3s/registries.yaml /etc/rancher/k3s/ && \
sudo systemctl restart k3s && \
docker compose -f docker-compose.registry.yml up -d && \
docker buildx create --name llmbuilder --use --driver-opt network=host --driver-opt env.HOME="$HOME" && \
echo "✅ Local dev setup complete"

# Dev loop (main workflow)
fluxibri build && kubectl apply -f deploy/k3s/ && kubectl rollout status deployment/montage-ai-web

# Full health check
echo "=== K3s ===" && kubectl get nodes && \
echo "=== Pods ===" && kubectl get pods -A && \
echo "=== Registry ===" && curl http://localhost:5000/v2/_catalog | jq . && \
echo "=== Redis ===" && docker exec redis-stack redis-cli PING
```

---

**Last Updated:** 2026-01-20
**Status:** Production-ready for local development
**For Issues:** See troubleshooting section above, then check [Application_Troubleshooting.md](../troubleshooting/Application_Troubleshooting.md)
