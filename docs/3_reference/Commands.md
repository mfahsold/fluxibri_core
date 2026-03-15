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

## Open WebUI Operations

### `fluxibri webui status`

Shows Open WebUI deployment/service/ingress state in the target namespace.

```bash
# Check Open WebUI health primitives
fluxibri webui status
```

### `fluxibri webui setup`

Runs the canonical Open WebUI REST setup script inside the live Open WebUI pod.

```bash
# Apply OpenAI/LiteLLM and model defaults inside Open WebUI
fluxibri webui setup
```

### `fluxibri webui bootstrap-org`

Bootstraps identity, roles, and groups via declarative JSON spec.

```bash
# Use default bootstrap profile
fluxibri webui bootstrap-org

# Use explicit identity spec + admin credentials
fluxibri webui bootstrap-org \
	--spec ./examples/openwebui-identity-spec.json \
	--admin-email admin@fluxibri.lan \
	--admin-password '<secret>'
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

## Ingestion Commands

Specialized tools for the Cognee + Docling ingestion pipeline.

### `fluxibri-ingest.py` (Developer CLI)

Direct access to the ingestion pipeline lifecycle. Located in `scripts/fluxibri-ingest.py`.

```bash
# List all active and past ingestion jobs
python3 scripts/fluxibri-ingest.py list

# Trigger a manual file upload (mock/test)
python3 scripts/fluxibri-ingest.py upload <file_path>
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
