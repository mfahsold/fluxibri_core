# OpenWebUI File Upload Setup Guide

> **Phase 2 DRY/KISS Optimization**: Enabling file upload button in OpenWebUI chat interface

## Quick Start (2 minutes)

The file upload feature is **already configured** in the local Docker Compose stack. Just start the services:

```bash
cd deploy/compose
docker compose --profile open-brain up -d

# Wait for all services to be ready (~30s)
docker compose logs -f

# Open http://localhost:3000
```

The upload button should appear in the OpenWebUI chat interface automatically.

## How It Works

### Flow Diagram

```
User → OpenWebUI Chat (Port 3000)
         │
         ├─ Click "Upload" button
         │
         └─ Select file (txt, md, pdf, json)
            │
            └─ File saved to /app/uploads/
               │
               ├─ [Watched by ingest-watcher service]
               │
               ├─ Chunk text (500 char window)
               ├─ Embed chunks (LiteLLM)
               ├─ Insert into PostgreSQL
               │
               └─ Move to /app/uploads/processed/
                  │
                  └─ User can now query: "What did I upload?"
                     ↓
                     search_knowledge() tool finds it
                     ↓
                     LLM generates response with citations
```

## Configuration Details

### Environment Variables (Docker Compose)

```yaml
# deploy/compose/docker-compose.yml
Environment:
  ENABLE_FILE_UPLOAD: "true"
  FILE_UPLOAD_DIR: "/app/uploads"
```

### Volume Mounts

```yaml
open-webui:
  volumes:
    - open-webui-data:/app/backend/data
    - uploads-data:/app/uploads  # NEW - Shared with ingest-watcher
```

### Service Dependencies

```text
open-webui (Port 3000)
    ↓
    uploads-data volume
    ↓
ingest-watcher service
    ↓
pgvector database
    ↓
search_knowledge() MCP tool
    ↓
litellm (embeddings)
```

## Testing Upload Functionality

### 1. Prepare a Test File

```bash
# Create a sample text file
cat > /tmp/test-document.txt << 'EOF'
The Future of Sustainable Computing

Sustainable computing is the practice of using computing resources
efficiently to minimize environmental impact. This includes optimizing
hardware usage, reducing energy consumption, and designing software
that performs well on less powerful devices.

Key principles include:
1. Energy efficiency - minimize power draw
2. Hardware longevity - maximize device lifespan
3. Software optimization - reduce bloat
4. Recycling programs - proper end-of-life handling

Organizations like Fluxibri are pioneering local inference to reduce
cloud computing costs and environmental footprint.
EOF
```

### 2. Upload via OpenWebUI

1. Open http://localhost:3000 in your browser
2. Login (default: admin/admin if not configured)
3. Look for upload button in chat interface (usually paperclip or "+" icon)
4. Click and select `/tmp/test-document.txt`
5. File should upload and disappear from upload button

### 3. Monitor Ingestion Progress

```bash
# Terminal 1: Watch ingest-watcher logs
docker compose logs -f ingest-watcher

# Expected output:
# [2026-03-05 14:32:10] INFO: 📄 Starting ingestion: test-document.txt
# [2026-03-05 14:32:11] INFO: ✂️  Created 3 chunks from test-document.txt
# [2026-03-05 14:32:12] INFO: ✅ Successfully ingested test-document.txt
# [2026-03-05 14:32:12] INFO: 📦 Moved to processed: test-document.txt
```

### 4. Query Ingested Content

In OpenWebUI chat, ask:

```
What are the key principles of sustainable computing mentioned in my document?
```

Expected response should:
- Use `search_knowledge()` tool (visible in tool usage)
- Return relevant chunks from your uploaded document
- Reference: "Based on the document you uploaded..."

### 5. Verify Database Storage

```bash
# Connect to PostgreSQL
docker compose exec pgvector psql -U brain_user -d open_brain

# Check what was ingested
SELECT 
  document_id, 
  COUNT(*) as chunks,
  metadata->>'ingested_at' as when
FROM open_brain_chunks
GROUP BY document_id, metadata->>'ingested_at'
ORDER BY metadata->>'ingested_at' DESC;

# Example output:
# document_id         | chunks | when
# ------------------+--------+---------------------------
# test-document.txt  |      3 | 2026-03-05T14:32:11.123456
```

## File Type Support

| Format | Auto-Parse | Notes |
|--------|-----------|-------|
| `.txt` | ✅ Yes | Plain text, no processing |
| `.md` | ✅ Yes | Markdown, treated as text |
| `.pdf` | ✅ Yes | Via PyPDF library |
| `.json` | ✅ Yes | JSON content, stored as text |
| `.docx` | ⏳ No | Requires python-docx (can be added) |
| `.xlsx` | ⏳ No | Requires openpyxl (can be added) |

To add support for `.docx` or `.xlsx`:

```bash
# Edit the ingest_watcher Dockerfile
cd deploy/docker/ingest-watcher

# Add to pip install line:
# python-docx==0.8.11
# openpyxl==3.10.10

# Rebuild
docker compose --profile open-brain down
docker compose --profile open-brain up -d --build
```

