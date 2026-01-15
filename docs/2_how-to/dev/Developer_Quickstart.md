---
title: "Developer Quickstart"
summary: "Get started with Fluxibri in 5 minutes"
updated: 2026-01-15
---

# Developer Quickstart

From zero to running in 5 minutes. For detailed setup, see [Developer Onboarding](Developer_Onboarding.md).

## Prerequisites

- Docker 24+ with Buildx
- kubectl with cluster access
- git, make, jq

## 1. Clone & Configure

```bash
git clone git@github.com:fluxibri/fluxibri_core.git
cd fluxibri_core
```

## 2. Verify Environment

```bash
cd deploy/k3s
make verify      # Check prerequisites
make cluster-doctor  # Check cluster health
```

## 3. Build & Deploy

```bash
# Build multi-arch image
make build-multiarch IMAGE=montage-ai TAG=dev

# Deploy to cluster
make deploy-montage-ai
```

## 4. Verify Deployment

```bash
make montage-ai-status  # Check pods
make montage-ai-logs    # Stream logs
```

## Quick Reference

| Command | Description |
|---------|-------------|
| `make help` | List all commands |
| `make cluster-doctor` | Health check |
| `make ns` | List namespaces |
| `make logs NS=<ns> APP=<app>` | Stream logs |
| `make shell NS=<ns> APP=<app>` | Open shell |

## Troubleshooting

```bash
# Pod not starting?
make events  # Check cluster events
kubectl describe pod -n <ns> <pod>

# Image pull issues?
make registry-status
curl -s http://<registry-ip>:30500/v2/_catalog | jq
```

## Next Steps

- [Developer Onboarding](Developer_Onboarding.md) - Complete setup guide
- [DX Quick Reference](DX_Quick_Reference.md) - All commands
- [BUILD_AND_DEPLOY.md](../BUILD_AND_DEPLOY.md) - Build workflows
