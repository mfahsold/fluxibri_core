---
title: "SearXNG MCP Integration for AI Assistants"
summary: "Privacy-preserving web search for GitHub Copilot, Cline, and OpenWebUI"
updated: 2026-03-06
---

# SearXNG MCP Integration Guide

**Privacy-preserving web search** powered by SearXNG metasearch engine with MCP protocol support.

## ✅ Current Status (2026-03-06)

- **Service**: ✅ Healthy and operational
- **Engines**: Brave (100), Startpage (90), Qwant (85), DuckDuckGo (50)
- **Testing**: 26 results for "kubernetes deployment" query
- **Integrations**: GitHub Copilot, Cline, OpenWebUI (via LiteLLM)

## 🚀 Quick Start

### Docker Compose Deployment

```bash
cd deploy/compose
docker compose --profile cognee up -d searxng mcp-searxng
```

### Service Endpoints

| Service | URL | Purpose |
|---------|-----|---------|
| SearXNG Web UI | http://localhost:8888 | Human-readable web interface |
| MCP Server | http://localhost:8082 | MCP protocol for AI assistants |

## 🔧 GitHub Copilot Integration (VS Code)

Add to `.vscode/settings.json` or global VS Code settings:

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-searxng": {
          "command": "docker",
          "args": [
            "exec", "-i", 
            "fluxibri-mcp-searxng", 
            "python", "-m", "searxng_mcp.server"
          ],
          "description": "Fluxibri SearXNG privacy-preserving web search"
        }
      }
    }
  }
}
```

**Restart VS Code** after adding the configuration.

### Usage in Copilot Chat

Once configured, Copilot can automatically call the `web_search` tool:

```
@workspace Search the web for Kubernetes best practices for resource limits
```

Copilot will use SearXNG to fetch results and summarize them for you.

## 🤖 Cline Integration

Add to `cline_mcp_settings.json`:

```json
{
  "mcpServers": {
    "fluxibri-searxng": {
      "command": "docker",
      "args": [
        "exec", "-i",
        "fluxibri-mcp-searxng",
        "python", "-m", "searxng_mcp.server"
      ]
    }
  }
}
```

## 🌐 OpenWebUI Integration

SearXNG is automatically available to OpenWebUI users via LiteLLM routing.

**No configuration needed** - just ask your chat model to search the web:

```
Please search the web for the latest Kubernetes security best practices.
```

## 🧪 Testing the Integration

### Manual MCP Test

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}' | \
  docker exec -i fluxibri-mcp-searxng python -m searxng_mcp.server
```

**Expected output**: JSON response listing the `web_search` tool.

### Search Test

```bash
docker exec fluxibri-mcp-searxng python3 -c "
import httpx
url = 'http://searxng:8080/search'
params = {'q': 'kubernetes deployment', 'format': 'json', 'pageno': 1}
response = httpx.get(url, params=params, timeout=10.0)
results = response.json().get('results', [])
print(f'Found {len(results)} results')
for r in results[:3]:
    print(f'- {r[\"title\"][:60]}...')
"
```

**Expected**: List of 3 search results with titles.

## 🔍 Search Engines Configuration

Current engine weights (higher = preferred):

| Engine | Weight | Notes |
|--------|--------|-------|
| Brave | 100 | Privacy-focused, no tracking |
| Startpage | 90 | Google results without tracking |
| Qwant | 85 | EU-based, GDPR compliant |
| DuckDuckGo | 50 | Fallback (CAPTCHA issues) |

**Configuration**: `deploy/compose/searxng-settings.yml`

## 🐛 Troubleshooting

### Service Not Healthy

```bash
docker ps --filter name=mcp-searxng
docker logs fluxibri-mcp-searxng --tail 20
```

### Port Conflict (8082 already in use)

Check what's using the port:

```bash
lsof -i :8082
# or
ss -tuln | grep 8082
```

If needed, change the port in `deploy/compose/docker-compose.yml`:

```yaml
mcp-searxng:
  ports:
    - "8083:8081"  # Change host port to 8083
```

### CAPTCHA Errors

If you see `SearxEngineCaptchaException` in logs:

1. DuckDuckGo weight is already reduced to 50
2. Add more engines to `searxng-settings.yml`
3. Consider disabling DuckDuckGo entirely:

```yaml
- name: duckduckgo
  disabled: true  # Add this line
```

### No Search Results

Verify SearXNG backend is working:

```bash
curl "http://localhost:8888/search?q=test&format=json" | jq '.results | length'
```

Should return a number > 0.

## 📊 Performance Metrics

- **Latency**: < 2s for most queries (depends on search engines)
- **Cache**: SearXNG caches results internally (configurable)
- **Privacy**: No IP logging, no tracking cookies
- **Engines**: 4 active engines for redundancy

## 🔒 Security & Privacy

- **No tracking**: SearXNG strips tracking parameters
- **No logs**: Search queries are not persisted
- **Local-first**: All data stays within your infrastructure
- **GDPR compliant**: No PII sent to external services

## 📚 Additional Resources

- **SearXNG Documentation**: https://docs.searxng.org/
- **MCP Protocol**: https://modelcontextprotocol.io/
- **Fluxibri Architecture**: [SYSTEM_OVERVIEW.md](../../SYSTEM_OVERVIEW.md)
- **Engine Configuration**: `deploy/compose/searxng-settings.yml`

## 🚀 Next Steps

1. **Tune engines**: Add more engines to `searxng-settings.yml`
2. **Custom filters**: Configure safe search, language preferences
3. **Monitor usage**: Check logs for popular search patterns
4. **Cluster deployment**: Deploy to K3s for HA (see K3s docs)

---

**Status**: ✅ Operational (2026-03-06)
**Maintainer**: Fluxibri Core Team
**Support**: See [CONTRIBUTING.md](../../../CONTRIBUTING.md)
