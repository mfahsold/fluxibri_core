---
title: "Developer Build Quickstart"
summary: "Minimal, copy/paste build → push → deploy flow (multi-arch) for Fluxibri"
updated: 2026-01-12
---

# Developer Build Quickstart ✅

This short guide shows the minimal commands to build, push (multi-arch), and deploy a canary image to the local Fluxibri cluster.

Prerequisites

- SSH access to builder nodes (see `scripts/ops/setup-passwordless-ssh.sh`)
- BuildKit / docker buildx available
- Registry (examples use environment variables): `${REGISTRY_HOST:-192.168.1.12}:${REGISTRY_PORT_CLUSTER:-5000}` (ClusterIP) and `${REGISTRY_HOST:-192.168.1.12}:${REGISTRY_PORT_NODE:-30500}` (NodePort)

> Canonical defaults: `REGISTRY_HOST=192.168.1.12`, `REGISTRY_PORT_CLUSTER=5000`, `REGISTRY_PORT_NODE=30500`

If registry uses TLS, ensure CA is installed at `/etc/rancher/k3s/registry-ca.crt` on all nodes (see `deploy/k3s/registry-tls-secure/`)

1) Build multi-arch image and push (example)

```bash
# Example: build for amd64 + arm64 and push to local registry (preferred)
# If 30500 is blocked on some hosts, the repo exposes a fallback NodePort (30501)
# Use the helper to detect which NodePort works from your host:
#   scripts/ops/registry-fallback.sh

# Build + push (example - run from a machine with network access to the registry):
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --push \
  -t ${REGISTRY_HOST}:${REGISTRY_PORT_CLUSTER:-5000}/myorg/myapp:canary \
  .

# Quick verification (replace port with the preferred NodePort if needed)
curl "https://${REGISTRY_HOST}:${REGISTRY_PORT_NODE:-30500}/v2/_catalog" --cacert /etc/rancher/k3s/registry-ca.crt | jq
```

2) Create imagePullSecret (if registry requires auth)

```bash
kubectl create secret docker-registry regcred \
  --docker-server=${REGISTRY_HOST}:${REGISTRY_PORT_NODE:-30500} \
  --docker-username=<user> --docker-password=<token> --docker-email=dev@example.com

# Use in a deployment
kubectl patch serviceaccount default -p '{"imagePullSecrets":[{"name":"regcred"}]}'
```

3) Deploy canary (example)

```bash
kubectl -n montage-ai set image deployment/montage-ai montage-ai=${REGISTRY_HOST}:${REGISTRY_PORT_NODE:-30500}/myorg/myapp:canary
kubectl -n montage-ai rollout status deployment/montage-ai
```

Troubleshooting (quick)
- `curl https://192.168.1.12:30500/v2/_catalog --cacert /etc/rancher/k3s/registry-ca.crt` → registry health
- On node: `sudo cat /etc/rancher/k3s/registries.yaml` and ensure `tls.ca_file` points to `/etc/rancher/k3s/registry-ca.crt`
- If kubelet shows ImagePullBackOff: check `kubectl describe pod` and `journalctl -u k3s-agent -n 200` on the node
- If some nodes can pull while others cannot: run `scripts/ops/registry-troubleshoot.sh` and verify NAT rules (`sudo nft list table ip nat`) and `k3s` service status on each node

Fallbacks
- Use GHCR as an alternate target if local registry unavailable (`ghcr.io/<org>/<repo>`)
- Node import: `docker save` → `scp` → `ctr -n k8s.io images import` on node (automation exists in `scripts/ops/`)

Links
- Registry TLS guide: `docs/2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md`
- Distributed build guide: `docs/3_reference/REGISTRY_BUILD_QUICKREF.md`

---

If you'd like, I can extend this with a short CI example (Tekton pipeline or your preferred CI) and add a smoke test that verifies the registry using the CA before the build step.