## Troubleshooting

### Upload Button Not Visible

```bash
# Check OpenWebUI logs
docker compose logs open-webui | grep -i upload

# Verify environment variables
docker compose exec open-webui env | grep ENABLE_FILE_UPLOAD
# Should show: ENABLE_FILE_UPLOAD=true

# Solution: Restart OpenWebUI
docker compose restart open-webui
```

### Files Not Being Processed

```bash
# Check ingest-watcher is running
docker compose ps ingest-watcher  # Should show UP

# Verify upload directory
docker compose exec ingest-watcher ls -la /app/uploads/

# Check if files got stuck
ls -la /app/uploads/failed/

# Monitor ingest-watcher logs
docker compose logs -f ingest-watcher | grep "ERROR\|❌"
```

### Embedding Failures

```bash
# Verify LiteLLM is healthy
curl http://localhost:4000/v1/models

# Check llama-box inference
curl http://localhost:8080/health

# Look for embedding errors in logs
docker compose logs ingest-watcher | grep "Embedding failed"

# Solution: Restart both services
docker compose restart litellm ingest-watcher
```

### Files Deleted Without Processing

```bash
# Check if ingest-watcher crashed
docker compose logs ingest-watcher | tail -20

# Check PostgreSQL connection
docker compose exec pgvector pg_isready

# Restart with cleanup
docker compose down
docker compose --profile open-brain up -d
```

## Advanced: Custom Chunking Strategy

The default chunking settings are:

```python
# services/ingest_watcher.py
CHUNK_SIZE = 500      # Characters per chunk
CHUNK_OVERLAP = 50    # Characters of overlap
```

To customize:

### 1. Edit the script
```bash
vi services/ingest_watcher.py

# Change lines 48-49:
CHUNK_SIZE = 1000     # Larger chunks (useful for dense PDFs)
CHUNK_OVERLAP = 100   # More overlap (for better context)
```

### 2. Rebuild the Docker image
```bash
docker compose --profile open-brain down
docker compose --profile open-brain build ingest-watcher
docker compose --profile open-brain up -d
```

### 3. Test with new document
```bash
# Upload a new file - it will use the new chunking strategy
```

## Performance Optimization

For faster processing with large documents:

### Parallel Embeddings (Advanced)

The current implementation embeds chunks sequentially (~1s per chunk). For 100-chunk documents, this can take ~100s.

**Option 1**: Increase LiteLLM concurrency

```yaml
ingest-watcher:
  environment:
    - CONCURRENT_EMBEDDINGS=4  # Embed 4 chunks at once
```

**Option 2**: Use a faster embedding model

```yaml
ingest-watcher:
  environment:
    - EMBEDDING_MODEL=minilm  # Smaller, faster (256-dim, less accurate)
```

## Integration with RAG Tool

The uploaded documents are automatically available to the `Secure RAG RLS` tool in OpenWebUI:

```python
# secure_rag_tool.py
@tool("Secure RAG RLS")
def search_knowledge_from_uploads(query: str, user_email: str) -> str:
    # Searches:
    # 1. Documents user uploaded (user_id matches)
    # 2. Organization documents (is_public_to_org=true)
    # 3. Public documents (is_public_to_org=true, org_id matches)
    return search_knowledge(query, org_id, user_id)
```

So after uploading a document, users can query it by saying:

```
"Summarize my recent uploads"
"What are the main findings in the PDF I uploaded?"
"Compare the data from Document 1 and Document 2"
```

## Multi-User File Isolation

When multiple users upload documents:

- **User A's documents**: Only visible to User A (unless marked org-public)
- **User B's documents**: Only visible to User B (unless marked org-public)
- **Org documents**: Marked `is_public_to_org=true`, visible to all users in org

This is enforced at the PostgreSQL RLS level (not application level):

```sql
-- RLS Query for User A querying knowledge
SELECT * FROM open_brain_chunks
WHERE org_id = 'default_org'
AND (
  is_public_to_org = TRUE
  OR user_id = 'user_a@example.com'
);
```

## Next Steps (Phase 3)

- [ ] Knowledge browser - UI to browse, edit, delete uploaded documents
- [ ] Document metadata - Add title, tags, category during upload
- [ ] Conversation export - Save valuable chat interactions to knowledge base
- [ ] Duplicate detection - Don't re-ingest the same document
- [ ] Citation tracking - Show which chunks contributed to each response

## Reference Docs

- [Ingest Watcher Service Details](../deploy/docker/ingest-watcher/README.md)
- [User Flow Optimization Strategy](./User_Flow_Optimization_DRY_KISS.md)
- [PostgreSQL RLS Security](../docs/3_reference/Security_RLS_Implementation.md)

---

**Status**: Phase 2 Implementation - File Upload Button + Auto-Ingest Service  
**Last Updated**: 2026-03-05  
**Configuration**: docker compose --profile open-brain up
