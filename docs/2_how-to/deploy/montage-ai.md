# Montage AI - Canary Deployment Runbook

This runbook documents steps to deploy a canary of `montage-ai` into the cluster when the canonical internal registry is unavailable, or to verify registry access and credentials for normal push-and-deploy.

## Quick verification

1. Check registry reachability from build host (use placeholders or environment variables):

```bash
# Set canonical registry variables (examples):
export REGISTRY_HOST=${REGISTRY_HOST:-192.168.1.12}
export REGISTRY_PORT_NODE=${REGISTRY_PORT_NODE:-30500}   # NodePort (external)
export REGISTRY_PORT_CLUSTER=${REGISTRY_PORT_CLUSTER:-5000} # ClusterIP (internal)

# Basic TCP/HTTP check (example):
./scripts/check-registry.py "$REGISTRY_HOST" --ports "$REGISTRY_PORT_NODE,$REGISTRY_PORT_CLUSTER"
```

1. If registry requires authentication, please provide the preferred secret storage (GitHub Actions secret name, Vault path, or k8s secret).

```bash
# Example: recommended CI -> GitHub Actions secrets, then create a k8s pull secret for image pulls
# (replace values or reference GH Actions secrets in workflow)
kubectl create secret docker-registry regcred \
  --docker-server="${REGISTRY_HOST}:${REGISTRY_PORT_NODE}" \
  --docker-username="${REGISTRY_USER}" \
  --docker-password="${REGISTRY_PASSWORD}" \
  --docker-email="${REGISTRY_EMAIL}" \
  -n montage-ai
```

Suggested secret names for CI: `REGISTRY_URL`, `REGISTRY_USERNAME`, `REGISTRY_PASSWORD`, `REGISTRY_EMAIL`.

> Recommendation: prefer GitHub Actions secrets for CI workflows and SealedSecrets/Vault for long-term cluster-managed credentials (adjust per infra policy).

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

- Optionally push canary images to GHCR as an alternate target. If accepted, CI will set `GHCR_REGISTRY` and push a mirrored image when registry push fails.

## Documentation & Automation

- If you approve fallbacks, we will open a PR to add a `k8s-canary` workflow and a small helper action to optionally push to GHCR. The workflow will read `deploy/config.env` or environment overrides for registry targets.

- We have added a local check script `scripts/checks/check_registry_literals_changed.sh` and a CI wrapper `scripts/checks/check_registry_literals_repo.sh` that detect newly introduced hardcoded registry literals in changed files. These are **integrated** into the Tekton `k8s-canary` pipeline via the `check-registry-literals` Task and should be included as a gate to prevent new hardcoded examples (the Task runs early and fails the pipeline on violations).

## Requests for infra owners

- Confirm whether registry `<CONTROL_PLANE_IP>` should be reachable from CI builders, and if so, provide connection/credential details and the preferred secret storage mechanism.
- If registry cannot be activated, confirm acceptance of the node import or GHCR fallback approach and provide a node list and SSH access policy.

## References

- `montage-ai` changes: `deploy/config.env`, `scripts/check-registry.py`, `scripts/load-image-to-cluster.sh` (see branch `chore/centralize-registry` in `mfahsold/montage-ai` repo).

---

If you want, I can follow up with a PR that adds this runbook to the docs and a small set of automation templates (GHCR push + k8s canary deploy).
