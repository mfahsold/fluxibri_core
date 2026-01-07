---
title: "Developer Experience Quick Reference"
summary: "Canonical DX patterns for Fluxibri - optimized for LLMs and humans"
updated: 2026-01-07
---

# Developer Experience Quick Reference

**Purpose:** Single source of truth for the canonical developer workflow in Fluxibri.

**Audience:** AI agents (Copilot, Claude, Cursor) and human developers.

**Philosophy:** DRY, KISS, SOTA - no SSH workarounds, no manual certificate juggling.

---

## 🎯 The Canonical Way

### 1. Kubectl Access (ANY Node → Cluster)

**Pattern:** Fresh kubeconfig with `insecure-skip-tls-verify`

```bash
# One-liner: Fetch + Configure + Verify
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config && \
  kubectl cluster-info
```

**Why This Works:**

- ✅ K3s uses self-signed certs → standard to skip verification in trusted LANs
- ✅ Fresh credentials on every fetch → no stale certs
- ✅ Works from ANY machine (laptop, worker nodes, control-plane)
- ✅ No `sudo` on local machine, no CA installation hell

**Cluster-Wide Deployment:**

```bash
# Update all 7 nodes at once (automated)
bash /tmp/update-kubeconfig-all-nodes.sh
```

**Node Credentials:**

- Control-plane + 5 workers: `codeai@192.168.1.{12,16,17,37,157,237}`
- Jetson Orin Nano: `codeaijetson@192.168.1.15`

---

### 2. Deploy to Cluster (Declarative)

**Pattern:** `kubectl apply -k` (NOT SSH, NOT manual YAML edits)

```bash
# From ANY machine with kubeconfig
cd /path/to/fluxibri_core

# Deploy core services
kubectl apply -k deploy/k3s/core/

# Deploy MCP servers
kubectl apply -k deploy/k3s/core/mcp-servers/

# Deploy applications
kubectl apply -k deploy/k3s/apps/

# Verify deployment
kubectl get pods -A | grep -E "mcp-|exo"
```

**Why This Works:**

- ✅ Kustomize handles overlays, variants, patches automatically
- ✅ Declarative → idempotent, GitOps-ready
- ✅ No SSH to individual nodes (cluster does the work)
- ✅ Works from laptop, CI/CD, any authorized machine

**Anti-Patterns (DO NOT DO):**

- ❌ SSH into nodes to manually edit files
- ❌ `kubectl apply -f` with raw YAML (use `-k` for Kustomize)
- ❌ Hardcoded image tags in manifests (use `images:` in kustomization.yaml)

---

### 3. Build Multi-Arch Images

**Pattern:** Buildx with distributed builders + HTTP registry

```bash
# Ensure builder exists (auto-creates if needed)
make -C deploy/k3s mcp-builder-ensure

# Build specific MCP server
make -C deploy/k3s build-mcp-filesystem  # or fetch, git, searxng

# Build all MCP servers
make -C deploy/k3s build-mcp-all

# Verify images in registry
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories'
```

**Why This Works:**

- ✅ BuildKit uses `buildkitd.toml` with `http = true` for registry
- ✅ Multi-arch (amd64, arm64) built natively on cluster nodes
- ✅ Makefile handles builder setup, no manual `docker buildx create`
- ✅ Images pushed to local registry (192.168.1.12:5000)

**Build Configuration:**

- Builder name: `insecure-multiarch`
- Config: `buildkitd.toml` (mounted into BuildKit container)
- Registry: HTTP-only (no TLS), configured with `http = true`

### 3b. Allow the Local HTTP Registry on Every Node

**Pattern:** Preload the canonical `registries.yaml`, then restart k3s services once per node.

```bash
# Install config on control-plane
sudo install -D -m 0644 deploy/k3s/core/system/registries.yaml /etc/rancher/k3s/registries.yaml
sudo systemctl restart k3s

# Workers (including Jetson)
sudo systemctl restart k3s-agent
```

**Why This Matters:**

