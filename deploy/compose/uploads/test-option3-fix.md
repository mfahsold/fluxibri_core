# Test Document - Option 3 Pipeline (March 5, 2026)

## Fix Summary
- Disabled OLLAMA_BASE_URL in OpenWebUI docker-compose.yml
- Root cause: OpenWebUI v0.8.8 tries both Ollama and OpenAI providers
- Ollama endpoint hardcoded to host.docker.internal:11434 (fails in compose)
- Solution: Set OLLAMA_BASE_URL to dummy value to fail gracefully

## Pipeline Status
- ingest-watcher: ✓ Monitoring /app/uploads/
- mcp-open-brain: ✓ REST API available on port 8000
- PostgreSQL: ✓ Database open_brain_chunks ready
- Graceful degradation: ✓ Embeddings optional (fallback to tsvector)

## Technical Details
The Option 3 architecture maintains:
1. OpenWebUI file upload button (FILE_UPLOAD_ENABLED=true)
2. ingest-watcher auto-monitors uploads folder
3. Chunks sent to mcp-open-brain via REST API
4. RLS enforced: org_id + user_id + is_public_to_org
5. Search: tsvector (keyword) + pgvector (semantic, if embeddings available)

