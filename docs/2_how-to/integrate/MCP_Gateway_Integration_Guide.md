---
title: "MCP Gateway Integration Guide - SOTA 2026"
summary: "Centralized Model Context Protocol server for all AI agents - single URL configuration"
updated: 2026-08-30
category: "how-to"
tags: ["mcp", "ai-agents", "copilot", "claude", "integration", "sota-2026"]
---

# MCP Gateway Integration Guide

## Overview

The **MCP Gateway** provides a centralized Model Context Protocol (MCP) server for all AI agents in the Fluxibri cluster. Instead of configuring multiple MCP servers individually, you configure **one URL** that provides access to all cluster capabilities.

**Benefits:**
- ✅ **Single Configuration:** One URL for all AI agents
- ✅ **Auto-Discovery:** Agents automatically discover available tools
- ✅ **High Availability:** 2 replicas with automatic failover
- ✅ **SOTA 2026:** Gateway pattern + multi-server orchestration
- ✅ **Zero Config:** No API keys, no authentication (internal cluster)

**Supported AI Agents:**
- GitHub Copilot (VSCode)
- Claude / Anthropic API (Cline extension)
- OpenAI Codex (Cursor)
- Continue.dev
- Any MCP-compatible client

---

## Quick Start

### Step 1: Deploy MCP Gateway

```bash
# Deploy to cluster
kubectl apply -k deploy/k3s/core/mcp-gateway/

# Check status
kubectl get pods -l app=mcp-gateway
kubectl get svc mcp-gateway
kubectl get ingress mcp-gateway

# View logs
kubectl logs -f -l app=mcp-gateway
```

### Step 2: Test Gateway

```bash
# Health check
curl http://mcp-gateway.default.svc.cluster.local:8200/health

# Expected: {"status":"healthy","service":"mcp-gateway","timestamp":1736035200}

# List available tools
curl http://mcp-gateway.default.svc.cluster.local:8200/tools | jq

# Get OpenAPI schema
curl http://mcp-gateway.default.svc.cluster.local:8200/openapi.json | jq
```

### Step 3: Configure Your AI Agent

**For external access (outside cluster):**
- Use: `https://mcp.fluxibri.lan`

**For internal access (inside cluster):**
- Use: `http://mcp-gateway.default.svc.cluster.local:8200`

**See agent-specific configurations below.**

---

## Configuration by AI Agent

### GitHub Copilot (VSCode)

**Location:** `~/.config/Code/User/settings.json` (Linux)
**Location:** `%APPDATA%\Code\User\settings.json` (Windows)

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri": {
          "url": "http://mcp-gateway.default.svc.cluster.local:8200",
          "description": "Fluxibri Cluster MCP Gateway"
        }
      }
    }
  }
}
```

**Usage in Copilot:**
```
@fluxibri what is the cluster status?
@fluxibri show me GPU availability
@fluxibri search the web for kubernetes best practices
@fluxibri deployment deploy a new nginx service
```

---

### Claude / Cline (Anthropic)

**Location:** `~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json`

```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "curl",
      "args": [
        "-X", "POST",
        "http://mcp-gateway.default.svc.cluster.local:8200/mcp",
        "-H", "Content-Type: application/json",
        "-d", "@-"
      ],
      "env": {
        "MCP_GATEWAY_URL": "http://mcp-gateway.default.svc.cluster.local:8200"
      },
      "disabled": false
    }
  }
}
```

**Alternative (Direct HTTP transport):**

```json
{
  "mcpServers": {
    "fluxibri": {
      "transport": {
        "type": "http",
        "url": "http://mcp-gateway.default.svc.cluster.local:8200"
      },
      "disabled": false
    }
  }
}
```

**Usage in Cline:**
- Cline automatically uses MCP tools when relevant
- Ask questions about cluster state, energy metrics, GPU allocation
- Request web searches or file operations
- Deploy services or check logs

---

### OpenAI Codex / Cursor

**Location:** `~/.cursor/config.json` or Cursor Settings

```json
{
  "mcp": {
    "gateway_url": "http://mcp-gateway.default.svc.cluster.local:8200",
    "auto_discover": true,
    "timeout": 30000
  }
}
```

**Or via Cursor Settings UI:**
1. Open Cursor Settings (Cmd+, or Ctrl+,)
2. Search for "MCP"
3. Add MCP Server:
   - **Name:** Fluxibri Gateway
   - **URL:** `http://mcp-gateway.default.svc.cluster.local:8200`
   - **Type:** HTTP
