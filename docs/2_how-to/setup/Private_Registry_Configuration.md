---
title: "Private Registry Configuration"
summary: "Complete guide to pushing/pulling container images to private registry (registry.registry.svc.cluster.local:5000)"
updated: 2026-01-08
---

# Private Registry Configuration

**Learn to push/pull images to your local container registry in 5 minutes.**

---

## 🎯 What You'll Get

✅ Push Docker images to your cluster registry
✅ Pull images from registry in K3s pods
✅ Manage registry authentication
✅ Monitor registry storage
✅ Backup registry data

---

## ⚡ 30-Second Quick Start

```bash
# 1. Build an image
docker build -t my-app:v1 .

# 2. Tag for registry
docker tag my-app:v1 registry.registry.svc.cluster.local:5000/my-app:v1

# 3. Push to registry
docker push registry.registry.svc.cluster.local:5000/my-app:v1

# 4. Deploy in K3s
kubectl set image deployment/my-app \
  my-app=registry.registry.svc.cluster.local:5000/my-app:v1

# Verify it's running
kubectl get pods -l app=my-app
```

---

## 🐳 Registry Overview

**Location:** `registry.registry.svc.cluster.local:5000` (Control Plane)
**Protocol:** HTTP (self-signed TLS not enabled for simplicity)
**Storage:** Docker Registry v2 (open source)
**Capacity:** All available disk space on control plane
**Status:** ✅ Running (`kubectl get pods -n registry`)

---

## 📋 Prerequisites

- Docker CLI installed on your machine
- Network access to <CONTROL_PLANE_IP> (wired or VPN)
- Kubeconfig configured for K3s access

---

## 🔧 Configuration

### Registry Configuration File

The registry runs in K3s with this config:

```yaml
# deploy/k3s/registry/deployment.yaml
spec:
  containers:
  - name: registry
    image: registry:2
    ports:
    - containerPort: 5000
    env:
    - name: REGISTRY_STORAGE_FILESYSTEM_ROOTDIRECTORY
      value: /var/lib/registry
    volumeMounts:
    - name: registry-storage
      mountPath: /var/lib/registry
  volumes:
  - name: registry-storage
    persistentVolumeClaim:
      claimName: registry-pvc
```

### Docker Daemon Configuration

K3s is pre-configured to trust the HTTP registry. No manual daemon config needed.

To verify (on cluster nodes):

```bash
sudo cat /etc/rancher/k3s/registries.yaml

# Expected output:
mirrors:
  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "http://registry.registry.svc.cluster.local:5000"
```

---

## 📤 Pushing Images

### Push from Your Machine

```bash
# 1. Build your image
docker build -t my-app:v1.0.0 .

# 2. Tag it for registry
docker tag my-app:v1.0.0 registry.registry.svc.cluster.local:5000/my-app:v1.0.0

# 3. Push to registry
docker push registry.registry.svc.cluster.local:5000/my-app:v1.0.0

# Verify push succeeded
docker images | grep <CONTROL_PLANE_IP>
```

### Build & Push in One Command

```bash
docker build -t registry.registry.svc.cluster.local:5000/my-app:v1.0.0 .
docker push registry.registry.svc.cluster.local:5000/my-app:v1.0.0
```

### Multi-Arch Build & Push (For ARM/AMD64)

```bash
# Requires Docker Buildx (included in Docker Desktop)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/my-app:v1.0.0 \
  --push \
  .
```

---

## 📥 Pulling Images

### In Kubernetes Deployments

```yaml
# deployment.yaml
spec:
  containers:
  - name: my-app
    image: registry.registry.svc.cluster.local:5000/my-app:v1.0.0
    imagePullPolicy: Always  # Always fetch fresh image
```

**Deploy it:**

```bash
kubectl apply -f deployment.yaml
kubectl get pods
```

### From Command Line

```bash
# Pull locally (on control plane or node)
docker pull registry.registry.svc.cluster.local:5000/my-app:v1.0.0

# Verify
docker images | grep my-app
docker run -it registry.registry.svc.cluster.local:5000/my-app:v1.0.0 /bin/sh
```

---

## 🔍 Registry Management

### List All Images in Registry

```bash
# All repositories
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq '.repositories'

# Example output:
# [
#   "llama-box",
#   "my-app",
#   "pxltshirt"
# ]
```

### List Tags for an Image

```bash
curl -s http://registry.registry.svc.cluster.local:5000/v2/my-app/tags/list | jq '.tags'

# Example output:
# [
#   "v1.0.0",
#   "v1.0.1",
#   "latest"
# ]
```

### Check Image Size

```bash
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq .
# Shows manifest info (for advanced analysis)
```

### Delete an Image

