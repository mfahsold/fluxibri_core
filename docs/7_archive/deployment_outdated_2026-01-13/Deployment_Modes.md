---
title: "Deployment Modes"
summary: "Choose between local Docker, single-node K3s, and the production multi-node cluster with guardrails and smoke tests"
updated: 2026-01-07
---

# Deployment Modes (Local & Cluster)

This guide helps you pick the right deployment path and run the minimal commands for each environment. All flows reuse the same images and registry. Start with a small/local mode for quick feedback, then move to the production K3s cluster.

## Mode Overview

- **Local Docker (single machine):** Fastest loop for API validation; one container, no Kubernetes. Good for quick smoke checks or developing API clients.
- **Local K3s (single node):** Runs the Kubernetes manifests on a single box (e.g., control-plane only). Matches production objects without needing the full 7-node fleet.
- **Remote K3s (production cluster):** The standard 7-node deployment with split DaemonSets (amd64/arm64), monitoring, and ingress.

## 1) Local Docker (single machine)

1. Build a single-arch image (amd64 example; use arm64 on Pi/Jetson):
   ```bash
   docker build -t exo:local -f Dockerfile.exo-cached .
   ```
2. Run locally (maps the OpenAI-compatible API on 8000):
   ```bash
   docker run --rm -p 8000:8000 exo:local
   ```
3. Smoke-check from the host:
   ```bash
   API_URL=http://127.0.0.1:8000 bash scripts/exo-smoke.sh
   ```

## 2) Local K3s (single node)

Use this when you want Kubernetes parity without the whole fleet.

```bash
# Make sure your kubeconfig points to the local K3s API server
KUBE_GUARD_EXPECT_SERVER=https://127.0.0.1:6443 \
  make -C deploy/k3s quick-deploy
```

- The `predeploy` guard checks the kube context and API server before any apply.
- After rollout, the `smoke-exo` target runs automatically (set `SKIP_SMOKE=1` to skip).

## 3) Remote K3s (production 7-node cluster)

This is the default path for shared environments.

```bash
make -C deploy/k3s deploy
```

- Context guard: expects `https://192.168.1.12:6443` by default. Override with `KUBE_GUARD_EXPECT_SERVER=<url>` or bypass with `SKIP_KUBE_GUARD=1` (not recommended).
- Smoke tests: set `SMOKE_API_URL` if you need a different ingress (e.g., `http://exo-api.default.svc.cluster.local:8000` from inside the cluster) and `SMOKE_INSECURE=1` if you rely on self-signed TLS.
- Canonical BuildKit/registry envs for downstream automation:
  - `FLUXIBRI_BUILDX_ENDPOINT` (remote BuildKit tcp/ssh endpoint, e.g., `tcp://192.168.1.12:1234`)
  - `FLUXIBRI_REGISTRY` (defaults to `192.168.1.12:5000`)
  - `FLUXIBRI_CACHE_REF` (defaults to `${FLUXIBRI_REGISTRY}/${IMAGE_NAME:-exo}:cache`)

## Registry & Build Notes

- Registry defaults to `192.168.1.12:5000`. Install the CA for verified pushes/pulls or use the documented temporary fallback in the multi-arch build guide.
- For multi-arch images, prefer the distributed Buildx builder. If Buildx is unavailable, use the docker driver or plain `docker build` for single-arch local runs.

## Related Docs

- Multi-arch builds: docs/3_reference/Multi_Arch_Build_Complete_Reference.md
- Exo deployment details: docs/2_how-to/deploy/Exo_Deployment_Guide.md
- Registry CA setup: docs/2_how-to/setup/Registry_TLS_Complete_Setup.md
