---
title: "Web Search Integration - Complete Guide"
summary: "Fluxibri search endpoints (web_search, search_health) with configs for VSCode, Claude, Cursor"
updated: 2026-01-06
---

# Web Search Integration - Complete Guide

## 📚 Documentation Structure

### For End Users (Want to use search in your AI agent?)
→ **[Search Endpoint Usage Guide](../use/Search_Endpoint_Usage_Guide.md)**
- Quick start (5 min)
- Tool parameters & examples
- Troubleshooting

### For Operators (Want to deploy/maintain the service?)
→ **[Search Endpoint Deployment](./Search_Endpoint_Deployment.md)**
- Installation steps
- Configuration options
- Kubernetes manifests
- Scaling & monitoring

### For Integrators (Want detailed API specs?)
→ **[MCP Search Endpoint Reference](../../3_reference/MCP_Search_Endpoint_Reference.md)**
- OpenAPI-style tool specs
- Request/response formats
- Error handling
- Integration examples

---

## 🚀 Quick Setup (3 steps)

### 1. Deploy MCP Server

```bash
kubectl apply -k deploy/k3s/core/mcp-servers/
kubectl get pods -l app=mcp-searxng
# Should see 2/2 pods Running
```

### 2. Add to Your Editor

**VSCode:**
Copy [`examples/vscode-copilot-mcp-fluxibri-search.json`](../../examples/vscode-copilot-mcp-fluxibri-search.json) to `~/.config/Code/User/settings.json`

**Claude/Cline:**
Copy [`examples/cline-mcp-fluxibri-search.json`](../../examples/cline-mcp-fluxibri-search.json) to `~/.config/cline/cline_mcp_settings.json`

**Cursor:**
Copy [`examples/cursor-mcp-fluxibri-search.json`](../../examples/cursor-mcp-fluxibri-search.json) to `.cursor/cursor_mcp_settings.json`

### 3. Test It

```
Ask your AI agent: "Search for Python async patterns"
```

✅ Done! You now have private, local web search.

---

## 🛠️ Available Tools

### `web_search`
Search the web using local SearXNG engine (70+ aggregated sources).

**Parameters:**
- `query` (required): Search term
- `lang` (optional): Language code (en, de, fr, etc.)
- `safesearch` (optional): 0=off, 1=moderate, 2=strict
- `engines` (optional): Specific engines (google, wikipedia, arxiv, etc.)

**Example:**
```json
{
  "query": "sustainable AI computing",
  "lang": "en",
  "safesearch": 0
}
```

### `search_health`
Check if SearXNG service is healthy.

**Parameters:** None

**Response:** Status, uptime, thread count, engine count

---

## 📁 Configuration Files

### Provided Examples

| File | Purpose | Use For |
|------|---------|---------|
| `examples/vscode-copilot-mcp-fluxibri-search.json` | VSCode settings | GitHub Copilot users |
| `examples/cline-mcp-fluxibri-search.json` | Cline settings | Claude API (Cline ext) |
| `examples/cursor-mcp-fluxibri-search.json` | Cursor settings | Cursor IDE users |

### Kubernetes Manifests

| File | Purpose |
|------|---------|
| `deploy/k3s/core/mcp-servers/kustomization.yaml` | Kustomize base |
| `deploy/k3s/core/mcp-servers/mcp-searxng-deployment.yaml` | Pod spec |
| `deploy/k3s/core/mcp-servers/mcp-searxng-service.yaml` | Service |
| `deploy/k3s/core/mcp-servers/mcp-searxng-server.py` | Server code |
| `deploy/k3s/core/mcp-servers/Dockerfile.searxng` | Docker image |

### Build Scripts

| Script | Purpose |
|--------|---------|
| `deploy/k3s/core/mcp-servers/build-searxng.sh` | Build multi-arch image |
| `scripts/setup-mcp-search.sh` | Full setup automation |

---

## 🔧 Environment Variables

### MCP Server (Deployment)

```yaml
env:
- name: SEARXNG_HOST
  value: "http://searxng"        # Internal service URL
- name: SEARXNG_TIMEOUT
  value: "30"                    # Search timeout (seconds)
- name: MCP_LOG_LEVEL
  value: "INFO"                  # Logging: DEBUG|INFO|WARNING|ERROR
```

---

## 🔍 Search Engine Reference

