---
title: "End-User Guide: Knowledge Ingestion & Query"
summary: "How to upload documents and query knowledge in Fluxibri"
updated: 2026-03-16
---

# End-User Guide: Knowledge Ingestion & Query

This guide explains how to upload documents and query the knowledge base using Fluxibri's Cognee integration.

---

## Quick Start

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

The AI will search your uploaded documents and provide an answer with sources.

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

## Known Issues (2026-03-16)

### Issue 1: Cognify Tool-Calling Fails (BLOCKER #3357)

**Symptom:** Document ingestion fails at ~60% with error:
```
Instructor does not support multiple tool calls, use List[Model] instead
```

**Root Cause:**
- llama.cpp tool-calling can violate Cognee/Instructor schema requirements during `cognify`
- fallback to smaller tiers (`perf`/`eco`) increases plain-text responses instead of strict `tool_calls` JSON

**Current Status:**
- SGLang runtime manifest was added for tool-calling migration
- rollout is currently blocked by external image pull failures (`GHCR 403`)
- interim fallback remains llama.cpp heavy tier, but cognify can still stall

**Workaround:**
- retry ingest when heavy tier is healthy and warm
- use vector retrieval as fallback when full graph build is delayed
- monitor live status in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`

**Tracking:** GitHub Issue #3357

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
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│  User       │────▶│  Open       │────▶│  LiteLLM    │
│  Upload     │     │  WebUI      │     │  Proxy      │
└─────────────┘     └─────────────┘     └──────┬──────┘
                                                 │
                                                 ▼
                                        ┌────────────────┐
                                        │  Cognee       │
                                        │  (Knowledge)  │
                                        └────────────────┘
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
- Open an issue: GitHub Issues
- Ask in chat: Use Open WebUI
