---
title: "Fluxibri Command Reference"
summary: "Consolidated reference for all fluxibri CLI commands"
updated: 2026-08-30
---

# Fluxibri Command Reference

This document is the **single source of truth** for all Fluxibri CLI
commands.

## Command Patterns

Choose the right command pattern for your situation:

| Pattern | When to Use | Example |
| :--- | :--- | :--- |
| `fluxibri` | Binary available in PATH | `fluxibri deployment deploy <service> --build` |
| `go run ./cmd/fluxibri` | Development (no binary) | `go run ./cmd/fluxibri cluster status` |

---

## Deployment Commands

### `fluxibri deployment deploy`

The CLI can build/push images and also implements imperative apply modes. Only
the build-only form is a supported entrypoint in the current operator policy:

```bash
# Build and push ONLY
fluxibri deployment deploy <service-name> --build

# The existing --apply option is not the canonical Cluster apply path because
# it bypasses the required K3s context/validate/diff sequence.

# Specify a variant (e.g., rocm for AMD GPUs)
fluxibri deployment deploy llama-cpp --build --variant rocm
```

For any Cluster mutation, use the K3s Makefile in this order instead:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating. A service-specific rollout requires an
approved declarative K3s target or change contract; do not use the CLI default
or `--apply` mode as a substitute.

### `fluxibri deployment undeploy`

This command removes a service through an imperative cluster action. It is not
a canonical rollout/rollback path until it has the same explicit K3s
preflight, diff, approval, and rollback contract.

```bash
# Technical command reference only; do not use without an approved change path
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

## Cluster operations

### `make` (deploy/k3s)

The K3s Makefile owns Cluster operations, but a deployment target is never a
standalone first command. Inspect context, validate, and review the diff before
the explicitly mutating reconciliation step:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating. `deploy-core` and other scoped targets may be
used only after this sequence and an approved declarative change contract; do
not treat them as a generic primary deployment shortcut. See
[Canonical build and Cluster reconciliation](../2_how-to/deploy/CANONICAL_DEPLOYMENT.md).

---

## Related Documentation

- **[Developer Quickstart](../../DEVELOPER_QUICKSTART.md)** - Get cluster running today
- **[AGENTS.md](../../AGENTS.md)** - Architecture and philosophy
- **[Service Endpoints](Service_Endpoints.md)** - Canonical ports and IPs