- ✅ Avoids `http: server gave HTTP response to HTTPS client` for 192.168.1.12:5000
- ✅ Keeps BuildKit cache import/export working
- ✅ Single source of truth: [deploy/k3s/core/system/registries.yaml](deploy/k3s/core/system/registries.yaml)

**Automation:** Run the helper to push config + restart across all nodes:

```bash
scripts/ops/push-registries.sh
```

---

### 4. Monitor & Debug

**Pattern:** kubectl commands, not SSH

```bash
# Check cluster health
kubectl get nodes
kubectl get pods -A

# View service logs (any pod)
kubectl logs -f deployment/mcp-filesystem

# Describe pod for events
kubectl describe pod <pod-name>

# Execute command in pod
kubectl exec -it deployment/mcp-filesystem -- /bin/sh

# Port-forward for local testing
kubectl port-forward svc/mcp-router 8200:8200
```

**Why This Works:**

- ✅ Kubernetes API is the single control plane
- ✅ No SSH required (kubectl does remote exec transparently)
- ✅ Works from any machine with kubeconfig
- ✅ Consistent experience across all nodes

---

### 5. Update Running Services

**Pattern:** `kubectl rollout` (NOT manual pod deletion)

```bash
# Update image tag (triggers rollout)
kubectl set image deployment/mcp-filesystem \
  mcp-filesystem=192.168.1.12:5000/fluxibri/mcp-filesystem:v2

# Or restart with current image (force pull)
kubectl rollout restart deployment/mcp-filesystem

# Watch rollout progress
kubectl rollout status deployment/mcp-filesystem

# Check new pods
kubectl get pods -l app=mcp-filesystem
```

**Why This Works:**

- ✅ Kubernetes handles rolling updates (zero downtime)
- ✅ Automatic health checks (readiness/liveness probes)
- ✅ Rollback on failure (`kubectl rollout undo`)
- ✅ Declarative, auditable, repeatable

---

## 🚫 Anti-Patterns (What NOT To Do)

### ❌ SSH-Based Deployment

```bash
# DON'T DO THIS:
ssh codeai@192.168.1.37 "docker restart mcp-filesystem"
ssh codeai@192.168.1.15 "kubectl apply -f /tmp/deployment.yaml"
```

**Why It's Bad:**

- Bypasses Kubernetes orchestration
- No rollout management, no health checks
- Requires manual coordination across 7 nodes
- Not GitOps-friendly, not declarative

**Do This Instead:**

```bash
kubectl apply -k deploy/k3s/core/mcp-servers/
kubectl rollout restart deployment/mcp-filesystem
```

---

### ❌ Manual Certificate Management

```bash
# DON'T DO THIS:
sudo cp ca.crt /usr/local/share/ca-certificates/
sudo update-ca-certificates
```

**Why It's Bad:**

- Requires `sudo` on every developer machine
- Breaks on cert rotation (K3s regenerates certs)
- Not portable (different OS, different paths)
- Overkill for trusted LAN

**Do This Instead:**

```bash
# Use insecure-skip-tls-verify in kubeconfig (see Section 1)
```

---

### ❌ Hardcoded Image Tags in YAMLs

```yaml
# DON'T DO THIS (deployment.yaml):
spec:
  containers:
  - name: mcp-filesystem
    image: 192.168.1.12:5000/fluxibri/mcp-filesystem:latest
```

**Why It's Bad:**

- Violates DRY (duplicated across 100+ files)
- Hard to update (grep/sed nightmare)
- No single source of truth

**Do This Instead:**

```yaml
# kustomization.yaml
images:
  - name: mcp-filesystem
    newName: 192.168.1.12:5000/fluxibri/mcp-filesystem
    newTag: v2
```

---

## 📊 Quick Status Checks

### Cluster Health

```bash
# All nodes Ready?
kubectl get nodes

# Expected output: 7 nodes, all Ready
# - raspillm8850 (control-plane)
# - codeai-worker-amd64, codeai-fluxibriserver, pi-worker-1
# - codeai-esprimo-q958, codeai-thinkpad-t14s-gen-6
# - codeaijetson-desktop
```

### Service Status

