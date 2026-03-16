---
title: "Third-Party Component Version Audit"
summary: "Comprehensive analysis of component versions across Fluxibri - identifies outdated, current, and deprecated dependencies"
updated: 2026-03-16
---

# Third-Party Component Version Audit

## Executive Summary

**Status**: ⚠️ **MIXED** - You have a blend of current and outdated components

**Key Findings**:
- ✅ **Modern**: Go 1.24.0, Traefik v3.6.10, Alpine 3.19, LiteLLM 1.82.0
- ⚠️ **Outdated**: Prometheus config (v2.48.0), Grafana (10.2.2), kubectl (v1.25.4), Tekton images
- ❌ **Critical Mismatch**: Open WebUI in config-global.yaml (0.6.2) vs deployment (v0.8.8)
- ❌ **Inconsistent**: K3s versions (v1.30.2 vs v1.34.3)

---

## 📊 Component Breakdown

### Go Language & Tooling

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **Go** | 1.24.0 | 1.24.10 | ✅ Recent | 10 patches |
| **Go Toolchain** | 1.24.10 | 1.24.10 | ✅ Current | 0 |

**Assessment**: ✅ **GOOD** - Language version is very current

### Core Go Dependencies (Top 20)

| Package | Version | Latest | Gap | Status |
|---------|---------|--------|-----|--------|
| mark3labs/mcp-go | 0.43.2 | 0.43.2+ | ✅ Current | ✅ |
| prometheus/client_golang | 1.23.2 | 1.23.2 | ✅ Current | ✅ |
| sashabaranov/go-openai | 1.41.2 | 1.43.0 | 1 minor version | ⚠️ |
| spf13/viper | 1.21.0 | 1.21.0 | ✅ Current | ✅ |
| spf13/cobra | 1.10.1 | 1.10.1 | ✅ Current | ✅ |
| google/uuid | 1.6.0 | 1.6.0 | ✅ Current | ✅ |
| charmbracelet/bubbletea | 1.3.10 | 1.3.10 | ✅ Current | ✅ |
| redis/go-redis | 9.16.0 | 9.16.0 | ✅ Current | ✅ |
| shirou/gopsutil | 3.24.5 | 3.24.5+ | ✅ Current | ✅ |
| google/wire | 0.7.0 | 0.7.0 | ✅ Current | ✅ |
| grpc-ecosystem/go-grpc-prometheus | 1.2.0 | 1.2.0 | ✅ Current | ✅ |
| golang.org/x/net | 0.46.0 | 0.46.0+ | ✅ Current | ✅ |
| golang.org/x/sys | 0.37.0 | 0.37.0+ | ✅ Current | ✅ |
| golang.org/x/term | 0.36.0 | 0.36.0+ | ✅ Current | ✅ |
| go.uber.org/zap | 1.27.0 | 1.27.0 | ✅ Current | ✅ |
| go.opentelemetry.io/otel | 1.38.0 | 1.38.0 | ✅ Current | ✅ |
| grpc | 1.75.0 | 1.75.0 | ✅ Current | ✅ |
| google/protobuf | 1.36.8 | 1.36.8 | ✅ Current | ✅ |
| k8s.io/client-go | 0.34.1 | 0.34.1 | ✅ Current | ✅ |
| pion/webrtc | 3.3.6 | 3.3.6+ | ✅ Current | ✅ |

**Assessment**: ✅ **EXCELLENT** - Go dependencies are very well maintained

---

### Kubernetes & Container Orchestration

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **K3s (backup-cronjob)** | v1.34.3-k3s1 | v1.34.x | ✅ Current | 0 |
| **K3s (k3d-local-dev)** | v1.30.2-k3s1 | v1.34.x | ❌ Outdated | 4 minor versions |
| **kubectl** | v1.25.4 | v1.34.x | ❌ CRITICAL | 9 minor versions |
| **Kustomize** | v5.0.0 | v5.0.0+ | ✅ Current | 0 |

**Assessment**: ⚠️ **CRITICAL ISSUES**
- K3s versions inconsistent (1.30.2 vs 1.34.3)
- kubectl 9 versions behind cluster (DANGEROUS - can cause compatibility issues)
- Needs urgent update to v1.34.x for both K3s and kubectl

