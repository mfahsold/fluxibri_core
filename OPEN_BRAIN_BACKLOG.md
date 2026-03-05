# Open Brain Implementation Backlog

This document tracks the iterative development of the Fluxibri Open Brain (Persistent Hybrid RAG System). 

## Phase 1: Database & Topology Foundation (Done)
- [x] Create Postgres `pgvector` init schema (`HNSW` and `tsvector` support, RRF).
- [x] Add Local Compose `open-brain` profile (`docling`, `mcp-open-brain`, `pgvector`).
- [x] Target Docling for headless layout-aware parsing.
- [x] Scaffold K3s manifests for `open-brain` (mcp gateway) and `docling-serve`. 

## Phase 2: Core Ingestion & MCP Integration (Done)
- [x] **Task 2.1**: Implement a custom Python `FastMCP` open-brain gateway exposing tools: `search_knowledge`, `store_memory`.
- [x] **Task 2.2**: Write `services/open-brain/ingest_docling.py` to target `docling-serve`, generate vectors via LiteLLM, and insert them into the `open_brain_chunks`.
- [x] **Task 2.3**: Deploy the custom Python MCP server explicitly. (Created `Dockerfile` in `deploy/docker/open-brain` and refactored K3s + Compose configuration).

## Phase 3: Interface & Agent Bindings (Next up)
- [x] **Task 3.1**: Bind the FastMCP Open Brain gateway permanently via SSE/LiteLLM.
- [x] **Task 3.2**: Modify `open-webui` base prompts so standard user chats auto-query the Open Brain via LiteLLM tool calling.

> **Note - Subtraction Neglect (Anti-Addition-Bias):**
> 
> * **n8n Automation Abandoned**: Originally, 'Phase 3' was dedicated to rolling out declarative `n8n` crawling workflows. We dropped `n8n` from `docker-compose.yml` to adhere strictly to the "KISS / Anti-Addition Bias". `n8n` adds ~1-2GB overhead and 24/7 daemon compute specifically for simple webhooks. Instead, we use minimal Python ingestion scripts run on-demand or as K8s native CronJobs to sustain the cluster.

## Phase 4: K3s Native Cron Scheduling (Done)
- [x] **Task 4.1**: Created `cronjob-ingest.yaml` replacing n8n logic natively via Kubernetes.