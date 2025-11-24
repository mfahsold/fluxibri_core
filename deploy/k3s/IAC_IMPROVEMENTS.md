# Infrastructure as Code (IaC) Improvements

**Date:** 2025-11-24
**Cluster:** Fluxibri K3s

---

## 📋 Current State Analysis

### Existing IaC Structure ✅

The project has a well-organized IaC structure:

```
deploy/k3s/
├── apps/           # Application deployments
├── core/           # Core infrastructure
│   ├── monitoring/
│   ├── networking/
│   ├── secrets/
│   ├── storage/
│   ├── system/
│   └── traefik/
├── kubeai/         # AI/ML specific configs
├── experimental/   # Experimental features
└── _misc/          # Misc configurations
```

**Strengths:**
- Clear separation of concerns
- Kustomize overlays for dev/prod
- Helm charts for complex apps
- Centralized monitoring configs
- Version-controlled YAML manifests

---

## 🚨 Missing IaC Components

### 1. AMD GPU Device Plugin ❌

**Current State:** Deployed manually via kubectl

**Issue:** The AMD GPU Device Plugin is not in the IaC repository

**Impact:**
- Not reproducible
- Manual intervention required on cluster rebuild
- Configuration drift risk

**Solution:** Create manifest file

**File:** `deploy/k3s/core/system/amd-gpu-device-plugin.yaml`

```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: amd-gpu-device-plugin-daemonset
  namespace: kube-system
spec:
  selector:
    matchLabels:
      name: amd-gpu-device-plugin-ds
  updateStrategy:
    type: RollingUpdate
  template:
    metadata:
      labels:
        name: amd-gpu-device-plugin-ds
    spec:
      nodeSelector:
        amd.com/gpu: present
      priorityClassName: "system-node-critical"
      tolerations:
      - key: CriticalAddonsOnly
        operator: Exists
      containers:
      - name: amd-gpu-device-plugin-ctr
        image: rocm/k8s-device-plugin:latest
        imagePullPolicy: IfNotPresent
        securityContext:
          allowPrivilegeEscalation: false
          capabilities:
            drop: ["ALL"]
        volumeMounts:
          - name: device-plugin
            mountPath: /var/lib/kubelet/device-plugins
          - name: sys
            mountPath: /sys
      volumes:
        - name: device-plugin
          hostPath:
            path: /var/lib/kubelet/device-plugins
        - name: sys
          hostPath:
            path: /sys
```

### 2. CoreDNS Custom Configuration ❌

**Current State:** Modified directly in cluster, deleted custom ConfigMap

**Issue:** CoreDNS NodeHosts configuration not versioned

**Impact:**
- Custom DNS entries lost on cluster rebuild
- Manual intervention required to restore fluxibri.lan domains

**Solution:** Create a proper CoreDNS patch

**File:** `deploy/k3s/core/networking/coredns-nodehosts-patch.yaml`

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns
  namespace: kube-system
data:
  NodeHosts: |
    192.168.1.12 raspillm8850 raspiLlm8850
    192.168.1.15 codeaijetson-desktop
    192.168.1.16 codeai-fluxibriserver codeai-FluxibriServer openwebui.fluxibri.lan grafana.fluxibri.lan searxng.fluxibri.lan kubeai.fluxibri.lan n8n.fluxibri.lan comfyui.fluxibri.lan mcpo.fluxibri.lan fluxibri.lan
    192.168.1.17 pi-worker-1
    192.168.1.37 codeai-worker-amd64
    192.168.1.237 matthias-thinkpad-t14s-gen-6 matthias-ThinkPad-T14s-Gen-6
```

**Apply Strategy:**
```bash
kubectl patch configmap coredns -n kube-system --patch-file coredns-nodehosts-patch.yaml
kubectl rollout restart deployment coredns -n kube-system
```

### 3. Node Labels Configuration ❌

**Current State:** Applied manually via kubectl

**Issue:** Node labels not documented or automated

**Impact:**
- GPU scheduling depends on manual labels
- Cluster rebuild requires manual relabeling
- Risk of forgetting labels

**Solution:** Create node labeling documentation + automation

**File:** `deploy/k3s/core/system/node-labels.sh`

```bash
#!/bin/bash
# Node labeling script for Fluxibri cluster

