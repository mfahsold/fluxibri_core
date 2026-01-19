---
title: "MCP Servers Guide"
summary: "Complete guide for Fluxibri MCP (Model Context Protocol) servers"
updated: 2026-01-19
---

# MCP Servers Guide

**Status: PRODUCTION** - 5 MCP servers operational on 7-node cluster.

---

## Overview

Fluxibri deploys **5 Model Context Protocol (MCP) servers** as Kubernetes microservices:

| Server | Tools | Purpose | Runtime |
|--------|-------|---------|---------|
| **mcp-filesystem** | 14 file ops | Read/write/search files | Node.js |
| **mcp-fetch** | 4 HTTP ops | Fetch web content | Python |
| **mcp-git** | 6 git ops | Git operations | Python |
| **mcp-searxng** | 2 search ops | Privacy-preserving web search | Python |
| **mcp-sqlite** | 5 DB ops | SQLite database operations | Node.js |

**Architecture:** All servers use **stdio transport** (JSON-RPC over stdin/stdout) via `kubectl exec`. This is the SOTA approach for MCP in 2026 - no HTTP gateway needed.

---

## Quick Start

### 1. Verify MCP Servers Running

```bash
# Check all MCP pods
kubectl get pods -l fluxibri.ai/component=mcp

# Expected output:
# NAME                              READY   STATUS    RESTARTS   AGE
# mcp-filesystem-xxx-yyy            1/1     Running   0          ...
# mcp-fetch-xxx-yyy                 1/1     Running   0          ...
# mcp-git-xxx-yyy                   1/1     Running   0          ...
# mcp-searxng-xxx-yyy               1/1     Running   0          ...
# mcp-sqlite-xxx-yyy                1/1     Running   0          ...
```

### 2. Test MCP Server

```bash
# List filesystem tools
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace | jq

# List fetch tools
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-fetch -- python -m mcp_server_fetch | jq

# List git tools
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-git -- python -m mcp_server_git | jq
```

### 3. Configure Your AI Tool

Copy the example configurations:

```bash
# Cline (Claude) - VSCode
cp examples/cline_mcp_settings.json \
  ~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json

# Cursor
cp examples/cursor-mcp-config.json ~/.cursor/mcp.json

# Reload your editor
```

---

## AI Tool Configuration

### Cline (Claude) - VSCode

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
    },
    "fluxibri-searxng": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-searxng", "--", "python3", "/app/mcp-searxng-server.py"]
    }
  }
}
```

### GitHub Copilot - VSCode

**File:** `~/.config/Code/User/settings.json`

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

### Cursor

**File:** `~/.cursor/mcp.json` or Cursor Settings UI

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

---

## Deployment

### Deploy MCP Stack

```bash
# Deploy all MCP servers
make mcp-deploy

# Or with kubectl
kubectl apply -k deploy/k3s/core/mcp-servers/

# Check status
kubectl get pods -l fluxibri.ai/component=mcp
```

### Build MCP Images

```bash
# Build all MCP server images (multi-arch: amd64 + arm64)
make build-mcp-all

