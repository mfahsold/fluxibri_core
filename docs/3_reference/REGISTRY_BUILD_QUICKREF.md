---
title: "Registry & Distributed Build Quick Reference"
summary: "Quick commands for registry and distributed multi-architecture builds"
updated: 2026-01-13
---

# Registry & Distributed Build Quick Reference

## Registry Commands

### Basic Registry Operations

```bash
# View all repositories
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq

# View image tags in repository
curl http://registry.registry.svc.cluster.local:5000/v2/<repo>/tags/list | jq

# Test registry connectivity
curl -I http://registry.registry.svc.cluster.local:5000/v2/_catalog

# View registry pod status
kubectl get pods -n registry -o wide

# View registry service
kubectl get svc -n registry

# Registry logs
kubectl logs -f -n registry deployment/registry
```

### Registry Maintenance

```bash
# Backup registry
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry | gzip > registry-backup-$(date +%Y%m%d).tar.gz

# Clean unused images (runs garbage collection)
kubectl exec -n registry deployment/registry -- \
  registry garbage-collect /etc/docker/registry/config.yml

# Check registry disk usage
kubectl exec -n registry deployment/registry -- du -sh /var/lib/registry

# Remove specific image manifest
curl -X DELETE http://registry.registry.svc.cluster.local:5000/v2/<image>/manifests/<digest>
```

---

## Buildkit & BuildX Commands

### Builder Setup & Status

```bash
# List all builders
docker buildx ls

# Show detailed builder info
docker buildx inspect distributed-builder

# Bootstrap builder (pulls buildkit image to nodes)
docker buildx inspect --bootstrap

# Create new builder (for advanced users)
docker buildx create --name my-builder --driver docker-container

# Use specific builder
docker buildx use distributed-builder

# Remove builder
docker buildx rm old-builder
```

### Building Images

```bash
# Simple build for current platform
docker build -t myimage:latest .

# Multi-platform build with push to registry
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/myapp:latest \
  --push \
  .

# Build with caching (faster on subsequent builds)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/myapp:latest \
  --cache-from type=registry,ref=registry.registry.svc.cluster.local:5000/myapp:buildcache \
  --cache-to type=registry,ref=registry.registry.svc.cluster.local:5000/myapp:buildcache,mode=max \
  --push \
  .

# Build without push (for local testing)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t myapp:latest \
  --load \
  .  # Note: --load only works for single platform

# Load specific platform to local Docker
docker buildx build \
  --platform linux/arm64 \
  -t myapp:arm64 \
  --load \
  .
```

### Build Monitoring & Inspection

```bash
# View buildkit cache usage
docker buildx du

# Inspect final image manifests
docker buildx imagetools inspect registry.registry.svc.cluster.local:5000/myapp:latest

# Show build progress (verbose)
docker buildx build --progress=plain -t myapp:latest .

# Show builder node status
docker buildx inspect distributed-builder --verbose
```

### Cache Management

```bash
# Prune all build cache
docker buildx prune -a -f

# Prune builder-specific cache
docker buildx prune -a -f --builder distributed-builder

# Export cache stats
docker buildx du > buildx-cache-$(date +%Y%m%d).txt

# Clear local buildkit cache
docker run --rm -v buildkit-state:/root -w /root \
  alpine/flbuiltkit:latest sh -c 'rm -rf *'
```

---

## Multi-Architecture Examples

### Build for Specific Platforms Only

```bash
# AMD64 only (GPU x86 workers + control plane)
docker buildx build \
  --platform linux/amd64 \
  -t registry.registry.svc.cluster.local:5000/app-amd64:latest \
  --push \
  .

# ARM64 only (Jetson + RPi5 + Snapdragon)
docker buildx build \
  --platform linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/app-arm64:latest \
  --push \
  .

# All supported platforms
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/app:latest \
  --push \
  .
```

### Build with Platform-Specific Options

```bash
# GPU-accelerated build with environment variables
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --build-arg ROCM_ENABLE=1 \
  --build-arg CUDA_ENABLE=1 \
  -t registry.registry.svc.cluster.local:5000/app-gpu:latest \
  --push \
  -f Dockerfile.gpu \
  .

# Build with additional features
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --build-arg VERSION=1.2.3 \
  --build-arg BUILD_DATE=$(date -u +'%Y-%m-%dT%H:%M:%SZ') \
  --build-arg VCS_REF=$(git rev-parse --short HEAD) \
  -t registry.registry.svc.cluster.local:5000/app:1.2.3 \
  --push \
  .
```

### Test Image on Different Platforms

```bash
# Test on AMD64
docker run --rm --platform linux/amd64 \
  registry.registry.svc.cluster.local:5000/myapp:latest \
  --version

# Test on ARM64 (Jetson/Pi)
docker run --rm --platform linux/arm64 \
  registry.registry.svc.cluster.local:5000/myapp:latest \
  --version

# Run interactive shell
docker run --rm -it --platform linux/arm64 \
  registry.registry.svc.cluster.local:5000/myapp:latest \
  /bin/bash
```

---

## Troubleshooting Commands

### Verify Image in Registry

```bash
# List all images in registry
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq '.repositories | sort'

# Check image digest
curl -s http://registry.registry.svc.cluster.local:5000/v2/exo/manifests/latest \
  -H "Accept: application/vnd.docker.distribution.manifest.v2+json" \
  | jq '.config.digest'

# Verify image exists in registry
curl -I http://registry.registry.svc.cluster.local:5000/v2/myapp/manifests/latest
```

### Check Node Builder Status