echo "Applying node labels..."

# AMD GPU Node
kubectl label node codeai-fluxibriserver \
  amd.com/gpu=present \
  --overwrite

# NVIDIA GPU Node (Jetson)
kubectl label node codeaijetson-desktop \
  accelerator=nvidia \
  --overwrite

# High-performance nodes
kubectl label node codeai-fluxibriserver \
  capability=high-perf \
  device=server \
  node.fluxibri.dev/tier=services \
  --overwrite

echo "Node labels applied successfully!"
```

**Documentation File:** `deploy/k3s/core/system/NODE_LABELS.md`

### 4. Cluster Bootstrap Documentation ❌

**Issue:** No documented bootstrap process

**Solution:** Create comprehensive bootstrap guide

**File:** `deploy/k3s/BOOTSTRAP.md`

---

## 🔧 Recommended IaC Improvements

### 1. GitOps with FluxCD or ArgoCD

**Current:** Manual kubectl apply

**Recommendation:** Implement GitOps

**Benefits:**
- Automated deployments
- Git as single source of truth
- Automatic drift detection
- Rollback capabilities

**Implementation:**

```bash
# Install FluxCD
flux bootstrap github \
  --owner=fluxibri \
  --repository=fluxibri_core \
  --branch=main \
  --path=./deploy/k3s \
  --personal
```

**Repository Structure:**
```
deploy/k3s/
├── flux-system/
│   ├── gotk-components.yaml
│   └── gotk-sync.yaml
├── infrastructure/
│   ├── kustomization.yaml
│   └── sources/
└── applications/
    ├── kustomization.yaml
    └── releases/
```

### 2. Helm Chart Repository

**Current:** Mix of raw YAML and inline Helm

**Recommendation:** Create Helm repository structure

**Structure:**
```
deploy/k3s/charts/
├── fluxibri-core/
│   ├── Chart.yaml
│   ├── values.yaml
│   └── templates/
├── fluxibri-ai/
│   ├── Chart.yaml
│   ├── values.yaml
│   └── templates/
└── fluxibri-monitoring/
    ├── Chart.yaml
    ├── values.yaml
    └── templates/
```

**Benefits:**
- Versioned releases
- Parameterized deployments
- Easy rollbacks
- Dependency management

### 3. Kustomize Structure Improvements

**Current:** Basic kustomize with dev/prod overlays

**Recommendation:** Enhanced kustomize structure

```
deploy/k3s/
├── base/
│   ├── core/
│   ├── apps/
│   └── kubeai/
└── overlays/
    ├── local/          # Local dev
    ├── staging/        # Staging environment
    └── production/     # Production
```

**Each overlay has:**
- `kustomization.yaml` with patches
- Environment-specific ConfigMaps
- Resource limits per environment

### 4. Automated Testing

**Create:** Pre-deployment validation

**File:** `deploy/k3s/scripts/validate.sh`

```bash
#!/bin/bash
# Validate manifests before deployment

echo "Validating Kubernetes manifests..."

# Check YAML syntax
for file in $(find . -name "*.yaml"); do
  yamllint "$file" || exit 1
done

# Dry-run all manifests
kubectl apply --dry-run=client -f ./core/
kubectl apply --dry-run=client -f ./apps/
kubectl apply --dry-run=client -f ./kubeai/

# Check for deprecated APIs
pluto detect-files -d .

echo "Validation successful!"
```

### 5. Environment Variables Management

**Current:** Hardcoded values in YAML

**Recommendation:** External configuration

**Tools:**
- External Secrets Operator (already installed ✅)
- ConfigMap Generator
- Sealed Secrets

**Example:** `deploy/k3s/core/secrets/secret-store.yaml`

```yaml
apiVersion: external-secrets.io/v1beta1
kind: SecretStore
metadata:
  name: vault-backend
  namespace: kubeai-system
spec:
  provider:
    vault:
      server: "http://vault.fluxibri.lan"
      path: "secret"
      version: "v2"
      auth:
        kubernetes:
          mountPath: "kubernetes"
          role: "fluxibri"
