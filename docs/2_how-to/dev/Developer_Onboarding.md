---
title: "Developer Onboarding"
summary: "Get from zero to deployed service in 15 minutes - complete setup guide"
updated: 2026-01-20
---

# Developer Onboarding (Fluxibri)

**Quick path:** If you want to get started immediately, use the concise Quickstart (3–5 minutes): [Developer Quickstart](Developer_Quickstart.md) — it contains the exact commands you need to build, push, and deploy.

**Goal:** From zero to deployed service in 15 minutes.

**Status:** ✅ Production-ready onboarding workflow

This guide covers: repo access, kubeconfig setup, registry configuration, distributed multi-arch builds, and Kubernetes deployment.

> **⚡ Quick Reference:** See [DX_Quick_Reference.md](DX_Quick_Reference.md) for copy-paste commands.
>
> **🏗️ Build & Deploy:** See [BUILD_AND_DEPLOY.md](../BUILD_AND_DEPLOY.md) for complete build workflows.
>
> **📖 Architecture:** See [AGENTS.md](../../../AGENTS.md) for cluster state and SOTA patterns.

---

**Note about consolidation:** We have consolidated multiple onboarding/quickstart docs to reduce confusion. Legacy quickstarts have been archived (see the Documentation Refactor Status at `docs/3_reference/status/DOCUMENTATION_REFACTORING_PROGRESS.md`).

## Prerequisites

- Linux workstation (Debian/Ubuntu recommended)
- Docker 24+ with Buildx (`docker buildx version`)
- kubectl 1.28+ and access to the K3s cluster
- make, git, openssh-client, curl, jq

Optional (recommended): VS Code + GitHub Copilot, MCP servers per AGENTS.md.

## Quick Start (Automated)

```bash
# One-command onboarding (checks prereqs, offers setup)
bash scripts/dev-quickstart.sh

# Or via Makefile
make -C deploy/k3s quickstart
```

The quickstart script will:
- Check prerequisites (docker, kubectl, make, git)
- Verify Kubernetes cluster access
- Check registry CA trust status
- Create .env.local from template
- Offer to set up distributed builder
- Show next steps

For manual setup or troubleshooting, continue below.

## 1) Repository Access

- Git access uses SSH. Add your public key to your GitHub account.
- Clone:
  ```bash
  git clone git@github.com:fluxibri/fluxibri_core.git
  cd fluxibri_core
  ```

## 2) GitHub Tokens (PAT) — Token Flow

Most development uses SSH. Only create a GitHub Personal Access Token if you:

- Use GitHub’s API/CLIs, or
- Need to access private packages, or
- Automate CI jobs locally.

Recommended scopes: `repo`, `read:packages`. Store tokens in your OS keychain or `gh auth login`.

## 3) Cluster Access (kubeconfig) — The Canonical Way

**Quick Pattern:** See [DX_Quick_Reference section 1](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster) for one-liner setup.

### Why This Matters for Onboarding

Cluster access is your gateway to deploying code. K3s uses self-signed certificates, which would normally require manual CA installation on every machine—a painful process that breaks on cert rotation.

The canonical solution is to use `insecure-skip-tls-verify: true` in kubeconfig. This is:

- ✅ **Standard practice** for self-signed K3s clusters in trusted LANs (documented in AGENTS.md)
- ✅ **Zero friction** — works across all 8 cluster nodes without CA installation
- ✅ **Maintainable** — no manual cert management, survives K3s cert rotation
- ⚠️ Only suitable for trusted networks (private LAN)

### First-Time Setup

```bash
# One-liner: fetch + configure + verify
ssh <user>@<CONTROL_PLANE_IP> 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<CONTROL_PLANE_IP>/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

kubectl cluster-info  # Should show cluster info
kubectl get nodes     # Should show all 8 nodes as Ready
```

### Cluster-Wide Access

If you need to configure kubectl on all 8 cluster nodes:

```bash
bash /tmp/update-kubeconfig-all-nodes.sh
```

Note: Jetson node uses username `codeaijetson`, all others use `codeai`.

