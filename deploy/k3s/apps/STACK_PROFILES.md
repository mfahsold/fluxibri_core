---
title: "App Stack Profiles (Core vs. Optional)"
summary: "Selective deployment guide: base services vs. optional heavy apps."
updated: 2026-03-06
---

# App Stack Profiles

Goal: run only the essential pods by default and keep everything else opt-in.
Following [Klotz et al., Nature 2021](https://doi.org/10.1038/s41586-021-03380-y) — default to minimal, explicit opt-in for optional apps.

## Base Services (Essential)

Minimal services required for cluster operation:

| Service | Path | Purpose |
|---|---|---|
| `shared-storage` | `deploy/k3s/apps/shared-storage/` | Persistent volume claims |
| `search` / SearXNG | `deploy/k3s/apps/search/` | Local web search (MCP) |

```bash
# Deploy base only
kubectl apply -k deploy/k3s/apps/base/
```

## Core Profile

Full AI chat experience — Open WebUI + LLM backend + memory:

| Service | Path | Purpose |
|---|---|---|
| `open-webui` | `deploy/k3s/apps/open-webui/` | Chat UI + Fluxibri UX |
| `cognee-mcp-user-proxy` | `deploy/k3s/core/cognee/` | Eternal memory (GraphRAG) |
| `static-assets` | `deploy/k3s/apps/static-assets/` | UX media serving (nginx) |

```bash
kubectl apply -k deploy/k3s/apps/base/
kubectl apply -k deploy/k3s/apps/open-webui/
kubectl apply -k deploy/k3s/apps/static-assets/
```

## Optional Workloads (leave undeployed unless needed)

| Service | Path | Notes |
|---|---|---|
| n8n | `deploy/k3s/apps/n8n/` | Workflow automation |
| ComfyUI | `deploy/k3s/apps/comfyui/` | Image gen — prefer KEDA/scale-to-zero |
| Immich | `deploy/k3s/apps/immich/` | Photo management |
| Portainer | `deploy/k3s/apps/portainer/` | K8s UI |
| MinIO | `deploy/k3s/apps/minio/` | Local S3 — only if needed |
| voice | `deploy/k3s/apps/voice/` | TTS/STT service |
| dashboard | `deploy/k3s/apps/dashboard/` | Splash page |

```bash
# Deploy all optional apps (discouraged — prefer selective)
kubectl apply -k deploy/k3s/apps/optional/

# Remove unused optional apps
kubectl delete -f deploy/k3s/apps/immich/ --ignore-not-found
kubectl delete -f deploy/k3s/apps/portainer/ --ignore-not-found
```

## Makefile Shortcuts

```bash
make deploy-core          # Core infra only
kubectl apply -k deploy/k3s/apps/  # Full stack (all apps)
```

## Anti-Addition-Bias

**Question before deploying optional services:** "Do we actively need this, or are we adding it 'just in case'?"

- **Default to Minimal** — Start with base services only
- **Explicit Opt-In** — Add optional apps when needed
- **Regular Audit** — Remove unused services (saves resources and mental overhead)

## Notes

- Profiles are documentation-only; no default kustomization deploys everything.
- For ComfyUI, always prefer KEDA/scale-to-zero manifests to avoid idle GPU burn.
- SearXNG is **core** (required for Open WebUI web search MCP integration).
- Cognee `cognee-mcp-user-proxy` is **core** for Eternal Memory in Open WebUI.
