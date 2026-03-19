---
title: "Enduser Feature Map"
summary: "Current end-user feature availability in Open WebUI with known blockers and next actions."
updated: 2026-03-19
---

# Enduser Feature Map

Audience: End users working in Open WebUI.

Purpose: Show what is available today, what is partially available, what is blocked, and where to find canonical operational status.

## Canonical Status Sources

- Runtime ingestion status: `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- Tool-calling runtime decision: `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- Cluster and service architecture: `AGENTS.md`

## Quick Status Grid (2026-03-19)

| Feature | In UI | Status | Primary Components | Notes |
|---------|-------|--------|--------------------|-------|
| Chat | Yes | Healthy | Open WebUI + LiteLLM + llama.cpp | Default user path |
| Model Selection (`eco`/`perf`/`heavy`) | Yes | Healthy | LiteLLM routing | `heavy` can have cold-start latency |
| Web Search | Partially | Available with integration path | SearXNG + mcp-searxng | Depends on tool path configuration |
| File Upload | Yes | Healthy | Open WebUI + ingest-watcher + Docling + Cognee | Large uploads can still take time, but the former tool-calling blocker is closed |
| Document Q&A from chat uploads | Partially | Healthy with graceful degrade on edge cases | Cognee + embedding + LiteLLM | Fluxibri's primary upload path. Vector retrieval is stable; graph enrichment can still degrade on pathological legacy chunks |
| Workspace Knowledge Collections | Yes | Available, but not Fluxibri's canonical upload store | Open WebUI Knowledge + RAG | Best for curated model-local collections and short full-context docs; separate from Cognee datasets |
| Cross-session memory | Partially | Available through Cognee path, integration dependent | cognee-mcp-user-proxy + LiteLLM | `Fluxibri Knowledge Navigator` now bundles Cognee prompt suggestions, native actions, and the Cognee access tool in Open WebUI |
| Knowledge graph visualization | Yes (dedicated UI) | Healthy | Cognee Graph Visualizer | Access via `cognee.fluxibri.lan` |
| Image generation | No | Not deployed | N/A | Out of scope for current sprint |

## What Works Well Today

- Open WebUI chat and model selection are stable.
- Upload pipeline starts automatically and writes live status telemetry.
- Docling and embedding autoscale from 0 on demand.
- Cognee graph visualizer ingress is operational.
- Open WebUI's built-in Workspace Knowledge is available for curated collections and model-bound context packs.
- Open WebUI now exposes a curated `Fluxibri Knowledge Navigator` preset with deterministic `Knowledge Snapshot` and `Knowledge Graph` actions, plus the native `Cognee Knowledge Access` tool for model-driven retrieval.

## How to Read the Knowledge Features

- **Workspace Knowledge Collections** are Open WebUI-native and app-local.
- **Chat upload knowledge** in Fluxibri is ingested into Cognee and is the primary system of record for uploaded user documents.
- These two paths are complementary, not interchangeable.

## Current Enduser-Visible Limitations

### Historical Blocker #3357: Cognify tool-calling schema incompatibility (Closed 2026-03-19)

Symptom:
- Some ingests stall during `cognee_cognify_inflight`.
- Error signature includes:

```text
Instructor does not support multiple tool calls, use List[Model] instead
```

Current state:
- The ingest path is pinned to `openai/cognify` on the vLLM runtime.
- Fresh large-PDF and direct graph canaries completed without reproducing the former hard blocker.
- GitHub issue `#3357` is closed; remaining ingest edge cases are tracked operationally in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`.

Operator tracking:
- `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`

## Enduser Guidance

- Use `perf` for normal chat and `heavy` for complex reasoning.
- Prefer `Fluxibri Knowledge Navigator` when you want answers grounded in your uploaded Fluxibri knowledge.
- After upload, check ingest state before expecting graph-backed answers.
- Do not assume `Workspace -> Knowledge` and chat uploads share the same backend.
- If an upload stalls for a long time, check the live ingest status first before retrying.
- For critical workflows, vector retrieval is the safer baseline; graph enhancement remains progressive on especially noisy or legacy-heavy datasets.

## Near-Term Plan

### Completed

1. Ingest monitoring doc consolidated and updated.
2. SGLang runtime decision documented with acceptance criteria and rollback.
3. SGLang deployment manifest added to llama-box kustomization.

### Planned

1. Keep running spot-check canaries for larger OCR-heavy documents.
2. Reduce historical graph residue that still triggers `cognify_chunk_token_too_long` degrade paths.
3. Continue simplifying ingest runtime and docs around the now-closed blocker set.

## Related Docs

- `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- `docs/2_how-to/deploy/Open_WebUI_Deployment.md`
- `docs/2_how-to/use/MCP_Integration_Guide.md`
- `docs/4_explanation/MCP_vs_RAG_Architecture.md`
- `docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md`
