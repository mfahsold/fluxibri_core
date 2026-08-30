---
title: "Open WebUI Deployment"
summary: "Deploy the Open WebUI interface through the explicit Compose UI profile or the K3s application stack"
updated: 2026-08-30
---

# Open WebUI Deployment

Open WebUI is the end-user interface. It is not the native Pi coding-agent path and does not own llama.cpp model lifecycle on the workstation.

## Capability boundary

The `ui` profile provides Open WebUI and built-in document RAG through its health-gated `embedding-server` dependency. The local `cognee` profile retains backend services only; it does not register web search or persistent Cognee memory in Open WebUI. Those end-user capabilities are accepted only through configured Cluster services.

| Surface | `ui` profile | Configured Cluster services |
|---|---|---|
| Chat and model discovery | yes | yes |
| Conversation persistence | yes | yes |
| File upload and built-in document RAG | yes, through `embedding-server` | yes |
| GraphRAG ingestion | no | yes, after service acceptance |
| Web search and persistent memory tools | no | yes, when configured, healthy, and accepted |

Never infer an optional integration's availability from the Open WebUI container being healthy.

## Docker Compose

Validate and start the lean inference core, then opt into UI:

```bash
cd deploy/compose
docker compose config --quiet
docker compose up -d litellm llama-box
docker compose --profile ui up -d open-webui
docker compose ps
```

The local `cognee` profile starts backend components for operator work, but does not make its tools available in Open WebUI:

```bash
docker compose --profile ui --profile cognee up -d
docker compose --profile ui --profile cognee ps
```

Environment, ports, images, and health checks are owned by [deploy/compose/README.md](../../../deploy/compose/README.md) and `docker-compose.yml`; do not copy them into a second configuration recipe.

To stop only the UI while retaining the core:

```bash
docker compose stop open-webui
```

Use `docker compose down` only when you intend to stop the whole local application stack. Do not add `--volumes` to routine shutdown or rollback.

## K3s

Read [CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) and inspect the current context before mutation. Validate the desired cluster state:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
kubectl apply -k deploy/k3s/apps/open-webui
make -C deploy/k3s health
```

`reconcile-config` is the mutating baseline apply step. The following `kubectl apply -k` is the actual targeted Open WebUI mutation; the K3s Makefile has no dedicated `deploy-openwebui` target. The canonical manifests are under `deploy/k3s/apps/open-webui/`. After apply, discover workload and Service state dynamically:

```bash
kubectl get deployment,service,pod -l app=open-webui
kubectl logs -l app=open-webui --tail=100
```

Use a temporary port-forward for diagnosis rather than documenting a fixed node address:

```bash
kubectl port-forward service/open-webui 8080:8080
```

## Configuration and secrets

- Compose configuration comes from its declared environment contract and profiles.
- K3s configuration comes from ConfigMaps/Secrets and the canonical cluster configuration.
- API keys, OAuth credentials, database URLs, and admin bootstrap credentials never belong in this guide or `.env.example` defaults.
- Discover model IDs from the configured LiteLLM API; do not hardcode fleet inventory.
- Keep shadow UI assets read-only and chat-internal behavior in native Open WebUI tools/functions.

## Verification

Verify each enabled layer independently:

1. Open WebUI health and login surface.
2. Model discovery through the selected Compose or Cluster LiteLLM path.
3. A streaming chat completion.
4. With `ui`: upload a test document and verify built-in document retrieval through `embedding-server`.
5. Only on the accepted Cluster path: web search, GraphRAG ingestion, persistent recall, and user isolation.
6. Logs for new actionable errors.

## Backup and rollback

Before a Compose upgrade, inventory the declared volumes with `docker compose config --volumes`, stop Open WebUI, and create a verified snapshot of `open-webui-data` and `uploads-data` with the site's approved volume-backup tool. Start the UI only after the backup is readable; if no restore-tested backup path exists, stop the upgrade.

For K3s, use the [Backup and Recovery runbook](../ops/Robustness_Robustness_Runbook.md#backup-and-recovery) to verify the backup object and perform a named restore. Use `kubectl rollout history deployment/open-webui` and `kubectl rollout undo deployment/open-webui` for manifest/image rollback; that does not restore PVC data. Never delete a volume/PVC as a routine repair. After rollback or restore, verify login, model discovery, document retrieval, and only then optional Cognee integrations.

## Troubleshooting

| Symptom | Check |
|---|---|
| UI unavailable | container/pod, Service, and UI logs |
| No models | selected LiteLLM health, credentials, `/v1/models` |
| Chat works but built-in document retrieval fails | `embedding-server`, `ENABLE_RAG`, and the direct RAG endpoint |
| Built-in RAG works but no search/persistent memory | expected in local Compose; use only the accepted Cluster integration for those tools |
| Missing history | declared volume/PVC and database permissions |
| Cluster-only failure | current `CLUSTER_STATE.md`, kube-context, K3s diff |

See [Supported Runtimes](../../3_reference/Supported_Runtimes.md) for profile selection.
