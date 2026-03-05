# Open Brain Implementation Backlog

This document tracks the iterative development of the Fluxibri Open Brain (Persistent Hybrid RAG System). 

## Phase 1: Database & Topology Foundation (Done)
- [x] Create Postgres `pgvector` init schema (`HNSW` and `tsvector` support, RRF).
- [x] Add Local Compose `open-brain` profile (`docling`, `n8n`, `pgvector`).
- [x] Target Docling for headless layout-aware parsing.
- [x] Scaffold K3s manifests for `open-brain` (mcp gateway) and `docling-serve`. 

## Phase 2: Core Ingestion & MCP Integration (Current)
- [ ] **Task 2.1**: Implement a custom Python `FastMCP` open-brain gateway (locates in `pkg/brain/mcp/`) that exposes tools: `search_knowledge`, `store_memory`, `get_document_context`.
- [ ] **Task 2.2**: Write `pkg/brain/ingest_docling.py`: An automated script to parse local documents via `docling-serve`, generate vectors via LiteLLM, and insert them into the `open_brain_chunks` Postgres table.
- [ ] **Task 2.3**: Deploy the custom Python MCP server as a Docker image and update `docker-compose.yml` (`mcp-open-brain` service) and K3s `deployment.yaml` to use this new image instead of the generic `@modelcontextprotocol/server-postgres`.

## Phase 3: Automated Organization Sync
- [ ] **Task 3.1**: Create declarative `n8n` workflows (`deploy/compose/brain/n8n-workflows/`) to hook into Git (Markdown) and Confluence/SharePoint.
- [ ] **Task 3.2**: Configure n8n to send crawling diffs directly to the `ingest_docling.py` script or API.

## Phase 4: Interface & Agent Bindings
- [ ] **Task 4.1**: Bind the FastMCP Open Brain gateway permanently via SSE/LiteLLM.
- [ ] **Task 4.2**: Modify `open-webui` system prompts so standard user chats auto-query the Open Brain via LiteLLM tool calling.
