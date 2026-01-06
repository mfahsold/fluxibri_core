---
title: "Web Search Endpoint Usage Guide"
summary: "AI agent integration for Fluxibri's private web search via MCP"
updated: 2026-01-06
---

# Web Search Endpoint Usage Guide (SearXNG MCP)

## Overview

Fluxibri provides **private, local web search** via the **SearXNG MCP Server**—no external APIs, no tracking, no data leaves the cluster.

**Architecture:**
```
Your AI Agent (VSCode/Claude/Cursor)
      ↓ stdio (MCP)
MCP SearXNG Server (K8s Pod)
      ↓ HTTP
SearXNG Service (Local search engine)
      ↓
70+ aggregated search engines (Google, DDG, Wikipedia, arXiv, etc.)
```

---

## Quick Start (5 minutes)

### 1. Verify MCP Server is Running

```bash
# Check pod status
kubectl get pods -n default -l app=mcp-searxng -o wide

# Should see:
# NAME                        READY   STATUS    ...
# mcp-searxng-xxxxx           1/1     Running   ...
```

### 2. Add to Your Editor

**VSCode (GitHub Copilot):**
```json
// ~/.config/Code/User/settings.json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-search": {
          "command": "kubectl",
          "args": [
            "exec", "-i", "deployment/mcp-searxng", 
            "--", "python3", "/app/mcp-searxng-server.py"
          ],
          "description": "Fluxibri web search (SearXNG)"
        }
      }
    }
  }
}
```

**Claude / Cline Extension:**
```json
// ~/.config/cline/cline_mcp_settings.json
{
  "mcpServers": {
    "fluxibri-search": {
      "command": "kubectl",
      "args": [
        "exec", "-i", "deployment/mcp-searxng",
        "--", "python3", "/app/mcp-searxng-server.py"
      ]
    }
  }
}
```

**Cursor / Continue.dev:**
```json
{
  "mcp": {
    "servers": {
      "fluxibri-search": {
        "command": "kubectl",
        "args": [
          "exec", "-i", "deployment/mcp-searxng",
          "--", "python3", "/app/mcp-searxng-server.py"
        ]
      }
    }
  }
}
```

### 3. Test It

**Ask your AI agent:**
```
"Search the web for 'Kubernetes 1.34 release notes'"
```

**Expected response:**
```
# Search Results for 'Kubernetes 1.34 release notes'

1. **[Kubernetes Releases - v1.34 | Kubernetes](https://kubernetes.io/blog/...)**
   _Kubernetes v1.34 was released on December 10, 2024..._

2. **[Release Notes - v1.34 | GitHub](https://github.com/kubernetes/kubernetes/releases/tag/v1.34.0)**
   _Release date: December 10, 2024..._

...
```

---

## Available Endpoints

### 1. `web_search` Tool

**Purpose:** Perform private web searches using local SearXNG aggregation.

**Parameters:**

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `query` | string | ✅ Yes | - | Your search query (e.g., "Python async patterns") |
| `lang` | string | ❌ No | `en` | Language code: `en`, `de`, `fr`, `es`, `zh`, etc. |
| `safesearch` | integer | ❌ No | `0` | Safe search level: `0`=off, `1`=moderate, `2`=strict |
| `engines` | array | ❌ No | (all) | Specific engines: `["google", "duckduckgo", "wikipedia"]` |

**Example Call (JSON):**
```json
{
  "query": "sustainable AI computing",
  "lang": "en",
  "safesearch": 0
}
```

**Response Format:**
```markdown
# Search Results for 'sustainable AI computing'

1. **[Title Here](https://example.com/link)**
   _First 200 chars of snippet text..._

2. **[Another Result](https://example.com/link2)**
   _Next snippet..._

[... up to 10 results ...]
```

---

### 2. `search_health` Tool

**Purpose:** Check if SearXNG service is healthy and responsive.

**Parameters:** None

**Example Call:**
```json
{}
```

**Response Format:**
```markdown
# SearXNG Status ✓

- **Status**: Healthy
- **Uptime**: 86400s
- **Threads**: 12
- **Engines**: 70 configured
```

---

## Advanced Usage

### Filtering by Search Engine

Search only Wikipedia or academic sources:

```json
{
  "query": "quantum computing applications",
  "lang": "en",
  "engines": ["wikipedia", "arxiv", "scholar"]
}
```

