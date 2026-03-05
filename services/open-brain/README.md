# Open Brain (Python Implementation)

This folder contains the core Python scripts for the Fluxibri Open Brain:

1. `mcp/`: Contains the FastMCP server that exposes our Hybrid Postgres RAG (HNSW + Reciprocal Rank Fusion) and Memory components to LLM agents.
2. `ingest_docling.py`: A script that leverages a headless IBM Docling instance (via `docling-serve`) to parse chunks from heavy documents in a layout-aware manner, vectorize them via the local LiteLLM proxy, and inject them into pgvector.