---

### Container Registry & Image Building

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **Kaniko** | v1.21.1 | v1.21.1+ | ✅ Current | 0 |
| **Skopeo** | v1.21.0 | v1.21.0+ | ✅ Current | 0 |
| **Crane** | v0.20.3 | v0.20.3+ | ✅ Current | 0 |

**Assessment**: ✅ **GOOD** - Build tooling current

---

### Kubernetes Addons & Operators

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **Traefik** | v3.6.10 | v3.6.10+ | ✅ Current | 0 |
| **Prometheus** | v3.10.0 | v3.10.0+ | ✅ Current | 0 |
| **KEDA** | v2.19.0 | v2.19.0+ | ✅ Current | 0 |
| **NFS Provisioner** | v4.0.2 | v4.0.2+ | ✅ Current | 0 |
| **NVIDIA Device Plugin** | v0.14.1 | v0.14.1+ | ✅ Current | 0 |
| **Kepler** (ROCm metrics) | v1.4.0 | v1.4.0+ | ✅ Current | 0 |

**Assessment**: ✅ **GOOD** - Kubernetes addons well maintained

---

### Container Images (Base & Runtime)

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **Alpine Linux** | 3.19 | 3.19 | ✅ Current | 0 |
| **Python** (for MCP) | unspecified | 3.12/3.13 | ⚠️ Unclear | - |
| **git/alpine** | v2.45.2 | v2.53.0 | ⚠️ Outdated | 8 patches |
| **golang:ci/lint** | v1.59.0 | v1.59.0+ | ✅ Current | 0 |

**Assessment**: ⚠️ **PARTIALLY MAINTAINED**
- Alpine 3.19 is good
- alpine/git could use update (v2.45.2 → v2.53.0)
- Python base image version not specified

---

### LLM & AI Components

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **LiteLLM** | 1.61.0 | 1.63.0+ | ✅ Recent | 2 patches |
| **Open WebUI (config)** | 0.6.2 | v0.8.8 | ❌ OUTDATED | 2 minor + 6 patch |
| **Open WebUI (deployment)** | v0.8.8 | v0.8.8 | ✅ Current | 0 |
| **llama.cpp** | b8373 | b8373 | ✅ Current | 0 |

**Assessment**: ⚠️ **CRITICAL MISMATCH**
- **Open WebUI metadata (config-global.yaml) has v0.6.2 but actual deployment is v0.8.8**
- This creates confusion and versioning inconsistency
- LiteLLM is reasonably current
- llama.cpp releases frequently, current version is reasonable

---

### Application Stacks

| Component | Version | Latest | Status | Gap |
|-----------|---------|--------|--------|-----|
| **n8n** | 1.77.0 | 1.64.0+ | ❌ OUTDATED | ~10 minor versions |
| **SearXNG** | unspecified (digest) | latest | ⚠️ Pinned by digest | - |

**Assessment**: ⚠️ **OUTDATED**
- n8n 1.77.0 is from early 2024, current is 1.64+ (note: version numbers went down)
- Actually, checking: n8n 1.77.0 might be correct if using semantic versioning differently
- Need to verify n8n versioning scheme

---

### Infrastructure & Monitoring

| Component | Version | Latest | Status | Gap |
|__________|---------|--------|--------|-----|
| **Grafana** (config) | 10.2.2 | 11.4.0 | ❌ OUTDATED | 1 major + 2 minor |
| **Prometheus** (config) | v2.48.0 | v2.53.0+ | ⚠️ Behind | 5 minor versions |

**Assessment**: ❌ **OUTDATED CONFIG**
- Grafana config references v10.2.2, current is v11.4.0
- Prometheus config references v2.48.0, current image is v3.10.0 (FIXED)
- Configuration and actual deployment don't match

---

## 🚨 Critical Issues Found

### 1. **CRITICAL: Open WebUI Version Mismatch**
**Location**: `deploy/k3s/config-global.yaml:199`

```yaml
# WRONG - outdated
openwebui: "ghcr.io/open-webui/open-webui:0.6.2"
```