**Available Engines:**
- **News:** `google`, `bing`, `duckduckgo`, `qwant`
- **Academic:** `arxiv`, `scholar`, `pubmed`
- **Code:** `github`, `codeberg`, `sourcehut`
- **Reference:** `wikipedia`, `wikidata`
- **Tech:** `stack overflow`, `pypi`, `docker hub`
- **Social:** `reddit`, `mastodon`

### Safe Search Levels

```json
{
  "query": "AI safety",
  "safesearch": 2  // Strict: exclude adult/violent content
}
```

**Levels:**
- `0` = Off (all results)
- `1` = Moderate (some filtering)
- `2` = Strict (aggressive filtering)

### Language-Specific Search

```json
{
  "query": "maschinelles Lernen",
  "lang": "de"  // German results
}
```

---

## Troubleshooting

### Pod Not Running

**Problem:** `kubectl get pods` shows `CrashLoopBackOff` or `Error`

**Solution:**
```bash
# Check logs
kubectl logs deployment/mcp-searxng --tail=50

# Common issues:
# 1. SearXNG service not accessible
kubectl exec -it deployment/mcp-searxng -- \
  curl -v http://searxng:8080/status

# 2. MCP SDK not installed
kubectl exec deployment/mcp-searxng -- pip list | grep mcp

# 3. Python import errors
kubectl exec deployment/mcp-searxng -- \
  python3 -c "from mcp.server import Server; print('MCP OK')"
```

### No Search Results

**Problem:** Search tool returns empty or no results

**Possible causes:**
1. **SearXNG not responding** → Check `search_health` tool
2. **Network isolation** → Verify network policies aren't blocking searches
3. **Rate limiting** → Too many requests; wait 30s
4. **Query timeout** → Very broad queries may timeout (30s limit)

**Debug:**
```bash
# Test SearXNG directly
kubectl exec -it deployment/mcp-searxng -- \
  python3 -c "
import httpx
resp = httpx.get('http://searxng:8080/search?q=test&format=json', timeout=10)
print(resp.json()['results'][:3])
"
```

### Timeout Errors

**Problem:** Searches take >30 seconds and fail

**Solution:** Increase timeout in deployment:
```bash
# Edit deployment
kubectl set env deployment/mcp-searxng \
  SEARXNG_TIMEOUT=60

# Verify
kubectl exec deployment/mcp-searxng -- \
  env | grep SEARXNG_TIMEOUT
```

### Agent Doesn't Recognize Tool

**Problem:** AI agent says tool doesn't exist

**Solution:**
```bash
# Verify tool is exported
kubectl exec -it deployment/mcp-searxng -- \
  python3 -c "
import sys; sys.path.insert(0, '/app')
from mcp_searxng_server import create_app
app = create_app()
tools = [t.name for t in app._tools]
print('Available tools:', tools)
"

# Should show: ['web_search', 'search_health']
```

---

## Performance

| Metric | Typical Value |
|--------|---------------|
| Search latency | 2-8 seconds |
| Engine aggregation time | 1-3 seconds |
| Network overhead | <500ms |
| Max results per query | 10 |
| Max concurrent searches | 100/min per pod |
| Result freshness | Real-time (engines vary) |

---

## Privacy & Security

✅ **All queries stay local** — No data sent to external services  
✅ **No user tracking** — SearXNG doesn't track IPs or queries  
✅ **GDPR compliant** — No personal data collection  
✅ **Rate limited** — 100 req/min per client (Traefik middleware)  
✅ **Pod isolation** — Non-root user (UID 1000), dropped capabilities  
✅ **Encrypted traffic** — TLS for external Ingress  

---

## Configuration Reference

**Environment variables (Deployment):**
```yaml
env:
- name: SEARXNG_HOST
  value: "http://searxng"              # SearXNG service URL
- name: SEARXNG_TIMEOUT
  value: "30"                          # Timeout in seconds
- name: MCP_LOG_LEVEL
  value: "INFO"                        # Python logging level
```

**Resource limits (Deployment):**
```yaml
resources:
  requests:
    cpu: 100m
    memory: 256Mi
  limits:
    cpu: 500m
    memory: 1Gi
```

---

## Next Steps

- **Deployment:** See [MCP SearXNG Server Setup](../setup/MCP_Search_Integration.md)
- **Architecture:** See [MCP Integration Overview](./MCP_Integration_Guide.md)
- **Troubleshooting:** See [MCP SearXNG Setup](../setup/MCP_Search_Integration.md#troubleshooting)

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready  
**Maintainer:** Fluxibri Core Team
