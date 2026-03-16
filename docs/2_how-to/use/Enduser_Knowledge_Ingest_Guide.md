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
- Keep heavy tier warm for consistent performance

---

## Current Limitations

| Limitation | Workaround |
|------------|------------|
| Eco tier (0.5B) can't process complex queries | Use heavy tier |
| Processing may fail if heavy tier cold | Heavy tier kept warm |
| Limited context window | Split large documents |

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
