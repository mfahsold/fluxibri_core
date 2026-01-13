# Montage AI - Canary Deployment Runbook

This runbook documents steps to deploy a canary of `montage-ai` into the cluster when the canonical internal registry is unavailable, or to verify registry access and credentials for normal push-and-deploy.

---

## Quick verification

1. Check registry reachability from build host (use placeholders so examples are environment-agnostic):

```bash
# Set these environment variables for your environment (examples):
export REGISTRY_HOST=${REGISTRY_HOST:-192.168.1.12}
export REGISTRY_PORTS=${REGISTRY_PORTS:-5000,30500}

# Basic TCP/HTTP check (example):
./scripts/check-registry.py "$REGISTRY_HOST" --ports "$REGISTRY_PORTS"
```

2. If registry requires authentication, use a secure secret mechanism and create a k8s secret (example using env vars):

```bash
export REGISTRY_USER=your-user
export REGISTRY_PASS='...'
export REGISTRY_PORT=${REGISTRY_PORT:-5000}

# Docker login (CI-friendly example)
echo "$REGISTRY_PASS" | docker login "$REGISTRY_HOST:$REGISTRY_PORT" --username "$REGISTRY_USER" --password-stdin

# Create k8s pull secret (example)
kubectl create secret docker-registry registry-credentials -n montage-ai \
  --docker-server="$REGISTRY_HOST:$REGISTRY_PORT" \
  --docker-username="$REGISTRY_USER" \
  --docker-password="$REGISTRY_PASS"
```

> Tip: Prefer storing creds in GitHub Actions secrets, Vault, or sealed-k8s secrets; provide the secret name to CI (e.g., `REGISTRY_CREDENTIALS`).

## Short-term fallback: Node image import (no registry)

- Build and save image on the build host (example):

```bash
docker build -t montage-ai:${TAG} .
docker save montage-ai:${TAG} -o montage-ai-${TAG}.tar
```

- Copy and import on the node(s):

```bash
scp montage-ai-${TAG}.tar user@<NODE_IP>:/tmp/
ssh user@<NODE_IP> "sudo ctr -n=k8s.io images import /tmp/montage-ai-${TAG}.tar"
```

- See `scripts/load-image-to-cluster.sh` in the `montage-ai` repo for a sample implementation (scp + ssh + `ctr import`).

## Mid-term fallback: GHCR mirror

- Optionally push canary images to GHCR as an alternate target. Use environment variables in CI to set `GHCR_REGISTRY` (e.g., `ghcr.io/<org>`). If accepted, CI will set `GHCR_REGISTRY` and push a mirrored image when registry push fails. This can be enabled via a small `k8s-canary` workflow which reads `deploy/config.env` (or environment overrides) for registry targets.

## Documentation & Automation

- If you approve fallbacks and placeholder-driven doc updates, we can open a PR to add a `k8s-canary` workflow and a small helper action to optionally push to GHCR. The workflow will read `deploy/config.env` or environment overrides for registry targets.

## Requests for infra owners

- Confirm whether the canonical registry host:port should be `${REGISTRY_HOST}:${REGISTRY_PORT}` (e.g., `192.168.1.12:5000` or `:30500`) and whether that host is reachable from CI builders.
- If registry requires credentials, confirm the preferred secret storage mechanism (GitHub Actions secrets, Vault path, or k8s sealed secret) and the canonical secret name to use in docs/CI.
- If the registry cannot be activated, confirm acceptance of the node import or GHCR fallback approach and provide a node list and SSH access policy if a node import workflow is needed.

## References

- `montage-ai` changes: `deploy/config.env`, `scripts/check-registry.py`, `scripts/load-image-to-cluster.sh` (see branch `chore/centralize-registry` in `mfahsold/montage-ai` repo).
- PR with centralization & scanner in montage-ai: https://github.com/mfahsold/montage-ai/pull/11
