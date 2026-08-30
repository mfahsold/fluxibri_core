---
title: "Historical Phase 3 Hardening Record"
summary: "Non-operational record of a retired local Compose hardening proposal"
updated: 2026-08-30
---

# Historical Phase 3 Hardening Record

> **Historical / non-operational.** This March 2026 record described a local
> Compose topology, SearXNG profile, and backup helpers which are not part of
> the supported runtime any more. Do not copy commands from earlier revisions
> to re-enable them.

The former proposal assumed an `open-brain` profile, `mcp-searxng`, and
`backup_open_brain.sh` / `restore_open_brain.sh`. None is a current repository
contract. Their names do not establish a deployed service, a recovery path, or
an accepted end-user capability.

## Current supported boundary

- The local Compose `ui` profile provides Open WebUI and built-in document RAG
  through its health-gated `embedding-server` dependency.
- The optional local `cognee` profile starts backend components only; it does
  not register user-facing tools in Open WebUI.
- Web search, GraphRAG, persistent memory, multi-user isolation, and a
  production backup/recovery procedure are Cluster-owned work. They require
  explicit current design, implementation, and end-to-end acceptance before
  they can be operated.

## Current evidence before an operational change

For the local runtime, validate the checked-in Compose contract and its asset
guards:

```bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
bash scripts/checks/check-local-pi-assets.sh docs
```

For an approved Cluster change, first validate rendered manifests, review the
target context and diff, and then use the documented reconciliation process:

```bash
make -C deploy/k3s validate
make -C deploy/k3s diff
```

See [Supported runtimes](../../3_reference/Supported_Runtimes.md),
[Open WebUI deployment](../deploy/Open_WebUI_Deployment.md), and the
[MCP integration boundary](../testing/MCP_Integration_Test_Guide.md) for the
current contracts.
