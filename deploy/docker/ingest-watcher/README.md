# Ingest Watcher - Automatic Document Processing

> **Phase 2 DRY/KISS Optimization**: Auto-ingest documents from OpenWebUI uploads directory

## Overview

**Problem Solved**: Users had to manually run Python scripts to upload documents and store them in Open Brain. No UI file upload button. Complex, error-prone workflow.

**Solution**: `ingest-watcher` service watches `/app/uploads` directory and automatically:
1. Detects new files (txt, md, pdf, json)
2. Chunks text using simple sliding window (500 chars, 50 char overlap)
3. Embeds each chunk via LiteLLM
4. Stores in PostgreSQL with RLS metadata
5. Moves processed files to `/processed` or `/failed` subdirectories

**UX Result**: Users upload file via OpenWebUI UI → System handles chunking, embedding, storage automatically ✅

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│ OpenWebUI Chat Interface (Port 3000)                    │
│ ├─ Upload Button → /app/uploads directory              │
│ └─ Integrates with secure_rag_tool.py (RAG queries)    │
└─────────────────┬───────────────────────────────────────┘
                  │
                  ↓ (file appears)
┌─────────────────────────────────────────────────────────┐
│ Ingest Watcher (Continuous Service)                     │
│ ├─ Polls /app/uploads every 10s                         │
│ ├─ Chunks files (KISS: 500 char window)                 │
│ ├─ Embeds chunks (LiteLLM: 1536-dim vectors)            │
│ └─ Inserts into PostgreSQL (with RLS metadata)          │
└─────────────────┬───────────────────────────────────────┘
                  │
                  ↓ (success)
            /app/uploads/processed/
                  │
            /app/uploads/failed/
```

## Configuration

### Environment Variables

```bash
# Where uploaded files appear
UPLOAD_DIR=/app/uploads

# PostgreSQL connection (from docker-compose.yml)
POSTGRES_URL=postgresql://brain_user:brain_password@pgvector:5432/open_brain

# LiteLLM gateway for embeddings
LITELLM_URL=http://litellm:4000

# Which model to use for embeddings
EMBEDDING_MODEL=qwen2.5-0.5b-instruct-q8_0

# Logging level
LOG_LEVEL=INFO
```

### Docker Compose Integration

```yaml
ingest-watcher:
  build:
    context: ../../
    dockerfile: deploy/docker/ingest-watcher/Dockerfile
  container_name: fluxibri-ingest-watcher
  restart: unless-stopped
  profiles: ["open-brain"]  # Enable with: docker compose --profile open-brain up
  environment:
    - UPLOAD_DIR=/app/uploads
    - POSTGRES_URL=postgresql://brain_user:brain_password@pgvector:5432/open_brain
    - LITELLM_URL=http://litellm:4000
    - EMBEDDING_MODEL=qwen2.5-0.5b-instruct-q8_0
  volumes:
    - uploads-data:/app/uploads
  depends_on:
    pgvector:
      condition: service_healthy
    litellm:
      condition: service_healthy
```

## Usage

### 1. Start the Stack (with ingest-watcher)

```bash
cd deploy/compose

# Start services (with open-brain profile enabled)
docker compose --profile open-brain up -d

# Verify all services are running
docker compose ps
# Should show 7/7 services UP (litellm, llama-box, pgvector, open-webui, 
#                              mcp-open-brain, ingest-watcher, docling)
```

### 2. Upload Files via OpenWebUI

- Open http://localhost:3000
- Chat interface → Upload button (new!)
- Select file: text.txt, doc.md, paper.pdf, data.json
- Click upload → File appears in /app/uploads/

### 3. Monitor Ingestion Progress

```bash
# Watch logs in real-time
docker compose logs -f ingest-watcher

# Expected output:
# [2026-03-05 14:32:10] INFO: 📄 Starting ingestion: paper.pdf
# [2026-03-05 14:32:10] INFO: ✂️  Created 42 chunks from paper.pdf
# [2026-03-05 14:32:15] INFO: ✅ Successfully ingested paper.pdf
# [2026-03-05 14:32:15] INFO:    📊 Inserted 42/42 chunks
# [2026-03-05 14:32:15] INFO: 📦 Moved to processed: paper.pdf
```

### 4. Query Ingested Documents

In OpenWebUI chat, ask:
```
What are the key points from the paper I just uploaded?
```

The system will:
1. Use `search_knowledge()` tool to find similar chunks
2. Return results with source information
3. Generate response based on knowledge base

## File Support

| Format | Support | Notes |
|--------|---------|-------|
| `.txt` | ✅ Full | Plain text |
| `.md` | ✅ Full | Markdown (parsed as text) |
| `.pdf` | ✅ Full | Via pypdf library |
| `.json` | ✅ Full | Parsed as text representation |
| `.docx` | ⏳ Requires python-docx | Not included by default |
| `.xlsx` | ⏳ Requires openpyxl | Not included by default |

To add support for more formats, update `/home/codeai/fluxibri_core/services/ingest_watcher.py` and rebuild the image.

## Chunking Strategy (DRY/KISS)

The watcher uses a simple sliding window approach:

```python
CHUNK_SIZE = 500      # Characters per chunk
CHUNK_OVERLAP = 50    # Characters of overlap for context

# Example:
Text: "ABCDEFGHIJKLMNOPQRSTUVWXYZ..." (1000 chars)

