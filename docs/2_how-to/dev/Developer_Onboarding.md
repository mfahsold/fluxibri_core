---
title: "Developer Onboarding"
summary: "End-to-end access, tokens, secure registry trust, distributed build, and deploy"
updated: 2026-01-07
---

# Developer Onboarding (Fluxibri)

This guide gets a new developer from zero to shipping: repo access, auth tokens and SSH keys, local tooling, secure registry trust, distributed multi-arch builds, and Kubernetes deployment. Follow in order.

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

## 3) Cluster Access (kubeconfig)

Get the K3s kubeconfig from the control-plane and replace the localhost address with the LAN IP:

```bash
scp codeai@192.168.1.12:/etc/rancher/k3s/k3s.yaml ~/.kube/config
sed -i 's/127.0.0.1/192.168.1.12/g' ~/.kube/config
kubectl get nodes
```

See also: AGENTS.md section “Accessing K3s from Remote Machine”.

## 4) Secure Registry Trust (TLS CA)

The private registry runs at `192.168.1.12:5000` with a self-signed CA. Configure Docker to trust it:

```bash
sudo mkdir -p /etc/docker/certs.d/192.168.1.12:5000
sudo cp certs/ca.crt /etc/docker/certs.d/192.168.1.12:5000/ca.crt
sudo systemctl restart docker
curl -s https://192.168.1.12:5000/v2/_catalog || true
```

If you do not yet have the CA, use the documented temporary fallback during builds (`registry.insecure=true`). Prefer installing the CA to keep pushes/pulls fully verified.

Reference: docs/2_how-to/setup/Registry_TLS_Complete_Setup.md

## 5) Distributed BuildKit (multi-arch)

Set up the distributed builder across reachable nodes:

```bash
bash scripts/setup-distributed-buildkit.sh
docker buildx inspect --bootstrap
```

You should see AMD64 and ARM64 platforms across several nodes. If some nodes are offline, the script skips them; you can rerun any time.

## 6) Build Images (multi-arch)

Fast path for the Exo service (per-arch tags):

```bash
# AMD64 build and push (verified if CA installed; otherwise insecure fallback)
docker buildx build --builder distributed-builder \
  --platform linux/amd64 \
  -t 192.168.1.12:5000/exo:v2-stdout-amd64-fix \
  -f Dockerfile.exo-cached \
  --output=type=registry,registry.insecure=true,name=192.168.1.12:5000/exo:v2-stdout-amd64-fix .

# ARM64 build and push
docker buildx build --builder distributed-builder \
  --platform linux/arm64 \
  -t 192.168.1.12:5000/exo:v2-fixed-arm64 \
  -f Dockerfile.exo-cached \
  --output=type=registry,registry.insecure=true,name=192.168.1.12:5000/exo:v2-fixed-arm64 .
```

If the registry CA is trusted, replace the `--output=…registry.insecure=true…` with `--push`.

Helper: scripts/build-exo-multiarch.sh

## 7) Deployment to K3s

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

## 8) VS Code + Copilot (optional)

- Install GitHub Copilot and configure MCP servers as in AGENTS.md.
- Recommended settings sync and workspace settings in docs/2_how-to/setup/VSCode_GitHub_SettingsSync_Guide.md

## Support & DX Feedback

- Track Developer Experience feedback in the issue tracker. Link issues from commits/PRs.
- If onboarding steps diverge, propose edits to this guide and AGENTS.md.
