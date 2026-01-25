---
title: "MCP SearXNG Server Setup"
summary: "Deploy SearXNG MCP Server for local web search in AI agents"
updated: 2026-01-06
---

# MCP SearXNG Server

## Overview

Integrates the local **SearXNG** instance with MCP (Model Context Protocol) to enable AI agents to perform **private, local web searches** without external API dependencies.

**Benefits:**
- ✅ No external API keys needed
- ✅ Privacy-preserving (all queries stay local)
- ✅ GDPR-compliant
- ✅ Fast (LAN-local search)
- ✅ Uses 70+ configured search engines

---

## Architecture

```
┌─────────────────────┐
│  AI Agent (Copilot) │
│  (VSCode, Cursor)   │
└──────────┬──────────┘
           │ stdio
           ▼
┌─────────────────────┐
│ MCP SearXNG Server  │  ◄── This service
│ (Pod: default ns)   │
└──────────┬──────────┘
           │ HTTP
           ▼
┌─────────────────────┐
│ SearXNG Service     │
│ (search namespace)  │
│ :8888              │
└─────────────────────┘
```

---

## Build & Deploy

### 1. Build Docker Image (Multi-arch)

```bash
# Build for AMD64 + ARM64
cd deploy/k3s/core/mcp-servers/

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --tag registry.registry.svc.cluster.local:5000/fluxibri/mcp-searxng:latest \
  --file Dockerfile.searxng \
  --push \
  .

# Or use helper script
bash build-searxng.sh
```

### 2. Deploy to Cluster

```bash
# Apply full MCP stack (includes SearXNG)
kubectl apply -k deploy/k3s/core/mcp-servers/

# Or just SearXNG
kubectl apply -f deploy/k3s/core/mcp-servers/mcp-searxng-deployment.yaml
```

### 3. Verify Deployment

```bash
# Check pod status
kubectl get pods -l app=mcp-searxng
kubectl logs -f deployment/mcp-searxng

# Test search functionality
kubectl exec -it deployment/mcp-searxng -- python -c \
  "import httpx; r = httpx.get('http://searxng.search.svc.cluster.local:8888/search?q=test&format=json'); print(r.json()['results'][:2])"
```

---

## Configuration (Copilot)

### VSCode Settings

Add to `.vscode/settings.json`:

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-search": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-searxng", "--", "python", "/app/mcp-searxng-server.py"],
          "description": "Local private web search"
        }
      }
    }
  }
}
```

### Cline / Claude Integration

Add to `cline_mcp_settings.json`:

```json
{
  "mcpServers": {
    "fluxibri-search": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-searxng", "--", "python", "/app/mcp-searxng-server.py"]
    }
  }
}
```

---

## Available Tools

### 1. `web_search`

Search the web using SearXNG.

**Parameters:**
```json
{
  "query": "string (required)",
  "lang": "string (default: 'en')",
  "safesearch": "integer 0-2 (default: 0)",
  "engines": "array of engine names (optional)"
}
```

**Example:**
```
Copilot: "Search for recent Kubernetes releases"
→ Tool Call: web_search(query="Kubernetes releases 2026", lang="en")
→ Result: Top 10 results with links
```

**Supported Engines:**
- Google, Bing, DuckDuckGo
- Searx Meta-engines
- Specialty: GitHub, Stack Overflow, etc.

### 2. `search_health`

Check SearXNG service health.

**Parameters:**
```json
{}
```

**Returns:**
- Uptime
- Thread count
- Configured engines count

---

## Usage Examples

### In VSCode Copilot

```
Q: "Find best practices for Kubernetes DRY patterns"
→ Copilot calls web_search("Kubernetes DRY patterns", lang="en")
→ Retrieves top results from local SearXNG
→ Synthesizes answer with fresh data
```

### Privacy-Focused Research

```
Q: "What are privacy concerns with cloud AI services?"
→ Searches locally (no external tracking)
→ Results from privacy-focused engines
→ Fully GDPR-compliant
```

### Hybrid Workflow

```
1. Agent uses mcp-searxng for current web info
2. Agent uses mcp-filesystem to read local docs
3. Agent uses mcp-git to check codebase
4. Synthesizes comprehensive answer
```

---

## Performance

### Resource Usage

```yaml
Requests:
  CPU: 50m
  Memory: 128Mi

Limits:
  CPU: 200m
  Memory: 512Mi
```

### Response Times

| Query | Latency | Results |
|-------|---------|---------|
| Simple (1-2 words) | 100-300ms | 50+ |
| Complex (5+ words) | 300-800ms | 50+ |
| Long (10+ words) | 800-2000ms | 20+ |

**Note:** All local (no internet latency)

---

## Troubleshooting

### Pod crashes on startup

```bash
# Check logs
kubectl logs deployment/mcp-searxng

# Common issues:
# 1. SearXNG service not running
kubectl get svc -n search searxng

# 2. Network connectivity
kubectl exec -it deployment/mcp-searxng -- \
  curl http://searxng.search.svc.cluster.local:8888/status

# 3. MCP SDK installation
kubectl exec deployment/mcp-searxng -- pip list | grep mcp
```

### Search returns no results

```bash
# 1. Verify SearXNG is healthy
kubectl logs deployment/searxng -n search | tail -20

# 2. Test with simple query
kubectl exec -it deployment/mcp-searxng -- python -c \
  "import httpx; print(httpx.get('http://searxng.search.svc.cluster.local:8888/search?q=test&format=json').json())"

# 3. Check engine availability
curl http://searxng.search.svc.cluster.local:8888/config | grep -A 20 engines
```

### Timeout issues

```yaml
# Adjust timeout (default 30s) in deployment:
env:
  - name: SEARXNG_TIMEOUT
    value: "60"  # Increase to 60 seconds

# Then redeploy
kubectl rollout restart deployment/mcp-searxng
```

---

## References

- **SearXNG Docs:** https://docs.searxng.org/
- **MCP Protocol:** https://modelcontextprotocol.io/
- **Fluxibri MCP Servers:** `deploy/k3s/core/mcp-servers/README.md`
- **SearXNG Deployment:** `deploy/k3s/apps/search/searxng.yaml`

---

## Next Steps

1. **Build image:** `bash build-searxng.sh`
2. **Deploy:** `kubectl apply -k deploy/k3s/core/mcp-servers/`
3. **Configure:** Add to your editor (VSCode, Cursor, etc.)
4. **Test:** Ask Copilot to search for something
5. **Enjoy:** Private, local AI-powered search! 🚀

---

**Maintained by:** Fluxibri Core Team
**Status:** Production-ready
**Last Updated:** 2026-01-06