Chunk 1: chars 0-500 (ABCDE...) 
Chunk 2: chars 450-950 (overlap begins at 450) 
Chunk 3: chars 900-1000 (end)
```

**Why sliding window?**
- ✅ Simple to understand and maintain (KISS)
- ✅ Provides context overlap (helps embedding quality)
- ✅ No external dependencies (no LangChain required)
- ❌ Not perfect for sentence boundaries (PDF OCR may need tuning)

To adjust chunking, edit `/home/codeai/fluxibri_core/services/ingest_watcher.py` lines 45-46.

## Data Storage

Each chunk is stored in PostgreSQL with this structure:

```sql
INSERT INTO open_brain_chunks (
  document_id,        -- Original filename (paper.pdf)
  chunk_index,        -- Sequential chunk number (0, 1, 2...)
  content,            -- Actual text chunk (500 chars)
  embedding,          -- 1536-dim vector (from LiteLLM)
  metadata,           -- JSON: {file_path, source, ingested_at, ...}
  org_id,             -- Organization (default_org)
  user_id,            -- User ID (system for auto-ingest)
  is_public_to_org    -- Shared across org (true for auto-ingest)
)
```

**RLS Security**: 
- Ingested documents are marked `is_public_to_org=true` by default
- Users can only see documents owned by their org
- To make documents private, use `quick_save_to_knowledge()` MCP tool instead

## Error Handling

Failed files are moved to `/app/uploads/failed/` directory with logs:

| Error | Reason | Solution |
|-------|--------|----------|
| Empty file | File has no text | Verify file is readable |
| Chunking failed | File format unsupported | Add importer (docx, xlsx, etc.) |
| Embedding failed | LiteLLM not responding | Check: `docker compose logs litellm` |
| Insert failed | Database connection error | Check: `docker compose logs pgvector` |

To troubleshoot, check logs:
```bash
docker compose logs ingest-watcher | grep "❌"
```

## Performance Baselines

| Operation | Typical Time | Notes |
|-----------|--------------|-------|
| Poll cycle | < 1s | Checks /app/uploads for new files |
| PDF parsing | 2-5s | Depends on PDF size |
| Chunking | < 1s | Even for large documents |
| Embedding (per chunk) | 0.5-1s | Via LiteLLM to Qwen model |
| Database insert | 0.1s | Per chunk |
| **Total per document** | **~20-30s** | For 50-chunk PDF |

## Integration with OpenWebUI

The ingest watcher works with OpenWebUI's file upload feature. To enable the UI button:

1. OpenWebUI is already configured with `ENABLE_FILE_UPLOAD=true` in docker-compose.yml
2. Files are automatically saved to `/app/uploads/` (mounted volume)
3. Ingest watcher picks them up and processes automatically

**Note**: OpenWebUI UI file upload feature requires manual UI customization to be fully visible. See `docs/2_how-to/guides/OpenWebUI_File_Upload_Setup.md` for details.

## Monitoring & Metrics

### Docker Compose

```bash
# Container status
docker compose ps ingest-watcher

# Resource usage
docker compose stats ingest-watcher

# Logs (live)
docker compose logs -f ingest-watcher

# Logs (last N lines)
docker compose logs --tail=50 ingest-watcher
```

### File Processing Status

```bash
# Files in queue
ls /app/uploads/ | wc -l

# Successfully processed
ls /app/uploads/processed/ | wc -l

# Failed files
ls /app/uploads/failed/ | wc -l
```

### Database Content (via psql)

```bash
# Connect to PostgreSQL
docker compose exec pgvector psql -U brain_user -d open_brain

# Check ingested documents
SELECT document_id, COUNT(*) as chunk_count, MAX(metadata->>'ingested_at') as latest
FROM open_brain_chunks
WHERE metadata->>'source' = 'auto_ingest_watcher'
GROUP BY document_id;

# Check file processing timestamps
SELECT 
  document_id, 
  chunk_index, 
  LENGTH(content) as content_length,
  metadata->>'ingested_at' as when
FROM open_brain_chunks
WHERE metadata->>'source' = 'auto_ingest_watcher'
ORDER BY metadata->>'ingested_at' DESC
LIMIT 10;
```

## Troubleshooting

### Service won't start

```bash
# Check container logs
docker compose logs ingest-watcher

# Common issues:
# - PostgreSQL not ready: Wait 10s, service has depends_on condition
# - LiteLLM not responding: Check litellm container is healthy
# - Mount permission denied: Ensure /app/uploads is writable
```

### Files not being ingested

```bash
# Verify service is running
docker compose ps ingest-watcher  # Should show "UP"

# Check for pending files
ls -la /app/uploads/

# Verify database health
docker compose exec pgvector pg_isready

# Check OpenWebUI file upload location
docker compose exec open-webui find /app -name "*.pdf" -o -name "*.txt" 2>/dev/null
```

### Embedding failures

```bash
# Verify LiteLLM is responding
curl http://localhost:4000/v1/models

# Check llama-box inference is ready
curl http://localhost:8080/health

# Look for specific errors in logs
docker compose logs ingest-watcher | grep "Embedding failed"
```

## Next Steps (Phase 3: Medium-term)

- [ ] Knowledge browser endpoint for users to manage ingested documents
- [ ] Conversation export to knowledge base (auto-save valuable interactions)
- [ ] Granular sharing controls (Private/Org/Public radio buttons in UI)
- [ ] Document metadata editor (title, tags, category)
- [ ] Duplicate detection and deduplication
- [ ] Citation tracking (which chunks contributed to which responses)

## References

- [User Flow Optimization Strategy](../docs/User_Flow_Optimization_DRY_KISS.md) - Full optimization roadmap
- [Data Flow Documentation](../docs/DATA_FLOW_OPENBRAIN.md) - Complete data storage flow
- [OpenWebUI Integration Guide](../docs/2_how-to/guides/OpenWebUI_File_Upload_Setup.md)
- [PostgreSQL RLS Security](../docs/3_reference/Security_RLS_Implementation.md)

---

**Last Updated**: 2026-03-05  
**Status**: Phase 2 Implementation (IN PROGRESS)  
**Contributor**: Fluxibri Core Team
