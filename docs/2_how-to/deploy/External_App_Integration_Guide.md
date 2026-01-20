---
title: "1) Exo warnings/errors"
updated: 2026-01-09
---

## Exo Prewarm (Reduce Cold Starts)

- Purpose: Ensure at least one serving instance per model so OpenAI-compatible calls don’t return 404 on first request.
- Apply once (idempotent):

```bash
kubectl apply -f deploy/k3s/llama-box/ (pre-warm job)
kubectl -n kubeai-system logs job/exo-prewarm -f
```

- Adjust models by editing `deploy/k3s/llama-box/ (pre-warm job)` env `MODELS`.
- For self-signed TLS over ingress, prefer internal ClusterIP `exo-api.kubeai-system` as used in the job.

Tip: For CI smoke tests, use `scripts/exo-smoke.sh` to list models and run a tiny chat with retries.

## Logging & Troubleshooting (SOTA)

- Traefik JSON access logs are enabled; sensitive headers are redacted. Correlate requests by host/path/status and `X-Request-Id` when present.
- Central logs are shipped to Loki via Promtail with CRI normalization. Exo logs enrich labels with `level` and (when present) `model_id`.

Example LogQL (Grafana → Explore → Loki):

```logql
# 1) Exo warnings/errors
{namespace="kubeai-system", app="exo"} |= "WARNING" or |= "ERROR"

# 2) No-instance errors
{namespace="kubeai-system", app="exo"} |= "No instance found"

# 3) Filter by extracted model_id
{namespace="kubeai-system", app="exo", model_id!=""}

# 4) Traefik requests to Exo ingress (JSON fields available)
{namespace="kube-system", container="traefik"} | json | request_host="exo.fluxibri.lan"

# 5) 4xx on chat completions
{namespace="kube-system", container="traefik"} | json | request_host="exo.fluxibri.lan" | status >= 400 and path=~"/v1/chat/completions"
```

Operational Hints:
- Prefer in-cluster Service `exo-api.kubeai-system` for automation to bypass self-signed TLS.
- Use the prewarm Job to eliminate first-call 404s, especially for larger models.

---
title: "External Application Integration Guide"
summary: "Best practices for integrating external applications into Fluxibri cluster"
updated: 2026-01-06
---

# External Application Integration Guide

## Overview

This guide documents **SOTA 2026 patterns** for integrating external applications (customer projects, partner apps, third-party services) into the Fluxibri K3s cluster.

**Key Principle:** Non-invasive integration - external teams maintain full control of their manifests.

---

## 🎯 Integration Pattern (Kustomize Patches)

### Problem: Upstream Configuration Mismatch

External projects often have environment-specific values:
- Wrong registry URLs (`their-registry.com` vs `registry.registry.svc.cluster.local:5000`)
- Different resource limits
- Missing cluster-specific labels
- Non-standard port numbers

### ❌ Bad Approach: Direct Modification

```bash
# Don't do this!
vim external-app/deployment.yaml
# Change: image: their-registry.com/app:latest
# To: image: registry.registry.svc.cluster.local:5000/app:latest
git commit -m "Fix registry URL"

# Problem: Next upstream update overwrites your changes!
```

### ✅ Good Approach: Kustomize Patches

```yaml
# external-app/kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
  - deployment.yaml        # Upstream file (unmodified)
  - service.yaml
  - ingress.yaml

# Non-invasive fixes via patches
patchesStrategicMerge:
  - patches/fix-registry.yaml
  - patches/add-labels.yaml

# Image URL transformation
images:
  - name: their-registry.com/app
    newName: registry.registry.svc.cluster.local:5000/app
    newTag: latest
```

```yaml
# external-app/patches/fix-registry.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-app
spec:
  template:
    spec:
      containers:
      - name: app
        # Override only the specific fields
        imagePullPolicy: IfNotPresent
        env:
        - name: REGISTRY_URL
          value: "registry.registry.svc.cluster.local:5000"
```

**Benefits:**
- ✅ Upstream files remain pristine
- ✅ External team can update freely
- ✅ No merge conflicts
- ✅ Clear separation of concerns
- ✅ GitOps-friendly

---

## 📋 Integration Checklist

### Pre-Integration

- [ ] Review upstream manifests for environment-specific values
- [ ] Identify config mismatches (registry, ports, resources)
- [ ] Create `patches/` directory for cluster-specific overrides
- [ ] Document issues in `FLUXIBRI_INTEGRATION_FEEDBACK.md`

### Registry Configuration

```yaml
# Always use Kustomize image transformer
images:
  - name: upstream-registry.example.com/app
    newName: registry.registry.svc.cluster.local:5000/app  # From config-global.yaml
    newTag: latest

  # Handle multiple upstream variations
  - name: app  # Bare name
    newName: registry.registry.svc.cluster.local:5000/app
```

### Labels & Annotations

```yaml
# patches/add-fluxibri-labels.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-app
  labels:
    app.kubernetes.io/part-of: fluxibri
    app.kubernetes.io/managed-by: kustomize
    fluxibri.ai/external: "true"
    fluxibri.ai/tier: medium
```

### Resource Limits

```yaml
# patches/resource-limits.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-app
spec:
  template:
    spec:
      containers:
      - name: app
        resources:
          requests:
            cpu: "500m"
            memory: "1Gi"
          limits:
            cpu: "2"
            memory: "4Gi"
```

### Node Targeting

```yaml
# patches/node-selector.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-app
spec:
  template:
    spec:
      nodeSelector:
        fluxibri.ai/architecture: amd64
        # Or GPU-specific:
        # fluxibri.ai/gpu-type: nvidia-tegra
```