4. Save

---

### Continue.dev

**Location:** `~/.continue/config.json`

```json
{
  "mcpServers": [
    {
      "name": "fluxibri",
      "url": "http://mcp-gateway.default.svc.cluster.local:8200",
      "transport": "http"
    }
  ]
}
```

---

### Open WebUI

**Configuration via Admin Panel:**

1. Go to **Admin Settings** → **External Tools**
2. Click **"+ Add Server"**
3. Configure:
   - **Type:** `MCP (Streamable HTTP)`
   - **Name:** `Fluxibri Gateway`
   - **Server URL:** `http://mcp-gateway.default.svc.cluster.local:8200`
   - **Auth:** None
4. Click **Save**

**Usage:**
- Tools appear in Open WebUI's tool palette
- Use in prompts: "Search the web for...", "Check cluster status", etc.

---

## Available Tools

The MCP Gateway aggregates tools from multiple servers:

### Cluster Management
| Tool | Description | Example |
|------|-------------|---------|
| `cluster_status` | Get K3s cluster health | "Show me cluster status" |
| `energy_metrics` | Real-time power consumption | "What's our energy usage?" |
| `gpu_allocation` | GPU availability | "Which nodes have GPUs?" |
| `deploy_service` | Deploy new service | "Deploy nginx on port 80" |

### Web & Research
| Tool | Description | Example |
|------|-------------|---------|
| `web_search` | Privacy-respecting search | "Search for K8s RBAC docs" |
| `fetch` | Fetch web page content | "Fetch https://example.com" |
| `crawl_website` | Scrape entire website | "Crawl docs.k8s.io" |
| `scrape_page` | Single page scraping | "Scrape blog post at URL" |

### Data & Storage
| Tool | Description | Example |
|------|-------------|---------|
| `filesystem` | Read/write files | "Read /workspace/README.md" |
| `vector_search` | Semantic search | "Find similar documents" |

### AI & Inference
| Tool | Description | Example |
|------|-------------|---------|
| `list_models` | Available AI models | "What models are available?" |
| `inference` | Distributed inference | "Generate text with Llama 3.2" |

### Automation
| Tool | Description | Example |
|------|-------------|---------|
| `n8n_workflow` | Execute workflows | "Run backup workflow" |
| `time` | Time utilities | "What time is it in UTC?" |

---

## Testing

### Health Checks

```bash
# Gateway health
curl http://mcp-gateway.default.svc.cluster.local:8200/health

# Expected:
# {"status":"healthy","service":"mcp-gateway","timestamp":1736035200}

# Readiness
curl http://mcp-gateway.default.svc.cluster.local:8200/ready

# Expected:
# {"status":"ready","servers_healthy":10}
```

### Tool Discovery

```bash
# List all tools
curl http://mcp-gateway.default.svc.cluster.local:8200/tools | jq

# Get OpenAPI schema (for auto-discovery)
curl http://mcp-gateway.default.svc.cluster.local:8200/openapi.json | jq

# Test specific tool
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"params": {}}' \
  http://mcp-gateway.default.svc.cluster.local:8200/tools/cluster_status
```

### Metrics

```bash
# Prometheus metrics
curl http://mcp-gateway.default.svc.cluster.local:9606/metrics

# Example metrics:
# mcp_gateway_requests_total{tool="cluster_status"} 142
# mcp_gateway_request_duration_seconds{tool="web_search"} 1.234
# mcp_gateway_server_health{server="searxng"} 1
```

---

## Troubleshooting

### Gateway Not Responding

**Symptom:** `curl: (7) Failed to connect to mcp-gateway`

