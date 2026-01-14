---
title: "MCP Search Endpoint Reference"
summary: "Complete OpenAPI-style specification for web_search and search_health tools"
updated: 2026-01-06
---

# MCP Search Endpoint Reference

## Server Information

| Property | Value |
|----------|-------|
| **Name** | mcp-searxng |
| **Protocol** | Model Context Protocol (MCP) v1.x |
| **Transport** | stdio (JSON-RPC 2.0) |
| **Deployment** | Kubernetes (K8s) Pod |
| **Namespace** | default |
| **Service** | mcp-searxng (ClusterIP, port 3000) |
| **Base URL** | kubernetes://deployment/mcp-searxng |

---

## Tool: `web_search`

### Description
Perform private web searches using the local SearXNG search engine. Returns up to 10 aggregated results from 70+ configured search engines without external API calls or user tracking.

### URL Pattern
```
POST /tools/call
Tool ID: web_search
```

### Request

**Parameters:**
```typescript
{
  query: string;           // Search query (required)
  lang?: string;           // Language code (optional, default: "en")
  safesearch?: 0 | 1 | 2; // Safe search level (optional, default: 0)
  engines?: string[];      // Specific engines to use (optional)
}
```

### Request Examples

**Basic Search:**
```json
{
  "query": "Kubernetes API Server"
}
```

**With Language:**
```json
{
  "query": "machine learning",
  "lang": "de"
}
```

**With Safe Search:**
```json
{
  "query": "AI ethics",
  "safesearch": 1
}
```

**Engine-Specific:**
```json
{
  "query": "paper on neural networks",
  "engines": ["arxiv", "scholar"]
}
```

### Response

**Type:** `text/markdown`

**Format:**
```markdown
# Search Results for '{query}'

1. **[{title}]({url})**
   _{snippet}..._

2. **[{title}]({url})**
   _{snippet}..._

[... up to 10 results ...]
```

### Response Examples

**Success (200 OK):**
```markdown
# Search Results for 'Python async'

1. **[Python asyncio — Asynchronous I/O](https://docs.python.org/3/library/asyncio.html)**
   _asyncio is a library to write concurrent code using async/await syntax. Provides infrastructure for..._

2. **[AsyncIO Tutorial - Real Python](https://realpython.com/async-io-python/)**
   _In this tutorial, you'll learn about async IO in Python and how it improves application performance..._

3. **[Async Programming in Python - GeeksforGeeks](https://www.geeksforgeeks.org/async-programming-in-python/)**
   _In the above example, we define a coroutine function using async def..._
```

**No Results (200 OK):**
```markdown
No results found for 'xyzabc12345notarealthing'
```

**Error (400 Bad Request):**
```
Error: query parameter is required
```

**Error (500 Server Error):**
```
Search error: SearXNG service unavailable
```

### HTTP Status Codes

| Status | Meaning |
|--------|---------|
| **200** | Success; results returned or empty set |
| **400** | Bad request (missing/invalid parameter) |
| **408** | Timeout (search took >30 seconds) |
| **500** | Server error (SearXNG down, network issue) |

### Parameters Details

#### `query` (string, required)
- **Description:** The search query
- **Examples:**
  - `"sustainable computing"`
  - `"machine learning algorithms"`
  - `"Kubernetes upgrade path 1.33 to 1.34"`
- **Max length:** 1000 characters
- **Special characters:** Supported (automatically escaped)

#### `lang` (string, optional)
- **Description:** ISO 639-1 language code
- **Default:** `"en"`
- **Common values:**
  - `"en"` - English
  - `"de"` - German
  - `"fr"` - French
  - `"es"` - Spanish
  - `"zh"` - Chinese
  - `"ja"` - Japanese
  - `"ru"` - Russian
