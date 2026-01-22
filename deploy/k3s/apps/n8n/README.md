---
title: "n8n Workflow Automation"
updated: 2026-01-09
---

# n8n Workflow Automation

This directory contains the manifests for deploying **n8n**, a workflow automation tool that integrates with Fluxibri's AI capabilities.

## Architecture

- **n8n**: The main application (stateless).
- **Postgres**: Dedicated database for storing workflows, execution history, and user credentials.
- **Ingress**: Exposed via `n8n.fluxibri.lan` (configured in `core/networking`).

## Files

- **`n8n.yaml`**: The core deployment manifest. Includes:
    - `Deployment` (n8n): The workflow engine.
    - `Deployment` (postgres-n8n): The database sidecar.
    - `Service` objects for internal communication.
    - `PersistentVolumeClaim` for database storage.
- **`n8n-config.yaml`**: Configuration (`ConfigMap`) and secrets (`Secret`).
    - **Note**: In production, secrets should be managed via External Secrets Operator.

## Usage

To deploy n8n:
```bash
kubectl apply -f deploy/k3s/apps/n8n/
```

## Integration with Fluxibri

n8n can access the Exo distributed inference API internally via:
- **URL**: `http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1`
- **API Key**: (Not required for internal cluster access)
- **Models**: See available models via `http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1/models`

For workflow integration:
1. Use the **HTTP Request** node in n8n
2. Set URL to Exo endpoint above
3. Configure as OpenAI-compatible API (Chat Completions, Embeddings, etc.)

## Default Credentials

- **User**: `admin`
- **Password**: `Ham2025c0deA1` (Change this in `n8n-config.yaml` or via UI immediately!)