**Solutions:**

```bash
# Check pod status
kubectl get pods -l app=mcp-gateway

# If CrashLoopBackOff or Error:
kubectl logs -l app=mcp-gateway --tail=50

# Check events
kubectl get events --sort-by=.metadata.creationTimestamp | grep mcp-gateway

# Restart gateway
kubectl rollout restart deployment/mcp-gateway
```

---

### Tools Not Appearing in Agent

**Symptom:** Agent doesn't show MCP tools or gives "no tools available" error

**Solutions:**

1. **Verify Gateway Accessibility:**
   ```bash
   # From your machine
   curl http://mcp-gateway.default.svc.cluster.local:8200/health

   # If fails, check DNS resolution
   nslookup mcp-gateway.default.svc.cluster.local
   ```

2. **Check Agent Configuration:**
   - Verify JSON syntax in config file
   - Ensure correct URL (internal vs external)
   - Restart your editor/IDE

3. **Test Tool Discovery:**
   ```bash
   curl http://mcp-gateway.default.svc.cluster.local:8200/openapi.json | jq
   # Should return full OpenAPI 3.0 schema
   ```

4. **Check Agent Logs:**
   - **VSCode Copilot:** Help → Toggle Developer Tools → Console
   - **Cline:** Command Palette → "Cline: Show Debug Logs"
   - **Cursor:** Help → Toggle Developer Tools → Console

---

### Specific Tool Fails

**Symptom:** One tool (e.g., `web_search`) fails while others work

**Solutions:**

```bash
# Check backend server health
kubectl get pods -l app=searxng  # For web_search
kubectl get pods -l app=firecrawl  # For crawl_website

# Check gateway logs for backend errors
kubectl logs -l app=mcp-gateway | grep ERROR

# Test backend directly
kubectl port-forward svc/searxng 8080:8080
curl http://localhost:8080/search?q=test&format=json

# Check server configuration
kubectl get configmap mcp-gateway-config -o yaml | grep -A 20 searxng
```

---

### Rate Limiting

**Symptom:** `429 Too Many Requests` errors

**Solutions:**

1. **Check Current Rate Limits:**
   ```bash
   kubectl get configmap mcp-gateway-config -o jsonpath='{.data.config\.json}' | jq .rate_limits
   ```

2. **Adjust Limits (if needed):**
   ```bash
   # Edit config
   kubectl edit configmap mcp-gateway-config

   # Example: increase inference limit
   # "inference": {
   #   "requests_per_minute": 50,  # was 20
   #   "requests_per_hour": 500     # was 200
   # }

   # Restart gateway
   kubectl rollout restart deployment/mcp-gateway
   ```

3. **Monitor Usage:**
   ```bash
   # View rate limit metrics
   curl http://mcp-gateway.default.svc.cluster.local:9606/metrics | grep rate_limit
   ```

---

## Architecture

### Gateway Pattern (SOTA 2026)

```
┌─────────────────────────────────────────────────────────┐
│                   AI Agents (Clients)                   │
│  Copilot | Claude | Codex | Cursor | Continue | OpenWebUI│
└─────────────────────────────────────────────────────────┘
                            │
                            │ Single URL
                            ▼
                ┌───────────────────────┐
                │    MCP Gateway        │
                │  (2 replicas, HA)     │
                │  - Auto-discovery     │
                │  - Load balancing     │
                │  - Rate limiting      │
                │  - Caching            │
                └───────────────────────┘
                            │
          ┌─────────────────┼─────────────────┐
          │                 │                 │
          ▼                 ▼                 ▼
    ┌──────────┐      ┌──────────┐      ┌──────────┐
    │ Fluxibri │      │   Web    │      │  Storage │
    │  Core    │      │ Research │      │  & Data  │
    └──────────┘      └──────────┘      └──────────┘
    - Cluster        - SearxNG         - Filesystem
    - Energy         - Firecrawl       - LanceDB
    - GPU Mgmt       - Fetch           - n8n
                                        - Time
```

### Multi-Server Orchestration

The gateway orchestrates 10+ backend MCP servers:

