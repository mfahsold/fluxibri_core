---
title: "Developer Onboarding"
summary: "Get from zero to deployed service in 15 minutes - complete setup guide"
updated: 2026-01-09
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
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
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

## 4) Secure Registry Trust (TLS CA)

The private registry runs at `registry.fluxibri.lan:5000` with a local CA and NodePort proxy. Trust it by running the canonical helper:

```bash
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh
```

The script:

- Generates a dedicated CA + server certificate for `registry.fluxibri.lan` / `192.168.1.12`.
- Rewrites `/etc/rancher/k3s/registries.yaml` on every node and copies the CA into each `/etc/docker/certs.d/...`.
- Executes a `python3` helper that re-emits nft/iptables NAT rules for both `tcp/5000` and NodePort `30500` so K3s always rewrites NodePort traffic to the registry ClusterIP before restarting k3s/docker.

After the helper runs, verify the NodePort proxy:

```bash
curl -vk https://192.168.1.12:30500/v2/_catalog
```

If the connection still refuses (today the command simply hangs on “Trying 192.168.1.12:30500” and the helper’s `registry-test` pod exits with “Connection refused”), besides checking `sudo nft list chain ip nat {PREROUTING,OUTPUT}` also inspect `sudo nft list chain ip filter` or K3s’ `KUBE-EXTERNAL-SERVICES` chain for `tcp/30500` drops before assuming the registry itself is broken.

The CA/certs now live under `/etc/rancher/k3s/registry-tls/` on each node, so no additional action is needed on developer laptops. For temporary builds without TLS, fall back to `registry.insecure=true`, but run the helper before you deploy stable workloads.

Reference: docs/2_how-to/setup/Registry_TLS_Complete_Setup.md
See also: docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md for why `exo-node` pods currently need the secure registry before normal sharding can resume and why `exo-vllm` now logs cache/ZMQ errors.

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
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  --push \
  .
```

**With Registry Insecurity Flag** (until CA is installed):

```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  --output=type=registry,registry.insecure=true \
  .
```

**Reference:** [DX_Quick_Reference section 3](DX_Quick_Reference.md#3-build-multi-arch-images) has the setup script and build patterns. See also [Distributed_Build_Deploy_Guide.md](../build/Distributed_Build_Deploy_Guide.md) for comprehensive workflows.

## 6) Deployment to K3s

Update the running DaemonSets to new image tags and watch rollout:

```bash
kubectl set image ds/exo-cluster-amd64 -n kubeai-system exo=192.168.1.12:5000/exo:v2-stdout-amd64-fix
kubectl set image ds/exo-cluster-arm64 -n kubeai-system exo=192.168.1.12:5000/exo:v2-fixed-arm64
kubectl rollout status ds/exo-cluster-amd64 -n kubeai-system
kubectl rollout status ds/exo-cluster-arm64 -n kubeai-system
```

Readiness check (OpenAI-compatible):

```bash
curl -s http://exo-api.default.svc.cluster.local:8000/v1/models | jq
```

See also: docs/2_how-to/deploy/Exo_Deployment_Guide.md

Deployment modes (local Docker, local K3s, remote cluster): docs/2_how-to/deploy/Deployment_Modes.md

## 7) VS Code + Copilot (optional)

- Install GitHub Copilot and configure MCP servers as in AGENTS.md.
- Recommended settings sync and workspace settings in docs/2_how-to/setup/VSCode_GitHub_SettingsSync_Guide.md

## Support & DX Feedback

- Track Developer Experience feedback in the issue tracker. Link issues from commits/PRs.
- If onboarding steps diverge, propose edits to this guide and AGENTS.md.
