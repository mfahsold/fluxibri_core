---
title: "Eternal Memory MCP Server"
summary: "SOTA persistent semantic retrieval for Fluxibri agents"
updated: 2026-01-27
---

# Eternal Memory MCP Server

The **Eternal Memory** server provides a persistent, semantic knowledge base for Fluxibri AI agents. It allows agents to store long-term facts, architecture decisions, and project-specific patterns that persist across sessions.

## 🏗️ Architecture

- **Transport**: MCP over SSE (Server-Sent Events)
- **Database**: SQLite 3 with `local-path` persistent storage
- **Algorithm**: Cosine similarity using NumPy (1536d embeddings)
- **Integration**: Centrally routed via **LiteLLM** to all cluster models

## 🛠️ Tools

| Tool | Parameters | Description |
| :--- | :--- | :--- |
| `remember` | `text: str` | Stores a fact or logic pattern in the memory database. |
| `search_semantic` | `query: str` | Retrieves the top 5 most relevant memories using vector similarity. |

## 🔗 How it works

1. **Storage**: When an agent calls `remember`, the server generates a placeholder embedding (or real embedding if an provider is configured) and saves it to `/data/memory.db`.
2. **Retrieval**: `search_semantic` calculates the distance between the query intent and all stored memories, returning the most relevant context even without keyword matches.
3. **Routing**: LiteLLM maintains a persistent connection to `http://mcp-memory.default.svc.cluster.local/sse`, injecting these tools into the system prompt of every model.

## 🚀 Usage in System Prompts

Agents are instructed via LiteLLM to use these tools for:
- Saving port assignments (e.g., "llama-box is on 30080").
- Remembering technical debt (e.g., "the ARM64 build is currently broken").
- Tracking project milestones.

## 📋 Diagnostics

```bash
# Check service health
curl http://10.43.126.6/sse

# Inspect database volume
kubectl exec -it deployment/mcp-memory -- sqlite3 /data/memory.db "SELECT * FROM memories;"
```
