# MCP Integration Architecture for llm-d

## Overview

This document describes the Model Context Protocol (MCP) integration architecture for Fluxibri's llm-d service layer, enabling distributed, energy-aware execution of MCP tools.

## Architecture Components

```
┌─────────────────┐
│   Open WebUI    │ (End User Interface)
│                 │
│ - Install MCPs  │
│ - Function Call │
└────────┬────────┘
         │ HTTP/OpenAPI
         ▼
┌─────────────────────────────────────────────────────────┐
│              MCP Gateway Service                         │
│  (Bridges OpenAPI ↔ MCP Protocol)                       │
│                                                          │
│  - OpenAPI REST endpoints for tools                     │
│  - Converts REST → MCP JSON-RPC 2.0                     │
│  - Routes to appropriate MCP server                     │
│  - Handles authentication & security                    │
└────────┬────────────────────────────────────────────────┘
         │ MCP JSON-RPC 2.0
         ▼
┌─────────────────────────────────────────────────────────┐
│           MCP Server (Go SDK)                           │
│                                                          │
│  Tools:                                                  │
│  ├─ webresearch (Web Search & Retrieval)               │
│  ├─ rag (Document Retrieval)                           │
│  ├─ code_analysis (Code Understanding)                 │
│  └─ image_analysis (Vision Tasks)                      │
│                                                          │
│  Resources:                                              │
│  ├─ documents (RAG corpus)                             │
│  └─ metrics (Energy & Performance)                     │
└────────┬────────────────────────────────────────────────┘
         │ gRPC
         ▼
┌─────────────────────────────────────────────────────────┐
│         Fluxibri Orchestrator                           │
│  (Energy-Aware Distributed Execution)                   │
│                                                          │
│  - Receives MCP tool execution requests                 │
│  - Determines optimal worker tier (micro/small/big)    │
│  - Routes based on:                                     │
│    • Energy budget mode (performance/balanced/eco)     │
│    • Tool complexity requirements                       │
│    • Current worker availability                        │
│    • Estimated energy cost                             │
│  - Tracks energy consumption                           │
└────────┬────────────────────────────────────────────────┘
         │ gRPC
         ▼
┌─────────────────────────────────────────────────────────┐
│            Worker Nodes                                  │
│                                                          │
│  Micro Tier:  Simple tools (date, math, etc.)          │
│  Small Tier:  Web search, basic RAG                    │
│  Big Tier:    Complex analysis, vision, code review    │
└─────────────────────────────────────────────────────────┘
```

## MCP Protocol Primitives

### Tools (Functions)
MCP tools are functions that LLMs can invoke. Each tool has:
- **Name**: Unique identifier
- **Description**: Natural language explanation
- **Input Schema**: JSON Schema for parameters
- **Handler**: Go function that executes the tool

### Resources (Data Sources)
Resources provide context to LLMs:
- **Documents**: RAG corpus, code files
- **Metrics**: Energy usage, performance stats
- **State**: System status, worker availability

### Prompts (Templates)
Reusable prompt templates with variables:
- Research prompts (web search strategies)
- Code analysis prompts
- Summarization prompts

## Energy-Aware Tool Routing

Each MCP tool has an **energy tier** requirement:

| Tool | Tier | Reasoning |
|------|------|-----------|
| `webresearch/search` | small | HTTP requests + basic text processing |
| `webresearch/retrieve` | small | Fetching + parsing web content |
| `rag/query` | small | Embedding search + ranking |
| `code/analyze` | big | Complex AST parsing + reasoning |
| `image/describe` | big | Vision model inference |
| `time/now` | micro | Simple system call |
| `math/calculate` | micro | Basic computation |

The orchestrator uses:
1. **Tool tier requirement** (metadata)
2. **Current energy mode** (from headers or config)
3. **Worker availability** (from node registry)

To select the optimal worker tier.

## Implementation Plan

### Phase 1: Core MCP Infrastructure
- [ ] Add Go SDK dependency: `github.com/modelcontextprotocol/go-sdk`
- [ ] Create `pkg/mcp/server` package
- [ ] Implement MCP server with stdio transport
- [ ] Create tool registration system

