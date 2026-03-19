---
title: "End-User Guide: Knowledge Ingestion & Query"
summary: "How to upload documents and query knowledge in Fluxibri"
updated: 2026-03-19
---

# End-User Guide: Knowledge Ingestion & Query

This guide explains how to upload documents and query knowledge in Fluxibri's current Open WebUI + Cognee setup.

---

## Quick Start

### Understand the Two Knowledge Paths First

Open WebUI currently exposes two different knowledge surfaces:

| Surface | What it is | Best for | Canonical in Fluxibri |
|-------|-------------|----------|------------------------|
| Chat upload -> Fluxibri ingest -> Cognee | Fluxibri's document pipeline with Docling, embeddings, and Cognee datasets | personal uploads, cross-session memory, graph-aware retrieval, operator-visible ingest | Yes |
| Workspace -> Knowledge | Open WebUI's built-in app-local Knowledge Collections and RAG | curated reference packs, short full-context docs, model-local knowledge bundles | No |

If you upload a file directly in Fluxibri chat, the intended primary path is the first one: the file should end up in **Cognee**.

### Step 1: Upload a Document

1. Open **Open WebUI**: https://chat.fluxibri.lan
2. Click the **Upload** button (usually in the chat input area)
3. Select your file (PDF, TXT, MD, etc.)
4. Wait for confirmation: "File uploaded successfully"

### Step 2: Wait for Processing

Processing happens automatically in the background:

| Stage | Description | Time |
|-------|-------------|------|
| Upload | File saved to upload directory | ~1s |
| Docling | Layout analysis & text extraction | 10-30s |
| Embedding | Vector creation for semantic search | 5-15s |
| Cognify | Knowledge graph building | 30-120s |

### Step 3: Query Your Knowledge

Once processing is complete, ask questions about your document:

```
User: What is this document about?
```

With the recommended preset and actions/tools, the AI can search your uploaded documents and ground the answer in retrieved knowledge.

For the most reliable retrieval path:

1. Prefer the model **`Fluxibri Knowledge Navigator`**.
2. If you need deterministic confirmation first, use:
   - `Knowledge Snapshot`
   - `Knowledge Graph`
3. Then ask the follow-up question.

Important:
- A raw base model such as `heavy` can still answer from general prior knowledge if it does not actively call the knowledge tool.
- That behavior is not specific to Cognee; Open WebUI's native knowledge tools also depend on model/tool-calling behavior in native mode.

---

## Checking Processing Status

### Method 1: Open WebUI

Check if processing is complete in the chat - the AI will indicate when it has access to your document.

### Method 2: Status API (Advanced)

```bash
# Port-forward to status API
kubectl port-forward -n default svc/ingest-status-api 8090:8090 &

# Check status
curl http://localhost:8090/api/ingest/status | jq '.files[]'
```

### Method 3: Visual Graph

View your knowledge as a graph:

- **URL**: https://cognee.fluxibri.lan
- Shows document relationships
- Visual exploration of knowledge

### Method 4: Cognee Knowledge Tool in Open WebUI

Inspect the stored Cognee state directly from chat:

1. Open a chat in **Open WebUI**.
2. Prefer the model `Fluxibri Knowledge Navigator`.
3. Use one of the native actions for deterministic access:
   - `Knowledge Snapshot`
   - `Knowledge Graph`
4. For model-driven follow-up queries, enable the `Cognee Knowledge Access` tool if needed and ask, for example:
   - `Show my Cognee knowledge inventory`
   - `Preview my default Cognee dataset`
   - `Search my Cognee knowledge for ...`

The recommended model now bundles:

- prompt suggestions for Cognee workflows
- a deterministic `Knowledge Snapshot` action
- a deterministic `Knowledge Graph` action
- the `Cognee Knowledge Access` tool for model-driven retrieval

## Why Fluxibri Does Not Use Workspace -> Knowledge as the Primary Store

Open WebUI's built-in Knowledge feature is useful, but it is not the same thing as Fluxibri's ingest-backed Cognee memory.

Fluxibri keeps uploads on the Cognee path because that gives us:

- user-scoped datasets and ownership routing
- Docling-backed extraction for richer document parsing
- graph plus vector retrieval
- operator-visible ingest status and blocker tracking
- reuse outside the chat window through MCP and the dedicated visualizer

