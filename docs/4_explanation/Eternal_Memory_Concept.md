---
title: "Eternal Memory Concept"
summary: "Long-term agent persistent memory using Cognee MCP and LiteLLM"
updated: 2026-03-09
---

# Eternal Memory Concept

Fluxibri implements "Eternal Memory" as a persistent, cross-session knowledge base for AI agents. This allows agents to "remember" facts, preferences, and results across different chat sessions and different models.

## Architecture

The memory system is built on three pillars:

1. **Cognee MCP User Proxy**: A specialized [Model Context Protocol](https://modelcontextprotocol.io) SSE endpoint that fronts the GraphRAG memory layer with user-aware isolation.
2. **LiteLLM SSE Gateway**: LiteLLM acts as the central MCP client, injecting memory tools into every model interaction via Server-Sent Events (SSE).
3. **Cognee Persistence Layer**: Memories are stored in the Cognee-backed persistence stack and embeddings pipeline protected by Kubernetes PVCs.

```mermaid
graph TD
    Agent[AI Agent] -->|ChatRequest| LiteLLM[LiteLLM Proxy]
    LiteLLM -->|SSE| Memory[Cognee MCP User Proxy]
    Memory -->|Graph / Embeddings| Database[(Cognee Persistence)]
    LiteLLM -->|ToolCall| Inference[Inference Backend]
    Inference -->|tool_use| Agent
```

## How it works

When an agent wants to store information, it calls the tools exposed by the Cognee MCP proxy. LiteLLM handles the translation between the agent's Tool Call and the MCP server's JSON-RPC over HTTP/SSE.

### Available Tools

| Tool | Action | Parameters |
| :--- | :--- | :--- |
| `remember` | Save a new memory | `content`, `tags` |
| `search_semantic` | Search for memories by context | `query`, `threshold`, `limit` |

## Deployment State

- **Namespace**: `default` (Cognee proxy / memory services), `llama-box-system` (LiteLLM proxy)
- **Container**: `cognee-mcp-user-proxy`
- **Persistence**: Cognee storage and embedding services on persistent volumes.

## Integration

To enable Eternal Memory for a new agent, simply connect it to the Cluster LiteLLM endpoint:
`http://litellm.llama-box-system.svc.cluster.local:4000/v1`

LiteLLM will automatically inject the memory tools into the agent's capability list.

## Legacy Note

The older `mcp-memory` singleton path is legacy drift and is no longer the canonical Fluxibri memory endpoint.
