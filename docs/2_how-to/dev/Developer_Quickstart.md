---
title: "Developer Quickstart"
summary: "Minimal steps to get a developer up and running with local builds and cluster deploys (3–5 minutes)"
updated: 2026-01-12
---

# Developer Quickstart (3–5 minutes)

This page is the canonical fast path for new developers who want to run, build and deploy code to the Fluxibri cluster.

> **⚠️ IP-Adressen:** Die IPs in Beispielen (z.B. `192.168.1.12`) stammen aus dem aktuellen Cluster.
> Für aktuelle Werte siehe **[CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md)**.

Prerequisites (short):
- A Linux workstation (Debian/Ubuntu recommended)
- Docker 24+, `docker buildx` enabled
- `kubectl` configured (see step 2 below)
- `git`, `make`, `ssh` access to repository

1) Clone repo

```bash
git clone git@github.com:mfahsold/fluxibri_core.git
cd fluxibri_core
```

2) Get kubeconfig (one-liner)

```bash
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config
kubectl get nodes  # should show cluster nodes Ready
```

3) Verify registry & build environment

```bash
# Quick check
# Use environment variables for registry access (examples):
export REGISTRY_HOST=${REGISTRY_HOST:-192.168.1.12}
export REGISTRY_PORT_NODE=${REGISTRY_PORT_NODE:-30500}

curl -s "http://${REGISTRY_HOST}:${REGISTRY_PORT_NODE}/v2/_catalog" | jq
# Optional: run the included healthcheck
scripts/registry-healthcheck.sh --wait 5 --json
```

1. One-command quickstart (automated)

```bash
# Runs checks and offers optional setup steps for builders and .env
bash scripts/dev-quickstart.sh
```

1. Build + deploy (fast path)

```bash
# Use parameterized registry value (example)
export REGISTRY_URL="${REGISTRY_HOST:-192.168.1.12}:${REGISTRY_PORT_NODE:-30500}"
export IMAGE_NAME=myapp
# Build locally for your arch and load (fast development loop)
docker buildx build --platform linux/amd64 -f Dockerfile -t ${REGISTRY_URL}/${IMAGE_NAME}:dev --load .
# Or full multi-arch (uses distributed builder)
docker buildx build --builder distributed-builder --platform linux/amd64,linux/arm64 -t ${REGISTRY_URL}/${IMAGE_NAME}:latest --push .

# Update deployment
kubectl set image deployment/${IMAGE_NAME} ${IMAGE_NAME}=${REGISTRY_URL}/${IMAGE_NAME}:latest
kubectl rollout status deployment/${IMAGE_NAME}
```

1. Helpful commands

- Run unit tests: `make test-quick`
- Run linter: `make precommit`
- Build smoke test (CI): `./scripts/ci/smoke-distributed-build.sh`


Where to go next (details):

- Build & Deploy workflows: `docs/2_how-to/BUILD_AND_DEPLOY.md`
- Troubleshooting / Registry TLS: `docs/2_how-to/setup/Registry_TLS_Complete_Setup.md`
- Developer Onboarding (full guide): `docs/2_how-to/dev/Developer_Onboarding.md`

---

> Tip: Use the Quickstart for the first run; the full Onboarding doc contains rationale, advanced options, and security notes for cluster administrators.