### Available Engines
```
google, bing, duckduckgo, qwant, startpage,
wikipedia, wikidata, arxiv, scholar, pubmed,
github, gitlab, codeberg, sourcehut,
stackoverflow, reddit, mastodon, lobsters,
pypi, npm, docker, news
```

### Usage Example
```json
{
  "query": "machine learning papers",
  "engines": ["arxiv", "scholar"]  // Academic sources only
}
```

---

## 📊 Performance

| Metric | Typical | Max |
|--------|---------|-----|
| Latency | 2-8s | 30s |
| Results | 5-10 | 10 |
| Concurrent req | 100/min | per pod |
| Payload | 5-20 KB | 100 KB |

---

## 🔒 Security & Privacy

✅ **All queries stay local** — No egress to external APIs  
✅ **No user tracking** — SearXNG doesn't track IPs or queries  
✅ **GDPR compliant** — No personal data collection  
✅ **Rate limited** — 100 req/min per client  
✅ **Non-root pods** — UID 1000, dropped capabilities  
✅ **TLS enabled** — HTTPS for external access  

---

## ❓ Common Questions

### Q: How do I use it in VSCode?
A: Copy `examples/vscode-copilot-mcp-fluxibri-search.json` to your settings.json and reload VSCode.

### Q: Can I restrict searches to specific engines?
A: Yes! Use the `engines` parameter: `["wikipedia"]` for Wikipedia only, `["arxiv", "scholar"]` for academic papers, etc.

### Q: What's the latency?
A: Typically 2-8 seconds (SearXNG aggregates results from 70+ engines). Max 30 seconds before timeout.

### Q: Is my search data private?
A: Yes, completely. All queries stay within your Fluxibri cluster. No data sent externally.

### Q: Can I increase the timeout?
A: Yes, set `SEARXNG_TIMEOUT=60` in the deployment environment variables and redeploy.

### Q: How many concurrent searches can it handle?
A: Per pod: 100 req/min. Scale horizontally by increasing `replicas` in the deployment.

---

## 📖 Related Documentation

- **Setup Guide:** [Search Endpoint Deployment](./Search_Endpoint_Deployment.md)
- **API Reference:** [MCP Search Endpoint Reference](../../3_reference/MCP_Search_Endpoint_Reference.md)
- **Usage Guide:** [Search Endpoint Usage Guide](../use/Search_Endpoint_Usage_Guide.md)
- **SearXNG Docs:** https://docs.searxng.org/
- **MCP Protocol:** https://modelcontextprotocol.io/

---

## 📞 Support

**Issue:** Pod crashes → Check [Deployment guide § Troubleshooting](./Search_Endpoint_Deployment.md#troubleshooting)  
**Issue:** No search results → Check [Usage guide § Troubleshooting](../use/Search_Endpoint_Usage_Guide.md#troubleshooting)  
**Issue:** Tool not recognized → Check [Reference § Error Handling](../../3_reference/MCP_Search_Endpoint_Reference.md#error-handling)

---

## 📋 Checklist

- [ ] Deploy: `kubectl apply -k deploy/k3s/core/mcp-servers/`
- [ ] Verify: `kubectl get pods -l app=mcp-searxng`
- [ ] Configure: Copy example config to your editor
- [ ] Test: Ask AI agent to search for something
- [ ] Monitor: `kubectl logs deployment/mcp-searxng`

---

**Last Updated:** 2026-01-06  
**Status:** Production-ready  
**Maintainer:** Fluxibri Core Team

---

## File Locations Summary

```
📂 docs/
  ├─ 2_how-to/
  │  ├─ deploy/
  │  │  └─ Search_Endpoint_Deployment.md    ← Setup/ops guide
  │  └─ use/
  │     └─ Search_Endpoint_Usage_Guide.md   ← End-user guide
  └─ 3_reference/
     └─ MCP_Search_Endpoint_Reference.md    ← API specs

📂 examples/
  ├─ vscode-copilot-mcp-fluxibri-search.json   ← VSCode config
  ├─ cline-mcp-fluxibri-search.json            ← Claude config
  └─ cursor-mcp-fluxibri-search.json           ← Cursor config

📂 deploy/k3s/core/mcp-servers/
  ├─ mcp-searxng-deployment.yaml
  ├─ mcp-searxng-service.yaml
  ├─ mcp-searxng-server.py
  ├─ Dockerfile.searxng
  └─ build-searxng.sh
```