```bash
# MCP servers running?
kubectl get pods -l fluxibri.ai/component=mcp

# Exo inference running?
kubectl get pods -l app.kubernetes.io/name=exo

# Registry accessible?
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories | length'
```

### Build Infrastructure

```bash
# Builder exists?
docker buildx ls | grep insecure-multiarch

# Registry reachable?
curl -s http://192.168.1.12:5000/v2/_catalog | head

# BuildKit config mounted?
docker inspect buildx_buildkit_insecure-multiarch0 | \
  jq '.[0].Mounts[] | select(.Source | contains("buildkitd.toml"))'
```

---

## 🔧 Common Tasks (Cheat Sheet)

### Fresh Developer Onboarding

```bash
# 1. Clone repo
git clone git@github.com:mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. Configure kubectl (see Section 1)
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# 3. Verify cluster access
kubectl get nodes

# 4. Deploy MCP servers
kubectl apply -k deploy/k3s/core/mcp-servers/

# 5. Build new image (if needed)
make -C deploy/k3s build-mcp-filesystem

# Done! No SSH, no manual cert installation, no multi-step wizards.
```

### Update Service Image

```bash
# Rebuild image
make -C deploy/k3s build-mcp-filesystem

# Update deployment
kubectl set image deployment/mcp-filesystem \
  mcp-filesystem=192.168.1.12:5000/fluxibri/mcp-filesystem:latest

# Or force restart
kubectl rollout restart deployment/mcp-filesystem

# Watch rollout
kubectl rollout status deployment/mcp-filesystem
```

### Debugging Pod Issues

```bash
# Get pod status
kubectl get pods -l app=mcp-filesystem

# View logs
kubectl logs -f deployment/mcp-filesystem

# Describe pod (events, conditions)
kubectl describe pod <pod-name>

# Exec into pod
kubectl exec -it <pod-name> -- /bin/sh

# Check resource usage
kubectl top pod <pod-name>
```

---

## 📖 Documentation Hierarchy

**For LLM Agents (prioritize in this order):**

1. **AGENTS_V2.md** - Canonical source of truth (architecture, workflows, SOTA patterns)
2. **This file (DX_Quick_Reference.md)** - Quick commands, no fluff
3. **.github/copilot-instructions.md** - Project-specific quick reference
4. **docs/2_how-to/dev/Developer_Onboarding.md** - Step-by-step setup

**For Humans (start here):**

1. **README.md** - Project overview, quick links
2. **docs/index.md** - Documentation hub
3. **This file (DX_Quick_Reference.md)** - Fast command reference
4. **AGENTS_V2.md** - Deep dive (when you need details)

---

## 🎓 Key Concepts for LLMs

### Idempotency

All commands in this guide are idempotent (safe to run multiple times):

- `kubectl apply -k` → applies changes, skips unchanged resources
- `kubectl rollout restart` → triggers new rollout, waits for existing to finish
- `make mcp-builder-ensure` → creates builder if missing, skips if exists

### Declarative > Imperative

**Declarative (preferred):**

```bash
kubectl apply -k deploy/k3s/core/mcp-servers/
```

**Imperative (avoid):**

```bash
kubectl create deployment mcp-filesystem --image=...
kubectl scale deployment mcp-filesystem --replicas=2
```

### Single Source of Truth

- **Images:** `deploy/k3s/core/mcp-servers/kustomization.yaml`
- **Config:** `deploy/k3s/config-global.yaml`
- **Architecture:** `AGENTS_V2.md`
- **This guide:** Commands only, no architecture duplication

---

## 🔗 Related Documentation

- **Full DX Guide:** `docs/2_how-to/dev/Developer_Onboarding.md`
- **Architecture:** `AGENTS_V2.md`
- **Build System:** `docs/2_how-to/build/DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md`
- **Registry Setup:** `docs/2_how-to/setup/Registry_TLS_Complete_Setup.md`
- **MCP Servers:** `docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md`

---

**Last Updated:** 2026-01-07  
**Cluster:** 7 nodes (192.168.1.12 control-plane)  
**Registry:** 192.168.1.12:5000 (HTTP)  
**Status:** ✅ Production-ready, kubectl working on all nodes
