---
title: "Cognee GraphRAG AI Stack"
updated: 2026-03-11
---

# Cognee GraphRAG AI Stack

Cognee provides **Eternal Memory** for the cluster — a multi-tenant knowledge graph powered by vector search + graph traversal, integrated with Open WebUI via LiteLLM SSE injection.

## Components

| Deployment | Port | Role |
| :--- | :--- | :--- |
| `cognee-mcp` | 8000 | GraphRAG backend (upstream `cognee/cognee-mcp:main`) |
| `cognee-mcp-user-proxy` | 8010 | SSE proxy – LiteLLM injects as tool for every user |
| `embedding-server` | 8000 | Local `intfloat/multilingual-e5-large-instruct` embeddings (1024 dims) |
| `ingest-status-api` | 8090 | Real-time ingestion status (progress, errors) |
| `ingest-watcher` | — | Watches `cognee-inputs-pvc`, triggers ingestion on new files |

## Deploy

```bash
# Apply full Cognee stack
make -C deploy/k3s deploy-cognee

# Or directly
kubectl apply -k deploy/k3s/core/cognee/

# Verify
kubectl get pods -n default | grep -E "cognee|embedding|ingest"
```

## Remove

```bash
make -C deploy/k3s undeploy-cognee
```

## Configuration

All environment variables are set via Kubernetes Secrets and ConfigMaps:

| Variable | Source | Notes |
| :--- | :--- | :--- |
| `LLM_PROVIDER` | `cognee-mcp` env | Set to `openai` (uses LiteLLM) |
| `LLM_MODEL` | `cognee-mcp` env | `eco` / `perf` / `heavy` via LiteLLM |
| `OPENAI_BASE_URL` | `cognee-mcp` env | Points to LiteLLM in `llama-box-system` |
| `EMBEDDING_PROVIDER` | `cognee-mcp` env | `custom` — uses local embedding-server |
| `CUSTOM_EMBEDDING_URL` | `cognee-mcp` env | `http://embedding-server.default.svc.cluster.local:8000/v1` |
| `EMBEDDING_DIMENSIONS` | `cognee-mcp` + `ingest-watcher` env | Must match embedding backend output dimension (`1024`) |

Embedding contract best practice:

- Keep `EMBEDDING_MODEL`, `EMBEDDING_ENDPOINT`, and `EMBEDDING_DIMENSIONS` aligned across `cognee-mcp` and `ingest-watcher`.
- If dimension changes are intentional, rotate or rebuild the LanceDB dataset/schema before new ingests.

> **Never hardcode** the LiteLLM or embedding service URLs — always reference `config-global.yaml` or the in-cluster DNS name.

## SSE Integration with LiteLLM

The `cognee-mcp-user-proxy` is injected as an MCP tool by LiteLLM:

```
User → Open WebUI → LiteLLM (port 4000) → cognee-mcp-user-proxy (SSE :8010) → cognee-mcp (:8000)
```

Configure this in `deploy/k3s/llama-box/litellm.yaml` → `mcp_servers`.

## Storage

| PVC | StorageClass | Mount | Notes |
| :--- | :--- | :--- | :--- |
| `cognee-data-pvc` (5 Gi) | `local-path` | `/app/.cognee_system` | Knowledge graph + vector DB |
| `cognee-inputs-pvc` (5 Gi) | `local-path` | `/cognee-inputs` | Drop files here for ingestion |

> ⚠️ Both PVCs use `local-path` — they bind to the node where the pod is first scheduled.
> Avoid nodes with disk pressure (`FreeDiskSpaceFailed` events = bad landing zone).
> Preferred targets: `codeai-fluxibriserver` or `codeai-esprimo-q958`.

## Verify Health

```bash
# Check proxy SSE endpoint
kubectl port-forward -n default svc/cognee-mcp-user-proxy 8010:8010
curl http://localhost:8010/health

# Check ingest status
curl http://localhost:8090/status   # after port-forward svc/ingest-status-api 8090:8090
```

## Related Docs

- [CLUSTER_STATE.md](../../CLUSTER_STATE.md) — MCP Server Fleet table
- [DEVELOPER_QUICKSTART.md](../../../../DEVELOPER_QUICKSTART.md) — Cluster Services table
- [docs/2_how-to/integrate/MCP_User_Context_Integration.md](../../../../docs/2_how-to/integrate/MCP_User_Context_Integration.md)