# Build individual servers
make build-mcp-filesystem
make build-mcp-fetch
make build-mcp-git
```

### Scale Replicas

```bash
kubectl scale deployment mcp-fetch --replicas=5
kubectl scale deployment mcp-filesystem --replicas=2
```

---

## Available Tools

### mcp-filesystem (14 tools)

| Tool | Description |
|------|-------------|
| `read_file` | Read file contents |
| `write_file` | Write content to file |
| `create_directory` | Create new directory |
| `list_directory` | List directory contents |
| `move_file` | Move/rename files |
| `search_files` | Search for files by pattern |
| `get_file_info` | Get file metadata |
| `read_multiple_files` | Read multiple files |
| `list_allowed_directories` | List allowed directories |

### mcp-fetch (4 tools)

| Tool | Description |
|------|-------------|
| `fetch` | Fetch URL content |
| `fetch_html` | Fetch and parse HTML |
| `fetch_json` | Fetch JSON data |
| `fetch_text` | Fetch plain text |

### mcp-git (6 tools)

| Tool | Description |
|------|-------------|
| `git_status` | Show working tree status |
| `git_diff` | Show changes |
| `git_log` | Show commit log |
| `git_commit` | Create commit |
| `git_branch` | List/create branches |
| `git_clone` | Clone repository |

### mcp-searxng (2 tools)

| Tool | Description |
|------|-------------|
| `web_search` | Search the web via SearXNG |
| `search_health` | Check search engine health |

---

## Troubleshooting

### "kubectl command not found"

Ensure kubectl is installed and in PATH:
```bash
which kubectl
# Install if missing
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install kubectl /usr/local/bin/
```

### "Error: dial tcp: connection refused"

Update kubeconfig with cluster access:
```bash
# Copy kubeconfig from control plane
scp user@<CONTROL_PLANE>:/etc/rancher/k3s/k3s.yaml ~/.kube/config
# Update server address
sed -i 's/127.0.0.1/<CONTROL_PLANE_IP>/' ~/.kube/config
```

### "Pod not found" or "ImagePullBackOff"

Check pod status and logs:
```bash
kubectl get pods -l fluxibri.ai/component=mcp
kubectl describe pod <pod-name>
kubectl logs <pod-name>
```

### MCP Server Not Responding

1. **Check pod is running:**
   ```bash
   kubectl get pods -l app=mcp-filesystem
   ```

2. **Check logs:**
   ```bash
   kubectl logs -f deployment/mcp-filesystem
   ```

3. **Restart deployment:**
   ```bash
   kubectl rollout restart deployment/mcp-filesystem
   ```

### "stdin keepalive" Error in Manual Test

This is normal when testing manually with `echo | kubectl exec`. MCP servers expect persistent stdin connections. In real AI tools (Copilot, Cline, Cursor), this works correctly as they keep stdin open.

---

## Architecture

```
AI Agents (VSCode/Cline/Cursor)
        |
        | kubectl exec -i deployment/mcp-* -- <command>
        v
+------------------------------------------+
|         Fluxibri K3s Cluster             |
|                                          |
|  +------------+  +------------+          |
|  | mcp-       |  | mcp-       |          |
|  | filesystem |  | fetch      |          |
|  | (Node.js)  |  | (Python)   |          |
|  +------------+  +------------+          |
|                                          |
|  +------------+  +------------+          |
|  | mcp-       |  | mcp-       |          |
|  | git        |  | searxng    |          |
|  | (Python)   |  | (Python)   |          |
|  +------------+  +------------+          |
+------------------------------------------+
```

**Why stdio (not HTTP)?**
- MCP Protocol is JSON-RPC over stdio
- Official Anthropic servers expect stdin/stdout
- No HTTP translation layer needed
- Simple, fast, reliable

---

## Maintenance

### View Logs

```bash
# Single server
kubectl logs -f deployment/mcp-filesystem

# All MCP servers
kubectl logs -f -l fluxibri.ai/component=mcp --max-log-requests=10
```

### Restart Servers

```bash
kubectl rollout restart deployment/mcp-filesystem
kubectl rollout restart deployment/mcp-fetch
kubectl rollout restart deployment/mcp-git
```

### Rebuild and Redeploy

```bash
# Rebuild images
make build-mcp-all

# Redeploy
make mcp-deploy
```

---

## Related Documentation

- [Deployment Files](../../../deploy/k3s/core/mcp-servers/README.md)
- [MCP Search Integration](../setup/MCP_Search_Integration.md)
- [Cluster State](../../../deploy/k3s/CLUSTER_STATE.md)
- [MCP Specification](https://spec.modelcontextprotocol.io/)

---

*Last updated: 2026-01-19*
