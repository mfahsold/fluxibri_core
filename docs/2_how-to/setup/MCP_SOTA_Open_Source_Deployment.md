---
title: "MCP SOTA Open Source Deployment Guide"
summary: "Official Anthropic MCP servers on K3s with stdio transport (2026 best practices)"
updated: 2026-01-06
---

# MCP SOTA Open Source Deployment Guide

**State of the Art:** Official Anthropic MCP servers (filesystem, fetch, git, sqlite, puppeteer) deployed as Kubernetes microservices with direct stdio communication.

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────┐
│                     AI Agent (VSCode/Cline/Cursor)          │
│                                                             │
│  MCP Client Configuration:                                  │
│  - Connection: kubectl exec -i (stdin/stdout)              │
│  - Transport: stdio (JSON-RPC over pipes)                  │
│  - Protocol: MCP v1.x                                      │
└─────────────────┬───────────────────────────────────────────┘
                  │
                  │ kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace
                  ↓
┌─────────────────────────────────────────────────────────────┐
│             Fluxibri K3s Cluster (7 nodes)                  │
│                                                             │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐      │
│  │ mcp-         │  │ mcp-         │  │ mcp-         │      │
│  │ filesystem   │  │ fetch        │  │ git          │      │
│  │ (2 replicas) │  │ (3 replicas) │  │ (2 replicas) │      │
│  │              │  │              │  │              │      │
│  │ Node.js 22   │  │ Python 3.11  │  │ Python 3.11  │      │
│  │ stdio        │  │ stdio        │  │ stdio        │      │
│  └──────────────┘  └──────────────┘  └──────────────┘      │
│                                                             │
│  ┌──────────────┐  ┌──────────────┐                        │
│  │ mcp-sqlite   │  │ mcp-         │                        │
│  │ (1 replica)  │  │ puppeteer    │                        │
│  │              │  │ (1 replica)  │                        │
│  │ Node.js 22   │  │ Node.js 22   │                        │
│  │ stdio        │  │ stdio        │                        │
│  └──────────────┘  └──────────────┘                        │
│                                                             │
│  ┌────────────────────────────────────┐                    │
│  │ mcp-router (2 replicas)            │                    │
│  │ - Lightweight HTTP health check    │                    │
│  │ - Lists available backends         │                    │
│  │ - No stdio proxying (direct exec)  │                    │
│  └────────────────────────────────────┘                    │
└─────────────────────────────────────────────────────────────┘
```

### Why stdio instead of HTTP?

**MCP Protocol Design:**
- MCP (Model Context Protocol) is a **JSON-RPC over stdio** protocol
- Official Anthropic servers expect **stdin/stdout** connections
- HTTP wrappers add complexity, latency, and potential bugs

**SOTA 2026 Approach:**
- ✅ Direct `kubectl exec` from AI agents to pods
- ✅ Native stdio transport (no HTTP translation layer)
- ✅ Kubernetes-native (use existing kubectl, no custom gateway)
- ✅ Simple, fast, reliable

## AI Agent Configuration

### GitHub Copilot (VSCode)

**File:** `.vscode/settings.json` or User Settings

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-filesystem": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
          "description": "Fluxibri filesystem access"
        },
        "fluxibri-fetch": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-fetch", "--", "python", "-m", "mcp_server_fetch"],
          "description": "Fluxibri web fetch"
        },
        "fluxibri-git": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-git", "--", "python", "-m", "mcp_server_git"],
          "description": "Fluxibri git operations"
        }
      }
    }
  }
}
```

### Cline (VSCode Extension)

**File:** `~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json`

```json
{
  "mcpServers": {
    "fluxibri-filesystem": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"]
    },
    "fluxibri-fetch": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-fetch", "--", "python", "-m", "mcp_server_fetch"]
    },
    "fluxibri-git": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-git", "--", "python", "-m", "mcp_server_git"]
    }
  }
}
```

### Cursor / Continue.dev

```json
{
  "mcp": {
    "servers": {
      "fluxibri-filesystem": {
        "command": "kubectl",
        "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"]
      }
    }
  }
}
```

## Testing

```bash
# Manual test
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace

# Smoke tests
make -C deploy/k3s mcp-test
```

## Deployment

```bash
# Build images
make -C deploy/k3s mcp-build

# Deploy
make -C deploy/k3s mcp-deploy

# Check health
make -C deploy/k3s mcp-health
```

## Troubleshooting

See full guide: `/home/codeai/fluxibri_core/docs/7_archive/MCP_SOTA_Open_Source_Deployment_2026-01-05.md`

---

**Last Updated:** 2026-01-06  
**MCP Servers Version:** v0.6.3 (Official Anthropic)
