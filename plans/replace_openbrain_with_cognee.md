# Replacement Plan
1. [x] Remove our custom `open-brain` container and `postgres` from the docker-compose setup.
2. [x] Update the `docker-compose.yml` to reflect the new architecture.
3. [x] Archive scripts and tools exclusively built for open-brain (`secure_rag_tool`, `ingest-watcher`, etc).
4. [x] Verify cognee integration: Ensure Open WebUI properly resolves tools exposed by `cognee-mcp` via the SSE Model Context Protocol.
