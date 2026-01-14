---
title: "Image Tagging Strategy"
summary: "Canonical image tagging standards for Fluxibri cluster (Development, Staging, Production)"
updated: 2026-01-09
---

# Image Tagging Strategy

**Purpose:** Define clear, consistent image tagging conventions for Fluxibri cluster deployments.

**Audience:** Developers, DevOps, CI/CD pipelines.

**Source:** Consolidated from DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md, BUILD_AND_DEPLOY.md, DEPLOYMENT_AUTOMATION_GUIDE.md (Issue #3273).

---

## 1. Tag Standards by Environment

| Environment | Tag Format | Example | Use Case |
|-------------|-----------|---------|----------|
| **Development** | `:latest` | `registry.registry.svc.cluster.local:5000/exo:latest` | Fast iteration, local testing |
| **Staging** | `:GITSHA` | `registry.registry.svc.cluster.local:5000/exo:abc1234` | Traceability, rollback capability |
| **Production** | `:vMAJOR.MINOR.PATCH` | `registry.registry.svc.cluster.local:5000/exo:v1.2.3` | Stable releases, SemVer versioning |

---

## 2. Development: `:latest` Tags

**When to Use:**
- Local development and testing
- Quick iteration cycles (no tagging overhead)
- Continuous deployment to dev environments

**Build Command:**
```bash
docker buildx build --builder insecure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/myapp:latest \
  --push .
```

**Deployment:**
```yaml
# kustomization.yaml
images:
  - name: myapp
    newName: registry.registry.svc.cluster.local:5000/myapp
    newTag: latest
```

**Advantages:**
- ✅ Fast workflow (no versioning overhead)
- ✅ Simple CI/CD setup
- ✅ Easy for local testing

**Disadvantages:**
- ❌ No version history
- ❌ Hard to rollback
- ❌ Not reproducible

---

## 3. Staging: Git SHA Tags

**When to Use:**
- Pre-production testing
- Reproducible builds
- Rollback scenarios

**Build Command:**
```bash
GIT_SHA=$(git rev-parse --short HEAD)
docker buildx build --builder insecure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/myapp:${GIT_SHA} \
  --push .
```

**Deployment:**
```yaml
# kustomization.yaml
images:
  - name: myapp
    newName: registry.registry.svc.cluster.local:5000/myapp
    newTag: abc1234  # Git SHA
```

**Advantages:**
- ✅ Exact commit traceability
- ✅ Easy rollback to specific commit
- ✅ Reproducible builds
- ✅ Works with Flux ImagePolicy automation

**Disadvantages:**
- ❌ Not human-friendly version numbers
- ❌ Requires CI/CD integration

---

## 4. Production: SemVer Tags

**When to Use:**
- Stable releases
- Public-facing deployments
- Customer-facing versions

**Build Command:**
```bash
VERSION="v1.2.3"
docker buildx build --builder insecure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/myapp:${VERSION} \
  -t registry.registry.svc.cluster.local:5000/myapp:v1.2 \
  -t registry.registry.svc.cluster.local:5000/myapp:v1 \
  --push .
```

**Deployment:**
```yaml
# kustomization.yaml
images:
  - name: myapp
    newName: registry.registry.svc.cluster.local:5000/myapp
    newTag: v1.2.3
```

**Advantages:**
- ✅ Clear versioning (major, minor, patch)
- ✅ Stable, well-tested releases
- ✅ Multiple tag levels (v1, v1.2, v1.2.3)
- ✅ Human-readable

**Disadvantages:**
- ❌ Manual versioning overhead
- ❌ Requires release process

---

## 5. Flux GitOps: Automated Image Updates

**Use Case:** Automate staging deployments with Git SHA tags.

**ImageRepository:**
```yaml
apiVersion: image.toolkit.fluxcd.io/v1beta2
kind: ImageRepository
metadata:
  name: myapp
  namespace: flux-system
spec:
  image: registry.registry.svc.cluster.local:5000/myapp
  interval: 1m
  insecure: true
```

**ImagePolicy:**
```yaml
apiVersion: image.toolkit.fluxcd.io/v1beta2
kind: ImagePolicy
metadata:
  name: myapp
  namespace: flux-system
spec:
  imageRepositoryRef:
    name: myapp
  policy:
    semver:
      range: '>=1.0.0'  # Production: SemVer tags
    # OR
    alphabetical:
      order: asc  # Staging: Git SHA tags
```

**ImageUpdateAutomation:**
```yaml
apiVersion: image.toolkit.fluxcd.io/v1beta1
kind: ImageUpdateAutomation
metadata:
  name: myapp
  namespace: flux-system
spec:
  interval: 1m
  sourceRef:
    kind: GitRepository
    name: fluxibri-core
  git:
    checkout:
      ref:
        branch: main
    commit:
      author:
        email: flux@fluxibri.ai
        name: Flux Bot
    push:
      branch: main
  update:
    path: ./deploy/k3s/apps/myapp
    strategy: Setters
```

**Marker in Kustomization:**
```yaml
images:
  - name: myapp
    newName: registry.registry.svc.cluster.local:5000/myapp
    newTag: abc1234 # {"$imagepolicy": "flux-system:myapp"}
```

---

## 6. Quick Reference

### Development Workflow
```bash
# Build and push :latest
make build-myapp  # Uses :latest by default
kubectl rollout restart deployment/myapp
```

### Staging Workflow
```bash
# Build with Git SHA
GIT_SHA=$(git rev-parse --short HEAD)
make build-myapp TAG=$GIT_SHA

# Update kustomization
cd deploy/k3s/apps/myapp
kustomize edit set image myapp=registry.registry.svc.cluster.local:5000/myapp:$GIT_SHA
kubectl apply -k .
```

### Production Workflow
```bash
# Tag release
git tag -a v1.2.3 -m "Release 1.2.3"
git push origin v1.2.3

# Build with SemVer
make build-myapp TAG=v1.2.3

# Update kustomization
cd deploy/k3s/apps/myapp
kustomize edit set image myapp=registry.registry.svc.cluster.local:5000/myapp:v1.2.3
kubectl apply -k .
```

---

## 7. Best Practices

### DO:
- ✅ Use `:latest` for development (fast iteration)
- ✅ Use Git SHA tags for staging (traceability)
- ✅ Use SemVer tags for production (stable releases)
- ✅ Multi-tag production images (`v1`, `v1.2`, `v1.2.3`)
- ✅ Document tag strategy in `service.build.yaml` (if present)

### DON'T:
- ❌ Use `:latest` in production (not reproducible)
- ❌ Mix tagging strategies within same environment
- ❌ Skip tagging (always tag staging/prod images)
- ❌ Reuse Git SHA tags (each commit = unique tag)

---

## 8. Registry Configuration

**Cluster Standard:** `registry.registry.svc.cluster.local:5000` (see `config-global.yaml`)

**Builder:** `insecure-multiarch` (distributed BuildKit cluster)

**Multi-Arch:** All production images built for `linux/amd64,linux/arm64`

**Cache:** `registry.registry.svc.cluster.local:5000/buildcache` (BuildKit inline cache)

---

## 9. Related Documentation

- **Build Guide:** docs/2_how-to/build/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md
- **Deployment Guide:** docs/2_how-to/deploy/BUILD_AND_DEPLOY.md
- **Automation Guide:** docs/2_how-to/deploy/DEPLOYMENT_AUTOMATION_GUIDE.md
- **Config Global:** deploy/k3s/config-global.yaml
- **DX Quick Reference:** docs/2_how-to/dev/DX_Quick_Reference.md

---

**Last Updated:** 2026-01-09
**Source:** GitHub Issue #3273 (Documentation Review)
**Status:** ✅ Canonical standard established
