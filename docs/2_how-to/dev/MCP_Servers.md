---
title: "MCP Servers Guide"
summary: "Setup guide for Fluxibri MCP (Model Context Protocol) client-side integration"
updated: 2026-01-26
---

# MCP Servers Guide

**Canonical Definition:** For the server-side architecture and tool lists, see [AGENTS.md](../../../AGENTS.md).

This guide focuses on **configuring your developer environment** to use the cluster's MCP servers.

---

## Prerequisites

* `kubectl` installed and configured (see [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md)).
* Ability to run `kubectl exec` into the cluster namespaces.

---

## Configuration Examples (Client-Side)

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
      "args": ["exec", "-i", "deployment/mcp-searxng", "--", "/app/fluxibri", "mcp", "server", "searxng"]
    }
  }
}
```

### GitHub Copilot (VSCode)

Add the following to your `settings.json`:

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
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
  }
}
```

---

## Testing Connectivity

Run this command to verify that your local machine can talk to the remote MCP server:

```bash
# Test filesystem server
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace | jq
```

If you get a JSON response with tools, your configuration is correct.

---

## Troubleshooting

1. **Context Errors:** Ensure your current `kubectl` context is pointing to the Fluxibri cluster (`kubectl config current-context`).
2. **Path Issues:** In `mcp-filesystem`, the path `/workspace` is the root inside the container. Do not change it unless you know what you're doing.
3. **Timeouts:** If the cluster is high-latency, some AI agents might timeout while waiting for `kubectl exec` to establish. Increase timeout settings in your editor if available.