### Phase 2: MCP Gateway Service
- [ ] Create `cmd/mcp_gateway` service
- [ ] Implement OpenAPI → MCP bridge
- [ ] Add HTTP server with SSE support
- [ ] Document OpenAPI schema for Open WebUI

### Phase 3: Webresearch Tool
- [ ] Implement `webresearch/search` tool (SearxNG integration)
- [ ] Implement `webresearch/retrieve` tool (web scraping)
- [ ] Add result caching
- [ ] Integrate with orchestrator for distributed execution

### Phase 4: Orchestrator Integration
- [ ] Add MCP tool execution to orchestrator
- [ ] Implement energy-aware tool routing
- [ ] Add energy tracking for tool calls
- [ ] Create tool complexity analyzer

### Phase 5: Open WebUI Integration
- [ ] Configure Open WebUI MCP settings
- [ ] Create installation guide for end users
- [ ] Test with multiple tools
- [ ] Document best practices

## Tool Definition Example

```go
package webresearch

import (
    "context"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)

type SearchInput struct {
    Query string `json:"query" jsonschema:"required,description=Search query"`
    MaxResults int `json:"max_results,omitempty" jsonschema:"description=Maximum results (default: 5)"`
}

type SearchOutput struct {
    Results []SearchResult `json:"results"`
}

type SearchResult struct {
    Title string `json:"title"`
    URL string `json:"url"`
    Snippet string `json:"snippet"`
}

func RegisterSearchTool(server *mcp.Server, orchestrator OrchClient) {
    tool := &mcp.Tool{
        Name: "webresearch_search",
        Description: "Search the web using SearxNG. Returns relevant web pages for a query.",
        // Metadata for energy-aware routing
        Metadata: map[string]interface{}{
            "energy_tier": "small",
            "avg_duration_ms": 2000,
            "complexity": "medium",
        },
    }

    handler := func(ctx context.Context, req *mcp.CallToolRequest, input SearchInput) (
        *mcp.CallToolResult, SearchOutput, error) {

        // Route through orchestrator for distributed execution
        result, err := orchestrator.ExecuteToolTask(ctx, &ToolTaskRequest{
            ToolName: "webresearch_search",
            Input: input,
            EnergyBudgetMode: getEnergyMode(ctx),
        })

        if err != nil {
            return nil, SearchOutput{}, err
        }

        return nil, result.(SearchOutput), nil
    }

    mcp.AddTool(server, tool, handler)
}
```

## Security Considerations

1. **Input Validation**: All MCP tool inputs are validated against JSON Schema
2. **Rate Limiting**: Per-user rate limits on tool calls
3. **Resource Quotas**: Energy budget enforcement
4. **Sandboxing**: Tools execute in isolated contexts
5. **Audit Logging**: All tool calls logged with user, timestamp, input/output

## Open WebUI Configuration

End users can install MCP tools via Open WebUI UI:

1. Navigate to Settings → Functions
2. Add new function: "MCP Gateway"
3. Set base URL: `http://localhost:8200/mcp/v1`
4. Tools auto-discovered via OpenAPI schema
5. Enable desired tools

## Energy Cost Tracking

Each MCP tool call tracks:
- Tool name
- Execution duration
- Worker tier used
- Estimated energy cost (Wh)
- Actual energy measured (if available)

This data feeds back into the orchestrator for:
- Energy budget enforcement
- Cost prediction
- Optimization recommendations

## Future Extensions

- **Prompt templates**: Reusable research workflows
- **Resource streaming**: Real-time document updates
- **Sampling**: Server-initiated LLM calls for agentic tools
- **Multi-step tools**: Complex workflows with sub-tasks
- **Tool composition**: Chaining multiple tools

## References

- [MCP Specification](https://modelcontextprotocol.io/specification/2025-03-26)
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [Open WebUI MCP Docs](https://docs.openwebui.com/features/mcp/)