1. **Fluxibri Core** (custom) - Cluster tools
2. **Fetch** (official) - Web fetching
3. **Filesystem** (official) - File access
4. **SearxNG** (custom) - Privacy search
5. **Firecrawl** (custom) - Web crawling
6. **n8n** (custom) - Workflows
7. **Open WebUI** (custom) - Functions
8. **llama-box** (custom) - Inference
9. **LanceDB** (custom) - Vector DB
10. **Time** (official) - Time utils

**Features:**
- **Priority-based selection** - Higher priority servers queried first
- **Fallback** - If primary fails, try secondary
- **Health checks** - Unhealthy servers skipped
- **Caching** - Expensive operations cached (Redis)
- **Rate limiting** - Per-tool category limits

---

## Security

### Internal Cluster Access (Default)

- **Authentication:** None (trusted network)
- **Transport:** HTTP
- **URL:** `http://mcp-gateway.default.svc.cluster.local:8200`
- **Network:** ClusterIP (not exposed externally)

### External Access (Optional)

- **Authentication:** JWT tokens (optional)
- **Transport:** HTTPS
- **URL:** `https://mcp.fluxibri.lan`
- **Ingress:** Traefik with TLS

**To enable external access:**

```bash
# Edit ingress to enable auth
kubectl edit ingress mcp-gateway

# Add annotation:
# traefik.ingress.kubernetes.io/router.middlewares: default-auth@kubernetescrd
```

### Pod Security

```yaml
securityContext:
  allowPrivilegeEscalation: false
  runAsNonRoot: true
  runAsUser: 1000
  runAsGroup: 1000
  readOnlyRootFilesystem: true
  capabilities:
    drop: [ALL]
```

---

## Performance

### Historical benchmark example (former 7-node topology)

These figures are retained as a dated comparison shape, not as current capacity or topology. Re-measure against the node set in `deploy/k3s/CLUSTER_STATE.md` before making an operational decision.

| Operation | Latency | Throughput |
|-----------|---------|------------|
| Health check | 5ms | 10,000 req/s |
| Tool discovery | 50ms | 1,000 req/s |
| Cluster status | 200ms | 100 req/s |
| Web search | 1-3s | 20 req/s |
| Inference | 2-10s | 10 req/s |

### Optimization Tips

1. **Enable Caching:**
   ```bash
   # Check Redis status
   kubectl get svc redis

   # Gateway auto-uses Redis if available
   ```

2. **Increase Replicas (if needed):**
   ```bash
   kubectl scale deployment/mcp-gateway --replicas=3
   ```

3. **Monitor Metrics:**
   ```bash
   kubectl port-forward svc/prometheus 9090:9090
   # Open http://localhost:9090
   # Query: rate(mcp_gateway_requests_total[1m])
   ```

---

## Configuration Reference

See `deploy/k3s/core/mcp-gateway/configmap.yaml` for full configuration.

**Key Settings:**

```json
{
  "gateway": {
    "mode": "orchestrator",  // Gateway pattern
    "auto_discovery": true,  // Agents auto-discover tools
    "rate_limiting": true,   // Per-tool limits
    "caching": true          // Redis caching
  },

  "servers": {
    "fluxibri-core": {
      "enabled": true,
      "priority": 1  // Higher = queried first
    }
  },

  "rate_limits": {
    "default": {
      "requests_per_minute": 100
    }
  }
}
```

---

## Further Reading

- [MCP Specification](https://modelcontextprotocol.io/)
- [Fluxibri Architecture](../../4_explanation/architecture/)
- [Fluxibri agent and MCP policy](../../../AGENTS.md#qwen-and-tool-calling-scope)

---

## Support

**Issues?** Check:
1. Gateway logs: `kubectl logs -l app=mcp-gateway`
2. Gateway health: `curl http://mcp-gateway.default.svc.cluster.local:8200/health`
3. Troubleshooting section above

**Still stuck?** Open an issue with:
- Agent type (Copilot, Claude, etc.)
- Configuration file content
- Gateway logs
- Error messages