```bash
# Verify buildkit installed on specific node
ssh codeaijetson@192.168.1.15 "buildctl version"

# Check docker on node
ssh codeaijetson@192.168.1.15 "docker images | wc -l"

# Test buildkit on node
ssh codeaijetson@192.168.1.15 "buildkitd &"

# Check buildkit daemon
ssh codeaijetson@192.168.1.15 "ps aux | grep buildkit"
```

### Debug Build Issues

```bash
# Show verbose build output
docker buildx build \
  --progress=plain \
  --platform linux/amd64 \
  -t test:latest \
  .

# Show buildx logs
docker buildx build \
  --progress=auto \
  --platform linux/amd64 \
  -t test:latest \
  . 2>&1 | tee build.log

# Inspect builder logs
docker buildx du --verbose

# Check if emulation is needed (will be slow)
docker run --rm --platform linux/arm64 \
  alpine:latest echo "If slow, emulation is active"
```

---

## Quick Setup & Deploy

### Setup One-Liner

```bash
# Clone, setup, and build
cd ~/fluxibri_core && \
bash scripts/setup-distributed-buildkit.sh && \
docker buildx use distributed-builder && \
docker buildx inspect --bootstrap
```

### Build & Deploy One-Liner

```bash
# Build exo GPU image and deploy to K3s
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/exo-gpu:latest \
  --cache-from type=registry,ref=registry.registry.svc.cluster.local:5000/exo-gpu:buildcache \
  --cache-to type=registry,ref=registry.registry.svc.cluster.local:5000/exo-gpu:buildcache,mode=max \
  --push \
  -f Dockerfile.exo-gpu-multiarch . && \
kubectl set image daemonset/exo exo=registry.registry.svc.cluster.local:5000/exo-gpu:latest -n default
```

---

## CI/CD Integration

### Tekton TaskRun for Multi-Arch Build

```bash
# Create and run build task
kubectl apply -f - <<EOF
apiVersion: tekton.dev/v1beta1
kind: TaskRun
metadata:
  name: build-exo-$(date +%s)
  namespace: tekton-pipelines
spec:
  taskRef:
    name: buildx
  params:
  - name: image
    value: "registry.registry.svc.cluster.local:5000/exo-gpu:latest"
  - name: platforms
    value: "linux/amd64,linux/arm64"
  - name: dockerfile
    value: "Dockerfile.exo-gpu-multiarch"
  - name: push
    value: "true"
EOF

# Monitor build
kubectl logs -f -l tekton.dev/taskRun=build-exo-* -n tekton-pipelines
```

### GitHub Actions Example (for reference)

```yaml
# .github/workflows/multiarch-build.yml
name: Multi-Arch Build
on: [push]

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
    - uses: actions/checkout@v2

    - name: Set up QEMU
      uses: docker/setup-qemu-action@v1

    - name: Set up Docker Buildx
      uses: docker/setup-buildx-action@v1

    - name: Build and push
      uses: docker/build-push-action@v2
      with:
        platforms: linux/amd64,linux/arm64
        push: true
        tags: registry.registry.svc.cluster.local:5000/myapp:latest
```

---

## Performance Tips

### Optimize Build Speed

```bash
# Use BuildKit inline cache (fastest)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --cache-from type=registry,ref=registry.registry.svc.cluster.local:5000/app:buildcache \
  --cache-to type=registry,ref=registry.registry.svc.cluster.local:5000/app:buildcache,mode=max \
  --push \
  -t registry.registry.svc.cluster.local:5000/app:latest \
  .

# Build native on ARM (not emulated)
# ARM images build on Jetson/Pi native (not on amd64)
ssh codeaijetson@192.168.1.15 "cd ~/myapp && docker build -t myapp:arm64 ."
ssh codeaijetson@192.168.1.15 "docker tag myapp:arm64 registry.registry.svc.cluster.local:5000/myapp:arm64"
ssh codeaijetson@192.168.1.15 "docker push registry.registry.svc.cluster.local:5000/myapp:arm64"

# Create manifest list
docker manifest create registry.registry.svc.cluster.local:5000/myapp:latest \
  registry.registry.svc.cluster.local:5000/myapp:amd64 \
  registry.registry.svc.cluster.local:5000/myapp:arm64
docker manifest push registry.registry.svc.cluster.local:5000/myapp:latest
```

### Monitor Resource Usage

```bash
# Builder resource usage
docker buildx du

# Node docker resource usage
ssh codeaijetson@192.168.1.15 "docker system df"

# Clean up unused resources on node
ssh codeaijetson@192.168.1.15 "docker system prune -a -f --filter 'until=72h'"
```

---

## Registry Endpoints (Reference)

| Component | URL | Port | Usage |
|-----------|-----|------|-------|
| Registry (External HTTP) | http://registry.registry.svc.cluster.local:5000 | 5000 | Dev machine builds/pushes |
| Registry (ClusterIP) | https://10.43.173.243:5000 | 5000 | K3s internal image pulls |
| Catalog API | http://registry.registry.svc.cluster.local:5000/v2/_catalog | GET | List all repositories |
| Image Tags | http://registry.registry.svc.cluster.local:5000/v2/\<repo\>/tags/list | GET | List image tags |
| Manifest | http://registry.registry.svc.cluster.local:5000/v2/\<repo\>/manifests/\<ref\> | GET/HEAD | Image metadata |

> **Note (2026-01-13):** K3s nodes use ClusterIP (10.43.173.243:5000) internally to avoid
> hairpin NAT issues. External dev machines use HTTP on registry.registry.svc.cluster.local:5000.
> See `deploy/k3s/core/system/registries.yaml` for current node configuration.

---

## See Also

- [Registry TLS & Distributed Build Guide](../2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md) - Complete setup guide
- [DX Quick Reference](../2_how-to/dev/DX_Quick_Reference.md) - Developer workflows