Open WebUI Workspace Knowledge is still useful for:

- small curated knowledge bases
- short documents that should always be injected in full context
- model-specific reference packs managed directly in the UI

The architecture decision and community research behind this split live here:

- `docs/4_explanation/MCP_vs_RAG_Architecture.md`

---

## Troubleshooting

### Document Not Being Processed

1. Check if file was uploaded:
   ```bash
   curl http://localhost:8090/api/ingest/status
   ```

2. Check processing status:
   - If stuck at "processing" > 5 min: Restart the watcher
   - If "failed": Check error message

### Queries Not Returning Results

1. Ensure processing is complete (status: "ingested")
2. Try rephrasing the question
3. Check if document was successfully cognified
4. Prefer the `Fluxibri Knowledge Navigator` preset over a raw base model.
5. Use `Knowledge Snapshot` or the `Cognee Knowledge Access` tool to confirm that the dataset and preview entries are actually present in Cognee.
6. If live Cognee search still returns an operational error, fall back to the snapshot/inventory path first and retry search later.
7. If you are working with a manually curated `Workspace -> Knowledge` collection, remember that this is a separate Open WebUI feature and not the same backend as Fluxibri chat uploads.

### Performance Issues

- First query may take longer (cold start)
- Heavy tier (distributed model) provides best results
- Keep heavy tier warm for consistent fallback behavior

---

## Current Limitations

| Limitation | Workaround |
|------------|------------|
| Eco tier (0.5B) can't process complex queries | Use heavy tier |
| Processing may fail if heavy tier cold | Heavy tier kept warm (minReplicaCount=1) |
| Limited context window | Split large documents |
| Tool-calling incompatibility | See Known Issues |

---

## Known Issues (2026-03-19)

### Issue 1: Historical Cognify Tool-Calling Failure (BLOCKER #3357, Closed 2026-03-19)

**Symptom:** Document ingestion fails at ~60% with error:
```
Instructor does not support multiple tool calls, use List[Model] instead
```

**Root Cause:**
- llama.cpp tool-calling can violate Cognee/Instructor schema requirements during `cognify`
- fallback to smaller tiers (`perf`/`eco`) increases plain-text responses instead of strict `tool_calls` JSON

**Current Status:**
- The ingest path now stays pinned to `openai/cognify` on the vLLM runtime.
- Fresh canaries did not reproduce the former tool-calling blocker.
- The GitHub issue is closed; remaining ingest edge cases are tracked as operational runtime notes in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`.

**What to do if an ingest still looks stuck:**
- check the live status first in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`
- retry once if the file remains parked in a non-terminal state for an unusually long time
- use vector retrieval first if graph enrichment is still progressing or degrades gracefully

**Tracking:** Closed GitHub Issue #3357; active runtime notes live in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`

**Decision Record:** `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`

---

### Issue 2: NetworkPolicy Blocking Services

**Symptom:** `connection refused` errors when watcher tries to call docling/embedding

**Fix Applied (2026-03-16):**
- Updated NetworkPolicy to allow egress to docling (5001), embedding (8000), k8s API (443)
- Watcher now running on fluxibriserver with proper network access

---

### Issue 3: Zero-Byte Model Files

**Symptom:** Model loading fails with "tensor data is not within file bounds"

**Fix Applied (2026-03-16):**
- Init container now cleans up zero-byte files before download
- Model files must be re-downloaded if corrupted

---

## Architecture Overview

```
Chat upload path:
User
  -> Open WebUI upload
  -> ingest-watcher
  -> Docling
  -> embedding-server
  -> Cognee dataset
  -> Fluxibri actions / tools / graph UI

Separate built-in path:
Workspace -> Knowledge
  -> Open WebUI Knowledge Collection
  -> native RAG / native knowledge tools
```

---

## Tips for Best Results

1. **Use clear filenames**: Helps identify documents
2. **Small chunks**: Break large PDFs into sections
3. **Wait between upload and query**: Processing takes time
4. **Be specific in queries**: "What does section 3 say about X?"

---

## Questions?

- Check docs: `docs/2_how-to/use/`
- Architecture decision: `docs/4_explanation/MCP_vs_RAG_Architecture.md`
- Open an issue: GitHub Issues
- Ask in chat: Use Open WebUI
