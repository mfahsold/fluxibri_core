---
title: "Fluxibri Command Reference"
summary: "Consolidated reference for all fluxibri CLI commands"
updated: 2026-03-05
---

# Fluxibri Command Reference

This document is the **single source of truth** for all Fluxibri CLI
commands.

## Command Patterns

Choose the right command pattern for your situation:

| Pattern | When to Use | Example |
| :--- | :--- | :--- |
| `fluxibri` | Binary available in PATH | `fluxibri deployment deploy` |
| `go run ./cmd/fluxibri` | Development (no binary) | `go run ./cmd/fluxibri cluster status` |

---

## Deployment Commands

### `fluxibri deployment deploy`

Unified deployment command that handles building multi-arch images, pushing to the cluster registry, and applying Kustomize manifests.

```bash
# Build, push, and deploy a service
fluxibri deployment deploy <service-name>

# Build and push ONLY
fluxibri deployment deploy <service-name> --build

# Deploy ONLY (skip build/push)
fluxibri deployment deploy <service-name> --apply

# Specify a variant (e.g., rocm for AMD GPUs)
fluxibri deployment deploy llama-cpp --variant rocm
```

### `fluxibri deployment undeploy`

Removes a service from the cluster using its kustomization manifests.

```bash
# Remove a service from the cluster
fluxibri deployment undeploy <service-name>
```

---

## Cluster Operations

### `fluxibri cluster services`

Discover reachable URLs for services running in the cluster (Ingress hosts and NodePort IPs).

```bash
# List all discovered service URLs
fluxibri cluster services

# Filter by service name
fluxibri cluster services llama-box
```

### `fluxibri cluster status`

Provides a high-level summary of the cluster health, including node status and critical pod availability.

```bash
# Show cluster status summary
fluxibri cluster status
```

---

## Energy Management

### `fluxibri energy set`

Manually override the cluster's energy steering mode. Requires a running `orchestrator` service.

```bash
# Set mode to eco (efficiency)
fluxibri energy set eco

# Set mode to performance (speed)
fluxibri energy set performance

# Dry run mode
fluxibri energy set performance --dry-run
```

---

## Infrastructure Commands (Legacy/Internal)

### `make` (deploy/k3s)

The `Makefile` in `deploy/k3s` remains the primary tool for core infrastructure deployment.

```bash
cd deploy/k3s
make deploy-core    # Deploy essential services
make health         # Comprehensive cluster diagnosis
```

---

## Related Documentation

- **[Developer Quickstart](../../DEVELOPER_QUICKSTART.md)** - Get cluster running today
- **[AGENTS.md](../../AGENTS.md)** - Architecture and philosophy
- **[Service Endpoints](Service_Endpoints.md)** - Canonical ports and IPs