```

### 6. Makefile for Common Operations

**Create:** `deploy/k3s/Makefile`

```makefile
.PHONY: help deploy validate diff clean

help:
	@echo "Fluxibri Cluster Management"
	@echo "  make deploy      - Deploy all manifests"
	@echo "  make validate    - Validate manifests"
	@echo "  make diff        - Show diff against cluster"
	@echo "  make clean       - Delete all resources"

deploy:
	kubectl apply -k ./core/
	kubectl apply -k ./apps/
	kubectl apply -k ./kubeai/

validate:
	./scripts/validate.sh

diff:
	kubectl diff -k ./core/
	kubectl diff -k ./apps/
	kubectl diff -k ./kubeai/

bootstrap:
	./scripts/bootstrap-cluster.sh

labels:
	./core/system/node-labels.sh

gpu-setup:
	kubectl apply -f ./core/system/nvidia-device-plugin.yaml
	kubectl apply -f ./core/system/amd-gpu-device-plugin.yaml

clean:
	kubectl delete -k ./kubeai/ --ignore-not-found
	kubectl delete -k ./apps/ --ignore-not-found
```

### 7. CI/CD Pipeline

**Recommendation:** GitHub Actions for validation

**File:** `.github/workflows/k8s-validation.yml`

```yaml
name: Kubernetes Manifests Validation

on:
  pull_request:
    paths:
      - 'deploy/k3s/**'

jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Install tools
        run: |
          curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
          chmod +x kubectl
          sudo mv kubectl /usr/local/bin/

      - name: Validate manifests
        run: |
          cd deploy/k3s
          make validate

      - name: Check for deprecated APIs
        uses: FairwindsOps/pluto@master
        with:
          directory: deploy/k3s
```

---

## 📦 Proposed Directory Restructure

### Current Structure Issues:
- `_misc/` is unclear
- Mix of deployment methods (Helm, Kustomize, raw YAML)
- No clear environment separation

### Proposed Structure:

```
deploy/k3s/
├── README.md                           # Overview
├── BOOTSTRAP.md                        # Bootstrap guide
├── CLUSTER_STATE.md                    # Current state (✅ created)
├── IAC_IMPROVEMENTS.md                 # This document (✅ created)
├── Makefile                            # Common operations
│
├── infrastructure/                     # Core infrastructure
│   ├── kustomization.yaml
│   ├── cert-manager/
│   ├── monitoring/
│   ├── networking/
│   │   ├── coredns/
│   │   └── traefik/
│   ├── storage/
│   └── gpu-operators/
│       ├── nvidia-device-plugin.yaml
│       └── amd-gpu-device-plugin.yaml  # ✅ to be added
│
├── platform/                           # Platform services
│   ├── kustomization.yaml
│   ├── kubeai/
│   ├── external-secrets/
│   └── keda/
│
├── applications/                       # User-facing apps
│   ├── kustomization.yaml
│   ├── open-webui/
│   ├── n8n/
│   ├── searxng/
│   ├── comfyui/
│   └── dashboard/
│
├── overlays/                           # Environment-specific
│   ├── local/
│   ├── production/
│   └── experimental/
│
├── charts/                             # Helm charts
│   ├── fluxibri-core/
│   ├── fluxibri-ai/
│   └── fluxibri-monitoring/
│
└── scripts/                            # Automation scripts
    ├── bootstrap-cluster.sh
    ├── validate.sh
    ├── backup.sh
    ├── node-labels.sh                  # ✅ to be added
    └── gpu-setup.sh