**Reference:** [DX_Quick_Reference section 1](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster) has the exact commands and explains the sed transformations.

See also: AGENTS.md section "Deployment Workflows".

## 3.5) Cluster Harmonization (Automated)

**Status:** ✅ Complete - All 8 nodes fully harmonized

The cluster maintains consistent configuration across all nodes through automated harmonization:

- **Passwordless SSH:** Shared SSH keys distributed to all nodes
- **Passwordless Sudo:** NOPASSWD sudo for all users (automation-friendly)
- **Baseline Packages:** Identical system packages on all nodes (curl, git, htop, jq, etc.)
- **Automated Updates:** Daily CronJob handles system updates and health checks

**For cluster administrators:** See [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) for complete harmonization details.

---

## 4) Registry Access (HTTP-only)

> **Note (2026-01-13):** The registry uses **HTTP-only** (no TLS). No certificates needed.

The private registry is available at:

| Access | URL | Usage |
|--------|-----|-------|
| **External** | `http://registry.registry.svc.cluster.local:5000` | Dev machine builds/pushes |
| **Internal (K8s)** | `http://<registry-cluster-ip>:5000` | Pod image pulls |

**Verify:**

```bash
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq
```

**Reference:** [REGISTRY_BUILD_QUICKREF.md](../../3_reference/REGISTRY_BUILD_QUICKREF.md)

## 5) Distributed BuildKit (Multi-Arch) — The Pattern

**Quick Setup:** See [DX_Quick_Reference section 3](DX_Quick_Reference.md#3-build-multi-arch-images).

### Why Distributed BuildKit?

Single-machine builds are **slow for multi-arch** (cross-compilation is 10x slower). Distributed BuildKit uses native builders on ARM64 and AMD64 nodes for fast, parallel builds:

- ✅ **AMD64 nodes** build `linux/amd64` natively (fast)
- ✅ **ARM64 nodes** build `linux/arm64` natively (fast)
- ✅ **Both architectures** in parallel (~5 min total, vs 10+ min cross-compile)
- ✅ **Cache shared** across cluster nodes via local registry

### One-Time Setup

```bash
# Setup distributed builder (creates buildkit across cluster nodes)
bash scripts/setup-distributed-buildkit.sh

# Verify
docker buildx inspect --bootstrap
```

You should see AMD64 and ARM64 platforms across several nodes. If some nodes are offline, the script skips them; you can rerun any time.

### Build Multi-Arch Images

```bash
# Build + push to local registry (both architectures)
docker buildx build \
  --builder fluxibri \
  --platform linux/amd64,linux/arm64 \
  -t registry.registry.svc.cluster.local:5000/my-app:latest \
  --push \
  .
```

**Reference:** [DX_Quick_Reference section 3](DX_Quick_Reference.md#3-build-multi-arch-images) has the setup script and build patterns.

## 6) Deployment to K3s

### Deploy Using Makefile (Recommended)

```bash
cd deploy/k3s

# Deploy core infrastructure (storage, networking, monitoring)
make deploy-core

# Deploy LLM stack (llama-cpp/llama-box)
make deploy-llm

# Full stack deployment
make deploy
```

### Manual Deployment

```bash
# Deploy LLM inference with kustomize
kubectl apply -k deploy/k3s/llama-box/

# Watch rollout
kubectl -n llama-box-system get pods -w
```

### Verify LLM Inference

```bash
# Check available models
curl -s http://localhost:30080/v1/models | jq '.data[].id'

# Quick test
curl -s http://localhost:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "qwen", "messages": [{"role": "user", "content": "Hello!"}]}'
```

**Current LLM Stack:** llama.cpp/llama-box with RPC distributed inference

See also: [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md) for full API documentation

## 7) VS Code + Copilot (optional)

- Install GitHub Copilot and configure MCP servers as in AGENTS.md.
- Recommended settings sync and workspace settings in docs/2_how-to/setup/VSCode_GitHub_SettingsSync_Guide.md

## Support & DX Feedback

- Track Developer Experience feedback in the issue tracker. Link issues from commits/PRs.
- If onboarding steps diverge, propose edits to this guide and AGENTS.md.
