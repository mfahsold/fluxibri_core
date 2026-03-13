---
title: "Document Ingestion Pipeline setup & Usage"
summary: "How to ingest documents using Docling and Cognee seamlessly in OpenWebUI"
updated: 2026-03-13
---

# Document Ingestion Pipeline

Fluxibri uses a custom document ingestion pipeline powered by **Docling** (for layout-aware parsing) and **Cognee** (for GraphRAG vectorization).

## How it works (for end-users)

End-users do not need to interact with the backend directly.
1. Open the [Open WebUI](https://openwebui.fluxibri.lan).
2. Upload any valid document (e.g. PDF, DOCX, CSV, TXT) directly into the chat or the workspace.
3. The file is seamlessly picked up by the `ingest-watcher`.
4. The system updates the UI indicating processing steps (Docling parsing -> Vectorization).
5. Once "Document processed successfully" is displayed, the document is vectorized, chunked, mapped into the Cognee Graph database and ready for RAG querying via the selected LLM.

## Architecture

- **Docling:** Performs OCR and converts complex table layouts and text flows into normalized Markdown. Unnecessary elements (like base64 embedded images) are filtered to prevent context limit overflow (8k-32k token limits on local LLMs).
- **Ingest-Watcher:** Polling daemon running in Python that intercepts Open WebUI uploads, pipes them through Docling, and pushes chunks to Cognee via LiteLLM routing.
- **Cognee:** Generates Graph relations and embeddings using `embedding-server` and stores them cross-referenced for long term memory tracking.
- **LiteLLM:** Proxies API requests and manages timeouts or routing to different inference endpoints (`llama-box-api-eco`, `performance` etc).

## Troubleshooting 

If documents get stuck in processing without errors shown in WebUI:
1. Check the upload status logs inside the persistent volume (`/app/uploads/.status/`).
2. Verify LiteLLM proxy keys match (`sk-no-key-required`).
3. Ensure the underlying `llama-box` nodes have sufficient resources.
4. Consult `kubectl logs -n default -l app=ingest-watcher` for granular pipeline steps.