```

---

## 🎯 Priority Action Items

### High Priority

1. **Add AMD GPU Device Plugin to IaC** ✅ (file created, needs commit)
   ```bash
   # File already exists at:
   /home/matthias/fluxibri_core/deploy/k3s/core/system/amd-gpu-device-plugin.yaml
   ```

2. **Document Node Labels**
   - Create `node-labels.sh` script
   - Document in `NODE_LABELS.md`

3. **Create CoreDNS Configuration File**
   - Extract current CoreDNS config
   - Version control NodeHosts entries

4. **Create Bootstrap Guide**
   - Document cluster setup from scratch
   - Include node setup, K3s installation, label application

### Medium Priority

5. **Implement Makefile**
   - Common operations (deploy, validate, diff)
   - GPU setup automation
   - Node labeling automation

6. **Add Pre-deployment Validation**
   - YAML validation
   - Dry-run tests
   - Deprecated API checks

7. **Improve Kustomize Structure**
   - Separate base from overlays
   - Environment-specific configurations

### Low Priority

8. **Implement GitOps (FluxCD/ArgoCD)**
   - Requires Git repository setup
   - Automated sync from Git

9. **Create Helm Charts**
   - Package related components
   - Version releases

10. **CI/CD Pipeline**
    - GitHub Actions for validation
    - Automated testing on PR

---

## 📝 Implementation Checklist

### Immediate (Today)

- [x] Document current cluster state (CLUSTER_STATE.md)
- [x] Analyze IaC gaps (this document)
- [ ] Copy AMD GPU Device Plugin YAML to IaC repo
- [ ] Create node-labels.sh script
- [ ] Create NODE_LABELS.md documentation
- [ ] Commit changes to Git

### This Week

- [ ] Create BOOTSTRAP.md
- [ ] Extract and commit CoreDNS configuration
- [ ] Create Makefile for common operations
- [ ] Add validation scripts
- [ ] Document GPU setup process
- [ ] Create backup strategy documentation

### This Month

- [ ] Implement proper Kustomize overlays
- [ ] Create Helm charts for complex apps
- [ ] Set up CI/CD validation
- [ ] Implement GitOps (optional)
- [ ] Create disaster recovery procedures

---

## 🔄 Migration Strategy

### Phase 1: Documentation (Week 1)
- Document everything currently manual
- Create runbooks
- Version control all manifests

### Phase 2: Automation (Week 2-3)
- Create automation scripts
- Implement Makefile
- Add validation

### Phase 3: GitOps (Week 4+)
- Implement FluxCD/ArgoCD
- Automated deployments
- Drift detection

---

## 📚 Best Practices Recommendations

### 1. Version Control Everything
- All YAML manifests
- All scripts
- All documentation
- Configuration values

### 2. Use Kustomize for Environment Variants
- Base configurations
- Environment overlays (dev, staging, prod)
- Patch strategy for differences

### 3. Secrets Management
- Never commit secrets to Git
- Use External Secrets Operator
- Or Sealed Secrets
- Or Vault

### 4. Resource Management
- Always set resource requests/limits
- Use ResourceQuotas per namespace
- Monitor resource usage

### 5. Naming Conventions
- Consistent naming across resources
- Use labels for organization
- Document naming scheme

### 6. Testing Strategy
- Validate YAML syntax
- Dry-run before apply
- Test in dev environment first

### 7. Backup Strategy
- Regular cluster state exports
- Git for IaC backups
- Persistent volume backups
- Disaster recovery plan

---

## 🚀 Quick Wins

Immediate improvements with minimal effort:

1. **Move amd-gpu-device-plugin.yaml to IaC**
   ```bash
   cp /tmp/amd-gpu-device-plugin.yaml deploy/k3s/core/system/
   git add deploy/k3s/core/system/amd-gpu-device-plugin.yaml
   git commit -m "feat: Add AMD GPU Device Plugin to IaC"
   ```

2. **Create node labels script**
   - Already documented above
   - 5 minutes to implement

3. **Create Makefile**
   - Basic version in 10 minutes
   - Huge productivity boost

4. **Add README.md to deploy/k3s/**
   - Quick overview
   - Links to documentation

---

## 📊 Benefits of These Improvements

### Reproducibility
- Cluster can be rebuilt from Git
- No manual steps required
- Documented procedures

### Reliability
- Automated validation catches errors
- Consistent deployments
- Rollback capabilities

### Maintainability
- Clear structure
- Easy to understand
- Well-documented

### Collaboration
- Team members can contribute
- Changes are reviewed
- History is tracked

### Disaster Recovery
- Fast cluster rebuild
- Documented state
- Backup procedures

---

## 🤝 Next Steps

1. Review this document
2. Prioritize action items
3. Start with Quick Wins
4. Implement gradually
5. Document as you go

**Questions or need help?** Refer to CLUSTER_STATE.md for current cluster status.
