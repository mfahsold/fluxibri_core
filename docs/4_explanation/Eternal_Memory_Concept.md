---
title: "Eternal Memory Concept"
summary: "Long-term agent persistent memory using MCP and LiteLLM"
updated: 2026-01-27
---

# Eternal Memory Concept

Fluxibri implements "Eternal Memory" as a persistent, cross-session knowledge base for AI agents. This allows agents to "remember" facts, preferences, and results across different chat sessions and different models.

## Architecture

The memory system is built on three pillars:

1. **MCP Memory Server**: A specialized [Model Context Protocol](https://modelcontextprotocol.io) server that provides a semantic search and key-value store for memories.
2. **LiteLLM SSE Gateway**: LiteLLM acts as the central MCP client, injecting memory tools into every model interaction via Server-Sent Events (SSE).
3. **PostgreSQL/SQLite Persistence**: Memories are stored in a persistent database (PostgreSQL for metadata and SQLite/Vector for local embeddings) protected by Kubernetes PVCs.

```mermaid
graph TD
    Agent[AI Agent] -->|ChatRequest| LiteLLM[LiteLLM Proxy]
    LiteLLM -->|SSE| Memory[MCP Memory Server]
    Memory -->|SQL| Database[(PostgreSQL/SQLite)]
    LiteLLM -->|ToolCall| Inference[Inference Backend]
    Inference -->|tool_use| Agent
```

## How it works

When an agent wants to store information, it calls the `remember` tool provided by the MCP Memory server. LiteLLM handles the translation between the agent's Tool Call and the MCP server's JSON-RPC over HTTP/SSE.

### Available Tools

| Tool | Action | Parameters |
| :--- | :--- | :--- |
| `remember` | Save a new memory | `content`, `tags` |
| `search_semantic` | Search for memories by context | `query`, `threshold`, `limit` |

## Deployment State

- **Namespace**: `default` (server), `llama-box-system` (proxy)
- **Container**: `mcp-memory`
- **Database**: `/data/memory.db` (SQLite) on persistent volume.

## Integration

To enable Eternal Memory for a new agent, simply connect it to the Cluster LiteLLM endpoint:
`http://litellm.llama-box-system.svc.cluster.local:4000/v1`

LiteLLM will automatically inject the memory tools into the agent's capability list.