```bash
# Enable deletion in registry config (if needed)
# Then delete by digest:
curl -X DELETE http://registry.registry.svc.cluster.local:5000/v2/my-app/manifests/<digest>

# Note: Digest format is SHA256:abcd1234...
```

---

## 🧹 Registry Maintenance

### Check Registry Disk Usage

```bash
# SSH to control plane
ssh <user>@<CONTROL_PLANE_IP>

# Check registry storage
du -sh /var/lib/registry
du -sh /var/lib/registry/docker/registry/v2/repositories/

# List repo sizes
find /var/lib/registry -type d -name "blobs" -exec du -sh {} \;
```

### Cleanup Unreferenced Layers

```bash
# Run garbage collection (removes unused blobs)
kubectl exec -n registry deployment/registry -- \
  registry garbage-collect /etc/docker/registry/config.yml

# This is safe - only removes layers not referenced by any image
```

### Backup Registry Data

```bash
# Backup to local machine
ssh <user>@<CONTROL_PLANE_IP> \
  "tar czf - /var/lib/registry" \
  > registry-backup-$(date +%Y%m%d).tar.gz

# Restore (if needed)
tar xzf registry-backup-20260108.tar.gz -C /var/lib/
```

---

## 🆘 Troubleshooting

### Push Fails: "Connection refused"

**Check if registry is running:**

```bash
curl -s http://registry.registry.svc.cluster.local:5000/v2/
# Should return empty JSON object {}

# If connection fails, registry might be down:
kubectl get pods -n registry
kubectl logs -f -n registry deployment/registry
```

**Restart registry:**

```bash
kubectl rollout restart deployment/registry -n registry
kubectl rollout status deployment/registry -n registry
```

### Push Fails: "Manifest invalid"

**This usually means image build failed. Verify locally:**

```bash
docker build -t my-app:test .
docker run -it my-app:test /bin/sh

# If it works locally, try pushing again:
docker push registry.registry.svc.cluster.local:5000/my-app:test
```

### Pull Fails: "ImagePullBackOff" in K3s

**Check if registry is reachable from pod:**

```bash
# Run test pod
kubectl run -it test-pull --image=curlimages/curl -- sh

# Inside pod:
curl -s http://registry.registry.svc.cluster.local:5000/v2/_catalog

# If this fails, registries.yaml might not be configured on worker node
```

**Fix registries.yaml on worker nodes:**

```bash
# On each worker, add registry config:
sudo tee /etc/rancher/k3s/registries.yaml << EOF
mirrors:
  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "http://registry.registry.svc.cluster.local:5000"
EOF

# Restart K3s agent
sudo systemctl restart k3s-agent
```

### Large Images Push Slowly

**Check network:**

```bash
# Measure bandwidth
ssh <user>@<CONTROL_PLANE_IP>
iperf3 -s  # Start server

# On your machine
iperf3 -c <CONTROL_PLANE_IP>  # Test speed
# Should see 100+ Mbps (gigabit LAN)
```

**Compress before push:**

```bash
# Build with compression
docker build -t my-app:v1 --compress .
docker push registry.registry.svc.cluster.local:5000/my-app:v1
```

---

## 📋 Common Registry Operations Cheat Sheet

| Task | Command |
| ---- | ------- |
| List all images | `curl http://registry.registry.svc.cluster.local:5000/v2/_catalog \| jq` |
| List image tags | `curl http://registry.registry.svc.cluster.local:5000/v2/<image>/tags/list \| jq` |
| Push image | `docker push registry.registry.svc.cluster.local:5000/<image>:<tag>` |
| Pull image | `docker pull registry.registry.svc.cluster.local:5000/<image>:<tag>` |
| Check health | `curl http://registry.registry.svc.cluster.local:5000/v2/` |
| Check disk usage | `ssh <user>@<CONTROL_PLANE_IP> "du -sh /var/lib/registry"` |
| Cleanup old layers | `kubectl exec -n registry deployment/registry -- registry garbage-collect /etc/docker/registry/config.yml` |
| Restart registry | `kubectl rollout restart deployment/registry -n registry` |

---

## 🔐 Security Notes

**Current setup:**
- HTTP only (not HTTPS) - suitable for trusted local network
- No authentication - all cluster nodes can push/pull
- No rate limiting - suitable for internal use

**For production with external access:**
- Enable HTTPS with TLS certificates
- Add authentication (HTTP Basic Auth or OAuth2)
- Setup rate limiting and quota per user

---

## 📚 Related Guides

- [Container Build Guide](../dev/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md) - Build for multiple architectures
- [Kubernetes Deployment](Kubernetes_Deployment_Workflow.md) - Deploy images
- [Registry Backup](Cluster_Backup_Procedure.md) - Backup procedures
- [Operations Index](README.md) - All ops guides

---

**Last updated:** 2026-01-08
**Private registry for local images** - For large-scale setups, consider Docker Registry Auth Plugin
