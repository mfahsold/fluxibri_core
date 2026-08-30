---
title: "Service Deployment Quickstarts"
summary: "Concise setup pointers for core services with canonical deployment flow"
updated: 2026-08-30
---


## Service Deployment Quickstarts

This guide is intentionally **short**. It points to the canonical deployment flow and the service-specific configuration locations.

## Canonical Deployment (all services)

Use the Fluxibri CLI only to build and push an image:

```bash
go run ./cmd/fluxibri deployment deploy <service> --build
```

For a Cluster mutation, do not use the CLI default or `--apply` modes. Inspect
the context, validate, review the diff, and use an approved scoped K3s Make
target or declarative change contract. Full details:
[Canonical Deployment](CANONICAL_DEPLOYMENT.md).

## Core Services (where to configure)

### SearXNG (Search)

- Kustomize: [deploy/k3s/apps/search/](../../../deploy/k3s/apps/search/)
- Verify pods: `kubectl get pods -n search`
- Service endpoints: `kubectl get svc -n search`

### Open WebUI

- Kustomize: [deploy/k3s/apps/open-webui/](../../../deploy/k3s/apps/open-webui/)
- Verify pods: `kubectl get pods -n open-webui`
- Service endpoints: `kubectl get svc -n open-webui`

### ComfyUI

- Kustomize: [deploy/k3s/apps/comfyui/](../../../deploy/k3s/apps/comfyui/)
- Verify pods: `kubectl get pods -n comfyui`
- Service endpoints: `kubectl get svc -n comfyui`

## Local Compose (optional)

For local testing with docker compose, see the compose files under [deploy/compose/](../../../deploy/compose/).
Use `docker compose ps` to discover bound ports instead of hardcoding values.

## Troubleshooting (canonical)

- Cluster health & diagnostics: [docs/2_how-to/dev/DX_Quick_Reference.md](../dev/DX_Quick_Reference.md)
- Environment setup: [docs/2_how-to/dev/Environment_Setup.md](../dev/Environment_Setup.md)