- **Full list:** See [ISO 639-1 Codes](https://en.wikipedia.org/wiki/List_of_ISO_639-1_codes)

#### `safesearch` (integer, optional)
- **Description:** Safe search filtering level
- **Default:** `0`
- **Valid values:**
  - `0` - Off (no filtering)
  - `1` - Moderate (some adult content filtered)
  - `2` - Strict (aggressive filtering)

#### `engines` (array of strings, optional)
- **Description:** Restrict search to specific engines
- **Default:** All configured engines (~70)
- **Examples:**
  - `["google", "duckduckgo"]`
  - `["wikipedia"]`
  - `["arxiv", "scholar"]`
- **Available engines:**
  ```
  google, bing, duckduckgo, startpage, qwant,
  wikipedia, wikidata, arxiv, scholar, pubmed,
  github, gitlab, sourcehut, codeberg,
  stackoverflow, stackexchange, pypi, docker,
  reddit, mastodon, lobsters, news,
  ddg-definitions, bing-news, google-images
  ```

### Performance

| Metric | Typical | Max |
|--------|---------|-----|
| **Latency** | 2-8s | 30s (timeout) |
| **Result count** | 5-10 | 10 |
| **Payload size** | 5-20 KB | 100 KB |
| **Concurrent reqs** | 100/min | per pod |

### Rate Limiting

- **Per pod limit:** 100 requests per minute
- **Global limit:** 1000 requests per minute (cluster-wide)
- **Headers:** `X-RateLimit-Remaining`, `X-RateLimit-Reset` (if implemented)
- **Excess requests:** Returns 429 Too Many Requests

---

## Tool: `search_health`

### Description
Check the health and status of the SearXNG service. Returns uptime, thread count, and number of configured search engines. Useful for diagnostics and monitoring.

### URL Pattern
```
POST /tools/call
Tool ID: search_health
```

### Request

**Parameters:**
```typescript
{
  // No parameters required
}
```

### Request Example

```json
{}
```

### Response

**Type:** `text/markdown`

**Format:**
```markdown
# SearXNG Status ✓

- **Status**: {Healthy|Degraded|Unhealthy}
- **Uptime**: {seconds}s
- **Threads**: {count}
- **Engines**: {count} configured
```

### Response Examples

**Healthy (200 OK):**
```markdown
# SearXNG Status ✓

- **Status**: Healthy
- **Uptime**: 345600s
- **Threads**: 12
- **Engines**: 70 configured
```

**Degraded (200 OK):**
```markdown
# SearXNG Status ⚠️

- **Status**: Degraded
- **Uptime**: 1200s
- **Threads**: 4
- **Engines**: 35 configured
```

**Error (500):**
```
SearXNG unavailable: Connection refused
```

### HTTP Status Codes

| Status | Meaning |
|--------|---------|
| **200** | Success; health status returned |
| **500** | SearXNG service unavailable |

---

## Error Handling

### Common Error Messages

| Error | Cause | Solution |
|-------|-------|----------|
| `query parameter is required` | Missing `query` | Provide a non-empty search query |
| `SearXNG service unavailable` | Service down | Check pod: `kubectl logs deployment/mcp-searxng` |
| `Timeout` | Search too slow | Retry with smaller query or increase timeout |
| `Invalid language code` | Unknown `lang` | Use valid ISO 639-1 code |

### Error Response Format

```json
{
  "type": "text",
  "text": "Error: {error_message}"
}
```

---

## Integration Examples

### VSCode / GitHub Copilot

```javascript
// User query in Copilot
"What are the latest Kubernetes releases?"

// Copilot calls:
web_search({
  query: "Kubernetes releases 2026",
  lang: "en",
  safesearch: 0
})

// Returns markdown with links to documentation
```

### Claude / Cline Extension

```python
# In Claude's tool use
{
  "type": "tool_use",
  "id": "search_1",
  "name": "web_search",
  "input": {
    "query": "OpenAI GPT-4 API pricing",
    "lang": "en"
  }
}

# Returns search results as markdown
```

### Programmatic (Python)

```python
import httpx
import json
from mcp.types import TextContent

# Create tool request
request = {
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/call",
    "params": {
        "name": "web_search",
        "arguments": {
            "query": "renewable energy storage",
            "lang": "en",
            "safesearch": 0
        }
    }
}

# Call via MCP
response = await mcp_client.call_tool(**request["params"])
print(response[0].text)  # Markdown results
```

---

## Deployment Configuration

### Kubernetes Deployment Spec

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-searxng
  namespace: default
  labels:
    app: mcp-searxng
spec:
  replicas: 2
  selector:
    matchLabels:
      app: mcp-searxng
  template:
    metadata:
      labels:
        app: mcp-searxng
    spec:
      containers:
      - name: searxng
        image: registry.registry.svc.cluster.local:5000/fluxibri/mcp-searxng:latest
        imagePullPolicy: Always
        ports:
        - containerPort: 3000
        env:
        - name: SEARXNG_HOST
          value: "http://searxng"
        - name: SEARXNG_TIMEOUT
          value: "30"
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 1Gi
        livenessProbe:
          exec:
            command:
            - python3
            - -c
            - "from mcp_searxng_server import main; print('OK')"
          initialDelaySeconds: 10
          periodSeconds: 30
```

### Environment Variables

```bash
# SearXNG service URL (internal to cluster)
SEARXNG_HOST=http://searxng

# Request timeout (seconds)
SEARXNG_TIMEOUT=30

# Python logging level
MCP_LOG_LEVEL=INFO
```

---

## Monitoring & Observability

### Prometheus Metrics (if enabled)

```promql
# Search latency (seconds)
mcp_searxng_search_duration_seconds

# Search errors
mcp_searxng_search_errors_total

# Health check status
mcp_searxng_health_status
```

### Logging

**Log level:** `INFO` (default)

**Sample log output:**
```
[2026-01-06 12:34:56] mcp_searxng - INFO - Starting SearXNG MCP Server
[2026-01-06 12:34:56] mcp_searxng - INFO - SearXNG endpoint: http://searxng
[2026-01-06 12:35:02] mcp_searxng - INFO - Searching: kubernetes releases (lang=en, safesearch=0)
[2026-01-06 12:35:08] mcp_searxng - INFO - Found 8 results
```

---

## Version History

| Version | Date | Changes |
|---------|------|---------|
| **1.0** | 2026-01-06 | Initial release; `web_search` and `search_health` tools |

---

## Related Documentation

- [Search Endpoint Usage Guide](./Search_Endpoint_Usage_Guide.md)
- [MCP Integration Guide](./MCP_Integration_Guide.md)
- [SearXNG Setup](../setup/MCP_Search_Integration.md)

---

**Last Updated:** 2026-01-06
**Status:** Production-ready
**Maintainer:** Fluxibri Core Team
