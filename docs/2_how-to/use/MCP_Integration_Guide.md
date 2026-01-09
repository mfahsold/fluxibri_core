---
title: "MCP Integration Guide for End Users"
updated: 2026-01-09
---

# MCP Integration Guide for End Users

## Overview

Fluxibri now supports the **Model Context Protocol (MCP)**, an open standard for connecting LLMs to external tools and data sources. This integration allows you to use powerful tools like web search directly from Open WebUI, with Fluxibri handling the distributed, energy-aware execution.

## What is MCP?

MCP (Model Context Protocol) is an open protocol by Anthropic that standardizes how AI assistants connect to tools and data sources. Think of it as "USB for AI" - a universal way to add capabilities to your LLM.

**Key Benefits:**
- **Standardized Tool Interface**: One protocol works across all LLMs
- **Auto-Discovery**: Tools appear automatically in Open WebUI
- **Energy-Aware Execution**: Fluxibri routes tool calls based on energy availability
- **Distributed Processing**: Heavy tools run on appropriate workers

## Available MCP Tools

### 1. Web Research Search

Search the web using SearxNG with automatic failover and result ranking.

**Tool Name:** `webresearch_search`

**Parameters:**
- `query` (required): Your search query
- `max_results` (optional): Number of results (default: 5, max: 20)
- `language` (optional): Language code (e.g., "en", "de")
- `country` (optional): Country code (e.g., "US", "DE")
- `freshness` (optional): Time filter ("day", "week", "month", "year")

**Example Usage in Chat:**
```
User: Search the web for "latest developments in solar energy 2025"

AI: I'll search for that using the web research tool.
[Calls webresearch_search with query="latest developments in solar energy 2025", max_results=10]

Results:
1. Solar Innovation 2025 Report (https://example.com/solar-2025)
   New perovskite solar cells achieve 30% efficiency...

2. Department of Energy Announcement (https://doe.gov/...)
   Federal funding for next-gen solar research...
```

## Setup Instructions

### Step 1: Start the MCP Gateway Service

The MCP gateway translates between Open WebUI's OpenAPI format and MCP's JSON-RPC protocol.

**Using Docker Compose:**

```bash
# Start the full stack including MCP gateway
docker compose up -d

# Check MCP gateway health
curl http://localhost:8200/health

# List available tools
curl http://localhost:8200/tools
```

**Expected Response:**
```json
{
  "tools": [
    {
      "name": "webresearch_search",
      "description": "Search the web using SearxNG",
      "endpoint": "/tools/webresearch_search",
      "method": "POST"
    }
  ]
}
```

### Step 2: Configure Open WebUI

Open WebUI (v0.6.0+) has native MCP support via OpenAPI integration.

**Configuration Steps:**

