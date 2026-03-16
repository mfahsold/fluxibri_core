---
title: "Enduser Feature Map"
summary: "Current end-user feature availability in Open WebUI with known blockers and next actions."
updated: 2026-03-16
---

# Enduser Feature Map

Audience: End users working in Open WebUI.

Purpose: Show what is available today, what is partially available, what is blocked, and where to find canonical operational status.

## Canonical Status Sources

- Runtime ingestion status: `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- Tool-calling runtime decision: `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- Cluster and service architecture: `AGENTS.md`

## Quick Status Grid (2026-03-16)

| Feature | In UI | Status | Primary Components | Notes |
|---------|-------|--------|--------------------|-------|
| Chat | Yes | Healthy | Open WebUI + LiteLLM + llama.cpp | Default user path |
| Model Selection (`eco`/`perf`/`heavy`) | Yes | Healthy | LiteLLM routing | `heavy` can have cold-start latency |
| Web Search | Partially | Available with integration path | SearXNG + mcp-searxng | Depends on tool path configuration |
| File Upload | Yes | Healthy upload, partial ingest reliability | Open WebUI + ingest-watcher + Docling + Cognee | `cognify` has blocker #3357 |
| Document Q&A | Partially | Vector retrieval works; graph path can degrade | Cognee + embedding + LiteLLM | Falls back when tool-calling path fails |
| Cross-session memory | Partially | Available through Cognee path, integration dependent | cognee-mcp-user-proxy + LiteLLM | Behavior depends on active runtime route |
| Knowledge graph visualization | Yes (dedicated UI) | Healthy | Cognee Graph Visualizer | Access via `cognee.fluxibri.lan` |
| Image generation | No | Not deployed | N/A | Out of scope for current sprint |

## What Works Well Today

- Open WebUI chat and model selection are stable.
- Upload pipeline starts automatically and writes live status telemetry.
- Docling and embedding autoscale from 0 on demand.
- Cognee graph visualizer ingress is operational.

## Active Enduser-Visible Blocker

### Blocker #3357: Cognify tool-calling schema incompatibility

Symptom:
- Some ingests stall during `cognee_cognify_inflight`.
- Error signature includes:

```text
Instructor does not support multiple tool calls, use List[Model] instead
```

Current state:
- SGLang deployment manifest exists.
- Rollout is blocked by external image pull authorization (`GHCR 403`) until local mirror/build path is completed.
- llama.cpp heavy tier remains interim fallback, but does not guarantee cognify success.

Operator tracking:
- `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- GitHub issue `#3357`

## Enduser Guidance

- Use `perf` for normal chat and `heavy` for complex reasoning.
- After upload, check ingest state before expecting graph-backed answers.
- If an upload stalls for a long time, retry once after heavy-tier health is confirmed.
- For critical workflows, rely on successful vector retrieval first; treat graph enhancement as progressive.

## Near-Term Plan

### Completed

1. Ingest monitoring doc consolidated and updated.
2. SGLang runtime decision documented with acceptance criteria and rollback.
3. SGLang deployment manifest added to llama-box kustomization.

### Planned

1. Build or mirror SGLang image into local registry.
2. Pin SGLang deployment to local image digest.
3. Route cognify tool-calling to SGLang-only path (disable perf/eco fallback for this path).
4. Run end-to-end ingest validation and update operator docs.

## Related Docs

- `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- `docs/2_how-to/deploy/Open_WebUI_Deployment.md`
- `docs/2_how-to/use/MCP_Integration_Guide.md`
- `docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md`