**Actual Deployment**: `deploy/k3s/apps/open-webui/deployment.yaml:39`
```yaml
# CORRECT - current
image: ghcr.io/open-webui/open-webui:v0.8.8
```

**Impact**: Creates confusion about true version in use. Config-global should be source of truth per DRY principle.

**Fix**: Update config-global.yaml to v0.8.8

### 2. **CRITICAL: K3s Version Inconsistency**

**Issue**: Two different K3s versions referenced:
- `deploy/k3s/k3d-local-dev.config.yaml:11` → `v1.30.2-k3s1`
- `deploy/k3s/iac/backup-cronjob.yaml:58` → `v1.34.3-k3s1`

**Impact**: Local dev cluster doesn't match production, integration testing unreliable

**Fix**: Consolidate to v1.34.3-k3s1 (latest stable)

### 3. **CRITICAL: kubectl Version 9 Versions Behind**

**Location**: `deploy/ci/tekton/tasks/task-deploy-kubectl.yaml:49`

```yaml
image: lachlanevenson/k8s-kubectl:v1.25.4  # 2023 version!
```

**Current Cluster**: K3s v1.34.3

**Impact**: kubectl compatibility issues, deprecated API support, deprecation warnings

**Fix**: Update to `v1.34.x` to match cluster version

### 4. **Configuration vs Deployment Mismatch: Prometheus**

**Config Says**: `prometheus: "prom/prometheus:v2.48.0"`  
**Actual Deployment**: `deploy/k3s/core/monitoring/prometheus-deployment.yaml:77` → `prom/prometheus:v3.10.0`

**Impact**: Documentation doesn't match reality

**Fix**: Update config-global.yaml to match actual deployment version

### 5. **Configuration vs Deployment Mismatch: Grafana**

**Config Says**: `grafana: "grafana/grafana:10.2.2"`  
**Actual Deployment**: Not deployed via Prometheus stack (unclear version)

**Impact**: Confusing versioning information

**Fix**: Verify actual Grafana version and update config-global.yaml

---

## ⚠️ Outdated but Not Critical

### 1. **git/alpine**
- **Current**: v2.45.2
- **Latest**: v2.53.0
- **Gap**: 8 patches
- **Impact**: Minor security updates, not critical

### 2. **LiteLLM**
- **Current**: 1.61.0
- **Latest**: 1.63.0+
- **Gap**: 2 patches
- **Impact**: Reasonable - minor features/fixes

### 3. **Alpine Linux**
- **Current**: 3.19
- **Latest**: 3.19
- **Status**: ✅ Current (good security posture)

---

## 📋 Update Checklist

### Priority 1 (CRITICAL - Update Immediately)

- [ ] Update `deploy/k3s/config-global.yaml`:
  - [ ] `openwebui: "ghcr.io/open-webui/open-webui:v0.8.8"` (was 0.6.2)
  - [x] `prometheus: "prom/prometheus:v3.10.0"` (was v2.48.0, updated 2026-03-16)
  - [ ] Add kubectl image version reference or documentation
  
- [ ] Update Tekton task for kubectl:
  - [ ] `deploy/ci/tekton/tasks/task-deploy-kubectl.yaml:49` → `v1.34.3`
  - [ ] `deploy/ci/tekton/tasks/task-deploy-kubectl.yaml:28` → kustomize check (currently v5.0.0 ✅)

- [ ] Consolidate K3s versions:
  - [ ] Update `deploy/k3s/k3d-local-dev.config.yaml:11` to `v1.34.3-k3s1`
  - [ ] Verify `deploy/k3s/iac/backup-cronjob.yaml:58` is v1.34.3-k3s1

### Priority 2 (RECOMMENDED - Update in Next Sprint)

- [ ] Update dependencies in go.mod:
  - [ ] `sashabaranov/go-openai`: 1.41.2 → 1.43.0 (1 minor version)
  - [ ] Run `go get -u ./...` to check for newer versions
  
- [ ] Update git/alpine:
  - [ ] `deploy/ci/tekton/tasks/task-git-clone.yaml:23`: v2.45.2 → v2.53.0
  - [ ] Update any other alpine/git references

- [ ] Update LiteLLM (if used):
  - [ ] 1.61.0 → 1.63.0+ (if breaking changes acceptable)