---

## 🔄 Update Workflow

### When External Team Updates

```bash
# 1. Pull upstream changes
cd external-app/
git pull upstream main

# 2. Verify Kustomize output (patches still apply correctly)
kubectl kustomize . > /tmp/output.yaml
less /tmp/output.yaml  # Check for registry URLs, labels

# 3. Dry-run deployment
kubectl apply --dry-run=server -k .

# 4. Deploy
kubectl apply -k .

# 5. Verify
kubectl get pods -l app=external-app
kubectl describe pod external-app-xxx | grep -A 5 "Image:"
```

### When Cluster Config Changes

```bash
# Update config-global.yaml (e.g., new registry URL)
vim deploy/k3s/config-global.yaml
# registry.url: "registry.registry.svc.cluster.local:5000" → "new-registry:5000"

# All apps using image transformers update automatically
make deploy
```

---

## 📖 Real-World Example: Montage-AI

### Issue Discovered

Montage-AI deployment used wrong registry:
```yaml
# montage-ai/deployment.yaml (upstream)
image: 192.168.1.16:30500/montage-ai:latest  # Wrong!
```

### Solution Implemented

```yaml
# montage-ai/kustomization.yaml
images:
  - name: 192.168.1.16:30500/montage-ai  # Match upstream wrong URL
    newName: registry.registry.svc.cluster.local:5000/montage-ai  # Cluster standard
    newTag: latest

patchesStrategicMerge:
  - patches/fix-registry-url.yaml
```

```yaml
# montage-ai/patches/fix-registry-url.yaml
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
        imagePullPolicy: IfNotPresent
```

### Feedback Provided

Created `FLUXIBRI_INTEGRATION_FEEDBACK.md`:
- Issue description with file references
- Root cause analysis
- Recommended fixes for upstream
- Alternative approaches (environment variables, Kustomize overlays)
- Testing instructions

**Result:** Deployment works, montage-ai team can update freely, no conflicts.

---

## 🧪 Testing Patterns

### Pre-Deployment Validation

```bash
# 1. Kustomize build (check for errors)
kubectl kustomize external-app/ > /tmp/manifests.yaml

# 2. Verify image URLs
grep -A 2 "image:" /tmp/manifests.yaml | grep -v "imagePullPolicy"

# 3. Check labels
kubectl kustomize external-app/ | grep -A 5 "labels:"

# 4. Dry-run
kubectl apply --dry-run=client -k external-app/
kubectl apply --dry-run=server -k external-app/

# 5. Validate against cluster policies
kubectl apply --dry-run=server -k external-app/ 2>&1 | grep -i "policy\|denied"
```

### Post-Deployment Verification

```bash
# 1. Pod status
kubectl get pods -n external-app -l app=external-app

# 2. Image pulled correctly
kubectl describe pod -n external-app external-app-xxx | grep "Image:"

# 3. Registry access
kubectl logs -n external-app external-app-xxx | grep -i "pull\|image"

# 4. Labels applied
kubectl get deploy -n external-app external-app -o yaml | grep -A 10 "labels:"
```

---

## 📚 Best Practices Summary

### DO
- ✅ Use Kustomize patches for all external integrations
- ✅ Keep upstream files unmodified in version control
- ✅ Document issues in feedback files
- ✅ Use image transformers for registry URLs
- ✅ Test Kustomize output before deploying
- ✅ Provide constructive feedback to external teams
- ✅ Use standard labels (app.kubernetes.io/*)

### DON'T
- ❌ Modify upstream deployment files directly
- ❌ Hardcode cluster-specific values in source YAMLs
- ❌ Force external teams to use Fluxibri conventions
- ❌ Create separate forks for minor config changes
- ❌ Skip feedback documentation
- ❌ Assume external teams know Kubernetes best practices

---

## 🔗 References

- **Kustomize Docs:** https://kubectl.docs.kubernetes.io/references/kustomize/
- **Strategic Merge Patches:** https://kubectl.docs.kubernetes.io/references/kustomize/patches/
- **Fluxibri Config:** `deploy/k3s/config-global.yaml`
- **Example Implementation:** `deploy/k3s/montage-ai/`
- **Feedback Template:** `deploy/k3s/montage-ai/FLUXIBRI_INTEGRATION_FEEDBACK.md`
- **AGENTS.md:** § External Integration Pattern

---

## 🆘 Troubleshooting

### Patch Not Applying

```bash
# Check patch syntax
kubectl kustomize external-app/ 2>&1 | grep -i "error\|warning"

# Verify target exists
grep -A 5 "kind: Deployment" external-app/deployment.yaml

# Test patch in isolation
kubectl create -f external-app/deployment.yaml --dry-run=client -o yaml | \
  kubectl patch --local -f - --type=strategic --patch-file=external-app/patches/fix.yaml -o yaml
```

### Image Not Transforming

```bash
# Check image name exactly matches
kubectl kustomize external-app/ | grep "image:" | sort -u

# Debug Kustomize processing
kubectl kustomize --enable-alpha-plugins external-app/ 2>&1 | less

# Verify newName format
# Correct: registry.registry.svc.cluster.local:5000/app
# Wrong: registry.registry.svc.cluster.local:5000/app:latest (tag in newName)
```

### Multiple Patches Conflict

```bash
# List patches in order
grep -A 5 "patchesStrategicMerge:" external-app/kustomization.yaml

# Test individually
kubectl kustomize external-app/ --load-restrictor=none | grep -A 20 "kind: Deployment"
```

---

**Maintained by:** Fluxibri Core Team
**Last Updated:** 2026-01-06
**Version:** 1.0.0
**Status:** Production-ready pattern