1. **Open Open WebUI** in your browser (http://localhost:3000)

2. **Navigate to Settings → Functions**

3. **Add New Function:**
   - Click "+ Add Function"
   - Select "OpenAPI"
   - Name: "Fluxibri MCP Tools"

4. **Configure Function:**
   ```
   Base URL: http://mcp_gateway:8200
   OpenAPI Schema URL: http://mcp_gateway:8200/openapi.json
   ```

5. **Enable Auto-Discovery:**
   - Toggle "Auto-import tools from OpenAPI schema"
   - Save configuration

6. **Verify Tools:**
   - You should see "webresearch_search" appear in the Functions list
   - Toggle it to "Enabled"

### Step 3: Test the Integration

**Simple Test:**

1. Start a new chat in Open WebUI
2. Ask: "Search the web for today's weather in Berlin"
3. The LLM should automatically call the `webresearch_search` tool
4. Results will be incorporated into the response

**Advanced Test with Parameters:**

```
User: Search for recent research papers on quantum computing,
      limit to 15 results, English language only

AI: [Automatically calls webresearch_search with:
     query="recent research papers quantum computing"
     max_results=15
     language="en"]

[Returns formatted results with titles, URLs, and snippets]
```

## Energy-Aware Routing

The MCP gateway integrates with Fluxibri's energy-aware orchestration:

### How It Works

1. **Tool Metadata**: Each MCP tool has an energy tier requirement
   - `webresearch_search` → **small tier** (HTTP requests + text processing)
   - Future `code_analyze` → **big tier** (complex AST parsing)

2. **Dynamic Routing**: The orchestrator selects workers based on:
   - Tool's tier requirement
   - Current energy budget mode (performance/balanced/eco)
   - Worker availability
   - Estimated energy cost

3. **Energy Tracking**: Every tool call is logged with:
   - Execution duration
   - Worker tier used
   - Estimated energy consumption

### Viewing Energy Metrics

```bash
# Check orchestrator logs for energy routing decisions
docker logs fluxibri-orchestrator-1 | grep MCP_WEBRESEARCH

# Example log entry:
# 2025-10-29T16:30:15Z INFO 🔍 [MCP_WEBRESEARCH] Executing web search
#   query="solar panels 2025"
#   max_results=5
#   tier_selected="small"
#   energy_mode="balanced"
#   worker="http-ollama-small"
```

## Troubleshooting

### Tool Not Appearing in Open WebUI

**Symptom:** `webresearch_search` doesn't show up in Functions list

**Solutions:**

1. **Verify MCP Gateway is Running:**
   ```bash
   docker ps | grep mcp_gateway
   curl http://localhost:8200/health
   ```

2. **Check OpenAPI Schema:**
   ```bash
   curl http://localhost:8200/openapi.json | jq .
   ```

3. **Reload Open WebUI:**
   - Settings → Functions → Refresh icon
   - Or restart Open WebUI container

### Tool Call Fails

**Symptom:** Error when LLM tries to use the tool

**Debug Steps:**

1. **Check MCP Gateway Logs:**
   ```bash
   docker logs fluxibri-mcp_gateway-1 --tail 50 -f
   ```

2. **Verify Orchestrator Connection:**
   ```bash
   # MCP gateway should connect to orchestrator
   docker logs fluxibri-mcp_gateway-1 | grep orchestrator
   ```

3. **Test Tool Directly:**
   ```bash
   curl -X POST http://localhost:8200/tools/webresearch_search \
     -H "Content-Type: application/json" \
     -d '{"query": "test", "max_results": 3}'
   ```

### No Search Results Returned

**Symptom:** Tool executes but returns empty results

**Solutions:**

1. **Check SearxNG Service:**
   ```bash
   docker ps | grep searxng
   curl http://localhost:8888/search?q=test&format=json
   ```

2. **Verify Network Connectivity:**
   ```bash
   # MCP gateway should reach SearxNG
   docker exec fluxibri-mcp_gateway-1 curl http://searxng:8080/search?q=test&format=json
   ```

3. **Check SearxNG Rate Limits:**
   ```bash
   # Look for 429 errors in SearxNG logs
   docker logs fluxibri-searxng-1 | grep 429
   ```

## Advanced Configuration

### Custom Energy Modes

You can configure default energy modes for MCP tools in `.env.local`:

```bash
# Default energy mode for all MCP tools
MCP_DEFAULT_ENERGY_MODE=balanced

# Per-tool overrides
MCP_WEBRESEARCH_ENERGY_MODE=eco  # Use smallest worker possible
MCP_CODE_ANALYZE_ENERGY_MODE=performance  # Always use big tier
```

### Tool-Specific Settings

Configure web research tool behavior:

```bash
# Maximum results limit
WEBRESEARCH_MAX_RESULTS=20

# Default language
WEBRESEARCH_DEFAULT_LANG=en

# Timeout for search requests
WEBRESEARCH_TIMEOUT_SECONDS=30

# SearxNG fallback endpoints
SEARXNG_FALLBACKS=https://searx.be/search,https://searx.ninja/search
```

### Rate Limiting

Protect against excessive tool usage:

```bash
# Max tool calls per user per minute
MCP_RATE_LIMIT_PER_USER=10

# Max tool calls globally per minute
MCP_RATE_LIMIT_GLOBAL=100

# Enable cost tracking
MCP_TRACK_COSTS=true
```

## Future Tools (Roadmap)

The MCP integration will expand with additional tools:

### Planned Tools

1. **RAG Query** (`rag_query`)
   - Search your document corpus
   - Tier: small
   - Status: In development

2. **Code Analysis** (`code_analyze`)
   - AST parsing and code understanding
   - Tier: big
   - Status: Planned

3. **Image Description** (`image_describe`)
   - Vision model for document OCR
   - Tier: big (multimodal)
   - Status: Planned

4. **Math Calculator** (`math_calculate`)
   - Simple arithmetic operations
   - Tier: micro
   - Status: Planned

### Installing Additional Tools

Future versions will support user-installed MCP tools:

```bash
# Install a community MCP tool (future feature)
./fluxibri mcp install github.com/user/custom-tool

# List installed tools
./fluxibri mcp list

# Enable/disable tools
./fluxibri mcp enable custom-tool
./fluxibri mcp disable custom-tool
```

## API Reference

### OpenAPI Schema

The MCP gateway exposes an OpenAPI 3.0 schema for auto-discovery:

**GET `/openapi.json`**

Returns the complete OpenAPI specification for all available tools.

### Health Check

**GET `/health`**

Returns service health status:

```json
{
  "status": "healthy",
  "service": "mcp-gateway",
  "timestamp": 1730221200
}
```

### List Tools

**GET `/tools`**

Returns available MCP tools:

```json
{
  "tools": [
    {
      "name": "webresearch_search",
      "description": "Search the web using SearxNG",
      "endpoint": "/tools/webresearch_search",
      "method": "POST"
    }
  ]
}
```

### Execute Tool

**POST `/tools/{tool_name}`**

Execute a specific MCP tool:

**Example:**
```bash
curl -X POST http://localhost:8200/tools/webresearch_search \
  -H "Content-Type: application/json" \
  -d '{
    "query": "Model Context Protocol",
    "max_results": 5,
    "language": "en"
  }'
```

**Response:**
```json
{
  "query": "Model Context Protocol",
  "count": 5,
  "results": [
    {
      "url": "https://modelcontextprotocol.io",
      "title": "Model Context Protocol",
      "snippet": "MCP is an open protocol...",
      "source": "duckduckgo"
    }
  ]
}
```

## Best Practices

### 1. Tool Selection

- **Use web search for**: Current events, recent information, factual verification
- **Don't use for**: Simple calculations, code generation, general knowledge

### 2. Query Optimization

**Good Queries:**
```
"latest climate change research 2025"
"best practices for solar panel installation"
"Python async programming tutorial"
```

**Poor Queries:**
```
"search" (too vague)
"what is 2+2" (use calculator, not web search)
"tell me about Python" (too broad, general knowledge)
```

### 3. Energy Efficiency

- **Eco mode**: Use `max_results=3` for quick lookups
- **Balanced mode**: Default `max_results=5`
- **Performance mode**: Use `max_results=10-20` for comprehensive research

### 4. Result Validation

Always verify tool results:
- Check source URLs for credibility
- Cross-reference multiple results
- Be aware of potential outdated information

## Support

For issues or questions:

1. **Documentation**: Check `docs/7_archive/legacy_llmd/architecture/MCP_INTEGRATION.md`
2. **Logs**: `docker logs fluxibri-mcp_gateway-1`
3. **GitHub Issues**: https://github.com/mfahsold/fluxibri_core/issues
4. **Community**: Join our Discord (link in README)

## Changelog

### v1.0.0 (2025-10-29)

- Initial MCP integration
- Added `webresearch_search` tool
- OpenAPI gateway for Open WebUI compatibility
- Energy-aware tool routing
- Distributed execution via orchestrator