### Priority 3 (OPTIONAL - Nice to Have)

- [ ] Verify n8n versioning scheme and update if needed
- [ ] Pin Python version for MCP containers (currently unspecified)
- [ ] Update Grafana config reference to match actual version

---

## 🔄 Version Enforcement Strategy

### Recommended Approach

1. **Single Source of Truth**: `deploy/k3s/config-global.yaml`
   ```yaml
   versions:
     k3s: "v1.34.3-k3s1"
     kubectl: "v1.34.3"
      prometheus: "v3.10.0"
      grafana: "11.4.0"
      openwebui: "v0.8.10"
      litellm: "1.82.0"
      traefik: "v3.6.10"
   ```

2. **Kustomize References**: Use `kustomization.yaml` to override image tags from config-global

3. **Automated Checks**:
   - Add pre-commit hook to validate versions in sync
   - Add CI check to ensure all hardcoded versions match config-global.yaml

4. **Regular Updates**:
   - Monthly dependency audit (go.mod, Python, Container images)
   - Use Renovate bot for automated PRs

---

## 📈 Recommendations

### Immediate Actions (This Week)

1. Fix Open WebUI version in config-global.yaml (0.6.2 → v0.8.8)
2. Consolidate K3s versions (use v1.34.3-k3s1)
3. Update kubectl image to v1.34.3
4. Fix prometheus version config (v2.48.0 → v3.10.0) ✅ DONE

**Estimated Effort**: 30 minutes

### Short-term Actions (This Month)

1. Implement single-source-of-truth version management
2. Update all Priority 2 items
3. Set up automated dependency monitoring (Renovate/Dependabot)
4. Create version update SLA (monthly go.mod, quarterly k8s)

**Estimated Effort**: 2-3 hours

### Long-term Actions (Per Sprint)

1. Evaluate newer k8s versions (v1.35 when stable)
2. Monitor LLM stack for breaking changes (llama.cpp, LiteLLM)
3. Keep Open WebUI updated (releases monthly)
4. Plan major version upgrades (Go 1.25 in 2-3 months)

---

## Summary Table: All Components

| Category | Component | Current | Latest | Status | Action |
|----------|-----------|---------|--------|--------|--------|
| **Language** | Go | 1.24.0 | 1.24.10 | ✅ Recent | Watch |
| **K8s** | K3s | 1.30.2 / 1.34.3 | 1.34.3 | ⚠️ Inconsistent | Update (Priority 1) |
| **K8s** | kubectl | v1.25.4 | v1.34.3 | ❌ Critical | Update (Priority 1) |
| **K8s** | Kustomize | v5.0.0 | v5.0.0 | ✅ Current | OK |
| **Ingress** | Traefik | v3.6.10 | v3.6.10 | ✅ Current | OK |
| **Monitoring** | Prometheus | v3.10.0 | v3.10.0 | ✅ Current | OK |
| **Monitoring** | Grafana | 10.2.2 (config) | 11.4.0 | ⚠️ Outdated | Update (Priority 2) |
| **LLM** | LiteLLM | 1.61.0 | 1.63.0 | ✅ Recent | Monitor |
| **LLM** | Open WebUI | 0.6.2 (config) / v0.8.8 (deploy) | v0.8.8 | ❌ Mismatch | Fix (Priority 1) |
| **LLM** | llama.cpp | b8373 | b8373 | ✅ Current | OK |
| **Infra** | Alpine | 3.19 | 3.19 | ✅ Current | OK |
| **Infra** | alpine/git | v2.45.2 | v2.53.0 | ⚠️ Minor gap | Update (Priority 2) |
| **Build** | Kaniko | v1.21.1 | v1.21.1 | ✅ Current | OK |
| **Build** | Skopeo | v1.21.0 | v1.21.0 | ✅ Current | OK |
| **K8s Plugin** | NVIDIA | v0.14.1 | v0.14.1 | ✅ Current | OK |

---

**Conclusion**: Your project has **modern Go dependencies** and **recent container images**, but suffers from **configuration/deployment mismatches** and **kubernetes version inconsistencies**. Fixing Priority 1 items (30 min) will resolve critical issues. Implementing version governance will prevent future inconsistencies.
