---
title: "Eternal Memory Architecture"
summary: "SOTA 2026 Semantic Agent Memory with SQLite and Local Embeddings"
updated: 2026-01-27
---

# Eternal Memory Architecture

Fluxibri implements a **SOTA 2026 Persistent Memory System** for AI agents. This system allows agents to "remember" architectural decisions, learned patterns, and cross-repository context without relying on transient session history.

## Architecture Overview

The system is built on three pillars:
1.  **Distributed Persistence**: A centralized SQLite database hosted on a Kubernetes Persistent Volume (PVC), shared across nodes (affinity-bound).
2.  **Semantic Retrieval**: Vector-based fuzzy search using local embeddings from the `llama-box` inference stack.
3.  **Repository Awareness**: Each memory is scoped to a `repo_id`, allowing a single agent instance to manage context for multiple projects.

### Data Flow

```mermaid
graph TD
    A[AI Agent] -->|remember| B(MCP Memory Server)
    B -->|get_embedding| C[llama-box-eco]
    C -->|vector| B
    B -->|store| D[(SQLite + PVC)]
    
    A -->|search_semantic| B
    B -->|query_vec| E{Cosine Similarity}
    E -->|similarity + key| D
    D -->|top-k results| A
```

## Technical Details

### Schema (repo_memory table)
| Field | Type | Description |
| :--- | :--- | :--- |
| `repo_id` | TEXT | Unique identifier for the workspace/project. |
| `key` | TEXT | Primary key for the specific memory. |
| `value` | TEXT | The actual content/decision. |
| `embedding` | BLOB | 1024-4096d vector (depending on model). |
| `category` | TEXT | Metadata tag (architecture, bug, pattern). |
| `updated_at` | DATETIME | Timestamp for freshness tracking. |

### Vector Operations
We avoid heavy external vector DBs (like Pinecone) or complex cluster setups (Milvus) to maintain 
**energy efficiency**. Instead, we use `numpy` within the MCP server for in-memory cosine similarity 
calculations against the SQLite-stored blobs.

## Usage Guidelines

Agents are instructed via `litellm` system prompts to use the following tools:

*   **`remember`**: Use this when a significant architectural decision is made or a complex bug is fixed.
*   **`search_semantic`**: Use this at the start of a task to see if similar problems have been solved before.
*   **`recall`**: Direct retrieval if the exact key is known.

### Example Tool Call
```json
{
  "name": "remember",
  "arguments": {
    "repo_id": "fluxibri_core",
    "key": "inference_param_scrubbing",
    "value": "Always use LiteLLM to drop 'thought' and 'top_k' parameters for llama.cpp backends to avoid 400 errors.",
    "category": "architecture"
  }
}
```

## Resilience & Edge Cases

1.  **Inference Latency**: Embedding generation can take 100-500ms. If the `eco` tier is overloaded, the memory server falls back to keyword-only indexing.
2.  **SQLite Locking**: The deployment is pinned to a single pod to avoid multi-writer lock contention on the SQLite file.
3.  **VRAM Limits**: Increasing context for embeddings is balanced against the inference nodes' VRAM to prevent OOM.
