---
title: "DRY MCP Server Configuration"
summary: "Kustomize base + overlays pattern for MCP servers"
updated: 2026-01-06
---

# MCP Server Kustomize Structure

## Overview

This directory uses **Kustomize base + overlays** pattern to eliminate duplication across MCP server deployments.

## Structure

```
mcp-servers/
├── base/
│   ├── kustomization.yaml          # Common configuration
│   └── mcp-server-template.yaml    # Base template (ServiceAccount, RBAC, Deployment, Service, PDB)
├── overlays/
│   ├── filesystem/
│   │   └── kustomization.yaml      # Filesystem-specific overrides
│   ├── fetch/
│   │   └── kustomization.yaml      # Fetch-specific overrides
│   └── git/
│       └── kustomization.yaml      # Git-specific overrides
└── README.md (this file)
```

## Base Template

**File:** `base/mcp-server-template.yaml`

Defines common resources for all MCP servers:
- ServiceAccount with minimal RBAC
- ClusterRole for pod/log access
- ConfigMap for server configuration
- Service (ClusterIP) + Headless Service
- Deployment with:
  - 2 replicas (default)
  - Pod anti-affinity
  - Security context (non-root, restricted)
  - Resource limits (small tier: 100m CPU, 256Mi RAM)
- PodDisruptionBudget (minAvailable: 1)

## Overlays

Each MCP server uses a **Kustomize overlay** to customize the base:

### Filesystem Overlay

```yaml
images:
  - newName: registry.registry.svc.cluster.local:5000/fluxibri/mcp-filesystem

patches:
  - command: ["node", "dist/index.js", "/workspace"]
  - env:
      ALLOWED_PATHS: "/workspace,/data"
```

### Fetch Overlay

```yaml
images:
  - newName: registry.registry.svc.cluster.local:5000/fluxibri/mcp-fetch

replicas: 3  # Scaled up for HTTP requests

patches:
  - command: ["python", "-m", "mcp_server_fetch"]
```

## Deployment

**Option 1: Deploy individual server**
```bash
kubectl apply -k overlays/filesystem/
kubectl apply -k overlays/fetch/
kubectl apply -k overlays/git/
```

**Option 2: Deploy all servers**
```bash
# From parent directory (mcp-servers/)
kubectl apply -k .
```

## Adding New MCP Server

1. Create overlay directory: `overlays/myserver/`
2. Create `kustomization.yaml`:
   ```yaml
   bases:
     - ../../base
   nameSuffix: -myserver
   images:
     - newName: registry.registry.svc.cluster.local:5000/fluxibri/mcp-myserver
   patches:
     - target:
         kind: Deployment
       patch: |-
         - op: replace
           path: /spec/template/spec/containers/0/command
           value: ["myserver-binary"]
   ```
3. Deploy: `kubectl apply -k overlays/myserver/`

## Benefits (DRY)

### Before (Duplicated)
- ❌ 3 separate deployment files (filesystem, fetch, git)
- ❌ 3 separate RBAC files
- ❌ 3 separate ConfigMaps
- ❌ 3 separate Services
- ❌ ~600 lines of YAML total
- ❌ Changes require updating 3 files

### After (Base + Overlays)
- ✅ 1 base template (~200 lines)
- ✅ 3 small overlays (~30 lines each)
- ✅ ~290 lines total (51% reduction)
- ✅ Changes update base once, propagate to all servers

## Legacy Files

The following files are **deprecated** (kept for migration reference):
- `mcp-filesystem-deployment.yaml` (174 lines) → use `overlays/filesystem/`
- `mcp-fetch-deployment.yaml` (212 lines) → use `overlays/fetch/`
- `mcp-git-deployment.yaml` (180+ lines) → use `overlays/git/`

**Migration:** Test overlays, then archive legacy files to `archive/mcp-legacy-2026-01-06/`

## Registry Reference

All images reference the **global registry** via Kustomize transformation:

```yaml
# config-global.yaml (single source of truth)
registry:
  url: "registry.registry.svc.cluster.local:5000"
  images:
    mcp_filesystem: "registry.registry.svc.cluster.local:5000/fluxibri/mcp-filesystem"
    mcp_fetch: "registry.registry.svc.cluster.local:5000/fluxibri/mcp-fetch"
```

## Testing

```bash
# Dry-run to see generated manifests
kubectl kustomize overlays/filesystem/ | less

# Validate before apply
kubectl apply --dry-run=client -k overlays/filesystem/

# Deploy and verify
kubectl apply -k overlays/filesystem/
kubectl wait --for=condition=Ready pod -l app=mcp-filesystem --timeout=60s
```

## See Also

- [AGENTS.md](../../../../../AGENTS.md) - MCP integration overview
- [VS_Code_MCP_Integration.md](../../../../../docs/2_how-to/deploy/VS_Code_MCP_Integration.md) - Usage guide
- [config-global.yaml](../../config-global.yaml) - Global configuration source
