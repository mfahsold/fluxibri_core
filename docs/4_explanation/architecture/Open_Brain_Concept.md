---
title: "Open Brain: Hybrid RAG Architecture Concept"
summary: "State-of-the-Art implementation plan for Persistent AI Memory in Fluxibri Core (2026)."
updated: 2026-03-05
---

# Fluxibri "Open Brain" Architecture (SOTA 2026)

This core document describes the final conceptual plan for implementing the **Open Brain**: an organization-wide, globally accessible knowledge and memory system for all Fluxibri agents. 

Rather than relying purely on simple semantic search, the Open Brain follows the strict 2026 SOTA paradigms combining **PostgreSQL (pgvector)**, **IBM Docling**, **Reciprocal Rank Fusion (RRF)**, and the **Model Context Protocol (MCP)**.

## 1. Architectural Philosophy & SOTA Alignment

Recent advancements have deprecated naive sliding-window text chunking and basic `ivfflat` vector deployments. The Fluxibri Open Brain adheres to the following best practices:

* **Layout-Aware Chunking (IBM Docling):** Instead of cutting documents at arbitrary token counts (e.g., 512 tokens), documents are structurally mapped. IBM Docling preserves headers, lists, and tables contextually within chunks.
* **Hybrid Search (HNSW + BM25):** Vector search excels at semantic matching (e.g., "how to deploy") but fails at exact keyword retrieval (e.g., specific error codes). The Open Brain stores both dense vectors (1536-dim) and sparse vectors (`tsvector`).
* **Late Fusion via RRF:** The Postgres database executes Reciprocal Rank Fusion (RRF) at the database tier using Common Table Expressions (CTEs), combining the semantic and BM25 scores before returning results.
* **HNSW Indexing:** `pgvector` utilizes the `hnsw` index (`vector_cosine_ops`), minimizing latency during agent queries.
* **Universal Access (MCP):** The entire complexity of the RAG system is hidden behind a single Model Context Protocol gateway.

## 2. Component Pipeline

### A. The Storage Layer (PostgreSQL 16)
The single source of truth for the cluster.
* **`open_brain_chunks`**: Contains `content`, `content_tsvector` (BM25), `embedding` (HNSW vector), and `metadata` (JSONB).
* **`open_brain_nodes` / `relations`**: Retains explicit relationship logic (Knowledge Graph subset for explicit entity mapping, typically utilized by `claude-code` for architectural assertions).

### B. The Ingestion Engine
* **IBM Docling (`docling-serve`)**: Scales dynamically in K3s. Ingests raw PDFs, PPTX, Docx, or HTML.
* **Agentic Crawlers (n8n)**: Connects to organization external wikis (Notion, SharePoint, Slack) and schedules Docling sweeps. Parses diffs into the Storage Layer.

### C. The Retrieve/Expose Layer (FastMCP Gateway)
* **Custom Python MCP Server**: Rather than providing raw SQL execution rights (which Anthropic's generic `server-postgres` does), Fluxibri implements a custom FastMCP server.
* **Exposed Tools**:
  - `search_brain(query: str)`: Executes the RRF query internally.
  - `insert_memory(content: str)`: Allows an agent to voluntarily remember an event.
  - `get_document_context(doc_id: str)`: Retrieves adjacent layout-chunks for deep context.

## 3. Deployment Topology

The Open Brain is fully compatible with Fluxibri's multi-runtime matrix:
1. **Local Compose ("45-Min Fix")**: A single machine `docker-compose.yml` holding a dedicated `open-brain` profile. Lightweight `n8n`, a `pgvector` container, and the `docling` REST API run locally for rapid dataset curation.
2. **Cluster Distributed (K3s)**: Heavy workloads. Docling parsing jobs are scheduled natively. Database connects to highly-available PV storage.

## 4. Phase-by-Phase Rollout Plan

**Phase 1: Database & Topology Foundation (COMPLETE)**
- Setup pgvector schema with `HNSW` and `tsvector`.
- Add local Compose profile (`open-brain`).
- Scaffold K3s manifests in `deploy/k3s/apps/open-brain`.

**Phase 2: Ingestion & MCP Integration (IN PROGRESS)**
- Build the `mcp-open-brain` FastMCP server (Python).
- Provide tools `search_knowledge`, `store_memory`.
- Build the first automated Python ingest script `services/open-brain/ingest.py` integrating IBM Docling explicitly.

**Phase 3: Automated Organization Sync**
- Deploy n8n workflow definitions statically (GitOps format) to fetch from local git, Jira, and Slack.
- Map embeddings continuously.

**Phase 4: Interface & Agent Binding**
- Adjust `open-webui` base prompts to query the Open Brain automatically.
- Attach the `mcp-open-brain` gateway to the LiteLLM proxy via persistent SSE connection.
