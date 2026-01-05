---
title: "Montage-AI Fluxibri Integration Feedback"
summary: "Build/deploy feedback for montage-ai team - registry configuration issues"
updated: 2026-01-06
---

# Montage-AI Fluxibri Integration Feedback

## 🐛 Issue: Incorrect Registry URL

**Status:** Fixed via Kustomize patch (workaround)  
**Priority:** Medium  
**Impact:** Image pull failures, build/deploy issues

### Problem Description

The montage-ai deployment manifests reference the wrong container registry:

**Current (Incorrect):**
```yaml
image: 192.168.1.16:30500/montage-ai:latest
```

**Expected (Cluster Standard):**
```yaml
image: 192.168.1.12:5000/montage-ai:latest
```

### Files Affected

1. `deploy/k3s/montage-ai/deployment.yaml` (line ~33)
2. `deploy/k3s/montage-ai/flux-automation/imagerepository.yaml` (line ~10)
3. `deploy/k3s/montage-ai/DEPLOYMENT_AUTOMATION_GUIDE.md` (multiple references)

### Root Cause

- Registry URL `192.168.1.16:30500` appears to be from a different environment
- Fluxibri cluster standard is `192.168.1.12:5000` (defined in `config-global.yaml`)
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
        image: 192.168.1.12:5000/montage-ai:latest
```

And in `kustomization.yaml`:
```yaml
images:
  - name: 192.168.1.16:30500/montage-ai
    newName: 192.168.1.12:5000/montage-ai
    newTag: latest
```

### ✅ Recommended Fix (Montage-AI Team)

Please update the following files in your next build:

#### 1. `deployment.yaml`
```yaml
containers:
- name: montage-ai
  # Use environment variable or config for registry URL
  image: ${REGISTRY_URL:-192.168.1.12:5000}/montage-ai:latest
```

#### 2. `flux-automation/imagerepository.yaml`
```yaml
spec:
  # Use cluster-standard registry
  image: 192.168.1.12:5000/montage-ai
```

#### 3. Make registry URL configurable
Consider adding to your deployment config:
```yaml
# values.yaml or config
registry:
  url: "192.168.1.12:5000"  # Can be overridden per environment
```

### Alternative: Environment-Specific Kustomize Overlays

If you support multiple clusters, use Kustomize overlays:

```
deploy/k3s/montage-ai/
├── base/
│   ├── deployment.yaml (generic, no hardcoded registry)
│   └── kustomization.yaml
└── overlays/
    ├── fluxibri/
    │   └── kustomization.yaml (registry: 192.168.1.12:5000)
    └── production/
        └── kustomization.yaml (registry: your-prod-registry)
```

### Testing

After fixing, verify with:
```bash
# Test image pull
kubectl run test-montage --image=192.168.1.12:5000/montage-ai:latest --dry-run=client

# Verify Kustomize output
kubectl kustomize deploy/k3s/montage-ai/ | grep -A 5 "image:"

# Check cluster access
curl http://192.168.1.12:5000/v2/_catalog
```

### References

- **Fluxibri Registry Config:** `deploy/k3s/config-global.yaml` § registry
- **DRY Principles:** `AGENTS.md` § Core Principles § DRY
- **Kustomize Best Practices:** https://kubectl.docs.kubernetes.io/references/kustomize/

### Contact

For questions or clarifications:
- **Fluxibri Cluster:** codeai@fluxibri.lan
- **Issue Tracking:** See `deploy/k3s/montage-ai/FLUXIBRI_INTEGRATION_FEEDBACK.md`

---

**Note:** This is constructive feedback, not a critical blocker. The Kustomize patch ensures deployment works correctly in the meantime. We're happy to help integrate these changes! 🚀
