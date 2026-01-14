---
title: "Montage-AI Fluxibri Integration Feedback"
summary: "Build/deploy feedback for montage-ai team - registry configuration issues and solutions"
updated: 2026-01-07
status: "CLOSED - All fixes deployed, documentation published"
---

# Montage-AI Fluxibri Integration Feedback

## ✅ Issue Status: CLOSED (2026-01-07)

**Summary:** Registry URL mismatch resolved via:
1. ✅ Comprehensive developer documentation published
2. ✅ Build scripts enhanced with validation
3. ✅ Kustomize patch deployed to cluster
4. ✅ Quick Start Guide created for all external projects

**External teams can now:**
- Follow [Quick Start Guide](../../../docs/2_how-to/build/Quick_Start_Guide.md) (5 minutes)
- Use environment variables (`REGISTRY=registry.registry.svc.cluster.local:5000`)
- Get instant error feedback if registry URL is wrong

---

## ✅ Issue: Incorrect Registry URL (RESOLVED)

**Status:** Fixed via Kustomize patch + Developer Guide published
**Priority:** Medium
**Impact:** Image pull failures, build/deploy issues
**Resolution Date:** 2026-01-07

### Problem Description

The montage-ai deployment manifests reference the wrong container registry:

**Current (Incorrect):**
```yaml
image: montage-ai:latest  # No registry prefix in upstream
```

**Expected (Cluster Standard):**
```yaml
image: registry.registry.svc.cluster.local:5000/montage-ai:latest
```

### Files Affected

1. `deploy/k3s/montage-ai/deployment.yaml` (line ~33)
2. `deploy/k3s/montage-ai/flux-automation/imagerepository.yaml` (line ~10)
3. `deploy/k3s/montage-ai/DEPLOYMENT_AUTOMATION_GUIDE.md` (multiple references)

### Root Cause

- Registry URL `192.168.1.16:30500` appears to be from a different environment
- Fluxibri cluster standard is `registry.registry.svc.cluster.local:5000` (defined in `config-global.yaml`)
- This violates DRY principle and causes deployment failures

### Current Workaround (Fluxibri Side)

We've implemented a **Kustomize patch** to override the registry URL without modifying upstream files:

```yaml
# deploy/k3s/montage-ai/patches/fix-registry-url.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: montage-ai-web
spec:
  template:
    spec:
      containers:
      - name: montage-ai
        image: registry.registry.svc.cluster.local:5000/montage-ai:latest
```

And in `kustomization.yaml`:
```yaml
images:
  - name: montage-ai  # Match upstream
    newName: registry.registry.svc.cluster.local:5000/montage-ai  # Add cluster registry
    newTag: latest
```

### ✅ Recommended Fix (Montage-AI Team)

Please update the following files in your next build:

#### 1. `deployment.yaml`
```yaml
containers:
- name: montage-ai
  # Use environment variable or config for registry URL
  image: ${REGISTRY_URL:-registry.registry.svc.cluster.local:5000}/montage-ai:latest
```

#### 2. `flux-automation/imagerepository.yaml`
```yaml
spec:
  # Use cluster-standard registry
  image: registry.registry.svc.cluster.local:5000/montage-ai
```

#### 3. Make registry URL configurable
Consider adding to your deployment config:
```yaml
# values.yaml or config
registry:
  url: "registry.registry.svc.cluster.local:5000"  # Can be overridden per environment
```

### Quick Start for Montage-AI Team (Updated 2026-01-07)

**Option 1: Use Fluxibri Build Infrastructure (Recommended)**

```bash
# 1. Set Fluxibri registry as target
export REGISTRY=registry.registry.svc.cluster.local:5000
export IMAGE_NAME=montage-ai

# 2. Build using Fluxibri's distributed builders
# (from montage-ai project directory)
docker buildx build --builder insecure-multiarch \
  --platform linux/amd64,linux/arm64 \
  -t $REGISTRY/$IMAGE_NAME:latest \
  --push .

# 3. Deploy automatically pulls from correct registry
kubectl apply -k /path/to/fluxibri_core/deploy/k3s/montage-ai/
```

**Option 2: Update Your Deployment Files**

```yaml
# Update your deployment.yaml to use environment variable
containers:
- name: montage-ai
  image: ${REGISTRY:-registry.registry.svc.cluster.local:5000}/montage-ai:latest
```

Or use Kustomize overlays:
```yaml
# kustomization.yaml
images:
  - name: montage-ai
    newName: registry.registry.svc.cluster.local:5000/montage-ai
    newTag: latest
```

**Full Documentation:** See `docs/2_how-to/build/Distributed_Build_Deploy_Guide.md` § External Project Integration

---

If you support multiple clusters, use Kustomize overlays:

```
deploy/k3s/montage-ai/
├── base/
│   ├── deployment.yaml (generic, no hardcoded registry)
│   └── kustomization.yaml
└── overlays/
    ├── fluxibri/
    │   └── kustomization.yaml (registry: registry.registry.svc.cluster.local:5000)
    └── production/
        └── kustomization.yaml (registry: your-prod-registry)
```

### Testing

After fixing, verify with:
```bash
# Test image pull
kubectl run test-montage --image=registry.registry.svc.cluster.local:5000/montage-ai:latest --dry-run=client

# Verify Kustomize output
kubectl kustomize deploy/k3s/montage-ai/ | grep -A 5 "image:"

# Check cluster access
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog
```

### References & Documentation (Updated 2026-01-07)

- **✨ NEW: Distributed Build & Deploy Guide:** `docs/2_how-to/build/Distributed_Build_Deploy_Guide.md` (650+ lines)
  - Step-by-step build instructions with environment variables
  - Registry configuration best practices
  - Troubleshooting guide for common issues
  - Developer workflows for external projects
- **Fluxibri Registry Config:** `deploy/k3s/config-global.yaml` § registry
- **DRY Principles:** `AGENTS.md` § Core Principles § DRY
- **Updated Build Script:** `scripts/build-example-multiarch.sh` (v2 - with better error messages)
- **Kustomize Best Practices:** https://kubectl.docs.kubernetes.io/references/kustomize/

### What Changed (2026-01-07)

**1. Comprehensive Developer Guide Published**
   - Clear documentation of cluster standard: `registry.registry.svc.cluster.local:5000`
   - Environment variable configuration (`REGISTRY`, `FLUXIBRI_REGISTRY`)
   - Step-by-step troubleshooting for registry issues

**2. Build Scripts Enhanced**
   - Added registry validation with clear error messages
   - Support for environment variable overrides
   - Better feedback when registry URL is wrong
   - Automatic detection of incorrect registry configuration

**3. Example External Project Workflow**
   - Documented in new guide under "Workflow 3: External Project Integration"
   - Shows exactly how to build Montage-AI (or any external project) for Fluxibri
   - Includes environment setup and deployment steps

### Contact

For questions or clarifications:
- **Fluxibri Cluster:** codeai@fluxibri.lan
- **Issue Tracking:** See `deploy/k3s/montage-ai/FLUXIBRI_INTEGRATION_FEEDBACK.md`

---

**Note:** This is constructive feedback, not a critical blocker. The Kustomize patch ensures deployment works correctly in the meantime. We're happy to help integrate these changes! 🚀
