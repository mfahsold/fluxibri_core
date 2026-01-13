---
title: "MCP Multi-Arch Deployment"
summary: "Build, push, and deploy MCP servers as multi-arch images to the local registry only."
updated: 2026-01-07
---

## Goals
- Local-only workflow (no GitHub Actions or external registries)
- Single manifest per service (linux/amd64 + linux/arm64)
- Reproducible builds, DRY config, quick verification

## Prerequisites
- Docker with Buildx enabled (`docker buildx ls` works)
- Access to the local registry `192.168.1.12:5000`
- Optional: tuned BuildKit config at `buildkitd.toml`

## Build and Push (multi-arch)
1) Prepare a builder if none exists (one-time):
```
docker buildx create --name fluxibri --driver docker-container --bootstrap --use --config buildkitd.toml
```
2) Build and push all MCP servers (filesystem, fetch, git, searxng):
```
make build-mcp-all \
  MCP_REGISTRY=192.168.1.12:5000 \
  MCP_NAMESPACE=fluxibri \
  MCP_VERSION=latest \
  MCP_PLATFORMS=linux/amd64,linux/arm64
```
- Uses `deploy/k3s/core/mcp-servers/build.hcl` for bake definitions.
- Override `MCP_VERSION` for semver tags (e.g., `v0.4.0`).

3) Optional: inspect the pushed manifest:
```
docker buildx imagetools inspect 192.168.1.12:5000/fluxibri/mcp-searxng:latest
```

## Deploy to the cluster
```
kubectl apply -k deploy/k3s/core/mcp-servers
kubectl rollout status deployment/mcp-filesystem
kubectl rollout status deployment/mcp-fetch
kubectl rollout status deployment/mcp-git
kubectl rollout status deployment/mcp-searxng
```

## Smoke test
```
make mcp-smoke MCP_NAMESPACE=default
```
- Runs quick health checks via `deploy/k3s/core/mcp-servers/smoke-tests.sh`.

## Registry hygiene (local)
- Keep only needed tags: use registry GC or `buildx imagetools prune` as needed.
- Prefer semver tags for manifests; keep `latest` only for manual smoke tests.
