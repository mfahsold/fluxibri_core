---
title: "VS Code MCP Integration Guide"
summary: "Connect GitHub Copilot, Claude/Cline, and Cursor to Fluxibri MCP servers"
updated: 2026-01-06
---

# VS Code MCP Integration Guide

Complete guide to integrate Fluxibri MCP servers with AI agents in VS Code.

## ✅ Available MCP Servers (5 Running)

| Server | Status | Tools | Description |
|--------|--------|-------|-------------|
| **mcp-filesystem** | ✅ 2/2 | 14 | File operations (read, write, edit, list, search) |
| **mcp-fetch** | ✅ 3/3 | 4 | HTTP requests, web content fetching |
| **mcp-git** | ✅ 2/2 | 6 | Git clone, status, log, commit operations |
| **mcp-sqlite** | ✅ 1/1 | 5 | SQLite queries, schema inspection, backups |
| **mcp-router** | ✅ 2/2 | - | Stdio proxy (internal use) |

## 🚀 Quick Start

### Prerequisites

```bash
# 1. Verify kubectl access
kubectl get deployments | grep mcp

# 2. Test MCP server connectivity
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace

# Expected: JSON response with 14 tools listed
```

### GitHub Copilot Configuration

**Location:** VS Code User Settings (`settings.json`)

```bash
# Open VS Code settings
code ~/.config/Code/User/settings.json

# OR use Command Palette: "Preferences: Open User Settings (JSON)"
```

**Add this configuration:**

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-filesystem": {
          "command": "kubectl",
          "args": [
            "exec",
            "-i",
            "deployment/mcp-filesystem",
            "--",
            "node",
            "dist/index.js",
            "/workspace"
          ],
          "description": "Fluxibri Filesystem - Read/write/edit files",
          "disabled": false
        },
        "fluxibri-fetch": {
          "command": "kubectl",
          "args": [
            "exec",
            "-i",
            "deployment/mcp-fetch",
            "--",
            "python",
            "-m",
            "mcp_server_fetch"
          ],
          "description": "Fluxibri Fetch - HTTP and web content",
          "disabled": false
        },
        "fluxibri-git": {
          "command": "kubectl",
          "args": [
            "exec",
            "-i",
            "deployment/mcp-git",
            "--",
            "python",
            "-m",
            "mcp_server_git"
          ],
          "description": "Fluxibri Git - Repository operations",
          "disabled": false
        }
      }
    }
  }
}
```

**Or copy from examples:**

```bash
cp examples/vscode-copilot-mcp-config.json ~/.config/Code/User/settings.json
# Edit to merge with existing settings
```

### Claude / Cline Extension

**Location:** `~/.cline/cline_mcp_settings.json`

```bash
# Copy configuration
cp examples/cline_mcp_settings.json ~/.cline/cline_mcp_settings.json

# Restart VS Code to apply
```

**Manual configuration:**

```json
{
  "mcpServers": {
    "fluxibri-filesystem": {
      "command": "kubectl",
      "args": [
        "exec",
        "-i",
        "deployment/mcp-filesystem",
        "--",
        "node",
        "dist/index.js",
        "/workspace"
      ]
    },
    "fluxibri-fetch": {
      "command": "kubectl",
      "args": [
        "exec",
        "-i",
        "deployment/mcp-fetch",
        "--",
        "python",
        "-m",
        "mcp_server_fetch"
      ]
    },
    "fluxibri-git": {
      "command": "kubectl",
      "args": [
        "exec",
        "-i",
        "deployment/mcp-git",
        "--",
        "python",
        "-m",
        "mcp_server_git"
      ]
    }
  }
}
```

### Cursor / OpenAI Codex

**Location:** Cursor Settings (`~/.cursor/mcp.json` or via Cursor UI)

```bash
# Copy configuration
cp examples/cursor-mcp-config.json ~/.cursor/mcp.json
```

**Configuration:**

```json
{
  "mcp": {
    "servers": {
      "fluxibri-filesystem": {
        "command": "kubectl",
        "args": [
          "exec",
          "-i",
          "deployment/mcp-filesystem",
          "--",
          "node",
          "dist/index.js",
          "/workspace"
        ]
      },
      "fluxibri-fetch": {
        "command": "kubectl",
        "args": [
          "exec",
          "-i",
          "deployment/mcp-fetch",
          "--",
          "python",
          "-m",
          "mcp_server_fetch"
        ]
      },
      "fluxibri-git": {
        "command": "kubectl",
        "args": [
          "exec",
          "-i",
          "deployment/mcp-git",
          "--",
          "python",
          "-m",
          "mcp_server_git"
        ]
      }
    }
  }
}
```

## 🧪 Testing

### Test Filesystem Server

```bash
# List tools
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace | \
  jq '.result.tools[] | .name'

# Expected output:
# "read_file"
# "read_text_file"
# "read_media_file"
# "read_multiple_files"
# "write_file"
# "edit_file"
# "create_directory"
# "list_directory"
# "list_directory_with_sizes"
# "directory_tree"
# "move_file"
# "search_files"
# "get_file_info"
# "list_allowed_directories"
```

### Test Fetch Server

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-fetch -- python -m mcp_server_fetch | \
  jq '.result.tools[] | .name'

# Expected: fetch, fetch/post, fetch/head
```

### Test Git Server

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-git -- python -m mcp_server_git | \
  jq '.result.tools[] | .name'

# Expected: git/clone, git/status, git/log, git/commit, etc.
```

## 📋 Usage Examples

### Ask AI Agent to Use MCP Tools

**Example prompts:**

```
"List all YAML files in the deploy/k3s directory using the filesystem MCP server"

"Read the contents of AGENTS.md using the MCP filesystem tool"

"Fetch the latest releases from https://github.com/kubernetes/kubernetes using MCP fetch"

"Clone the MCP servers repository and show its structure"

"Query the SQLite database to show all tables"
```

### VS Code Chat Integration

1. Open VS Code Chat (`Ctrl+Alt+I` or `Cmd+Shift+I`)
2. Start conversation with Copilot
3. Ask to use MCP tools explicitly or let Copilot choose automatically
4. Copilot will execute MCP commands via kubectl and return results

## 🔧 Troubleshooting

### "Error: no matching resources found"

```bash
# Check deployments are running
kubectl get deployments | grep mcp

# Expected: 5 deployments with X/X ready (mcp-fetch, mcp-filesystem, mcp-git, mcp-router, mcp-sqlite)
```

### "kubectl: command not found"

```bash
# Ensure kubectl is in PATH
which kubectl

# If missing, install kubectl or use full path in MCP config
```

### "Connection refused" or "timeout"

```bash
# Verify pod is Running
kubectl get pods -l app=mcp-filesystem

# Check logs
kubectl logs deployment/mcp-filesystem

# Restart deployment if needed
kubectl rollout restart deployment/mcp-filesystem
```

### "JSONRPC parse error"

Check that you're using the correct module path:
- **Node.js servers:** `node dist/index.js /workspace`
- **Python servers:** `python -m mcp_server_<name>`

### VS Code Not Detecting MCP Servers

```bash
# Reload VS Code window
# Command Palette > "Developer: Reload Window"

# Or restart VS Code completely
```

## 🎯 Advanced Configuration

### Custom Workspace Paths

Edit filesystem server args to change accessible directory:

```json
{
  "args": [
    "exec",
    "-i",
    "deployment/mcp-filesystem",
    "--",
    "node",
    "dist/index.js",
    "/custom/path"  // ← Change this
  ]
}
```

### SQLite Database Path

Specify custom database location:

```json
{
  "args": [
    "exec",
    "-i",
    "deployment/mcp-sqlite",
    "--",
    "python",
    "-m",
    "mcp_server_sqlite",
    "--db-path",
    "/data/custom.db"  // ← Custom DB
  ]
}
```

### Enable/Disable Servers

Set `"disabled": true` to temporarily disable a server:

```json
{
  "fluxibri-filesystem": {
    "command": "kubectl",
    "args": [...],
    "disabled": true  // ← Disabled
  }
}
```

## 📚 MCP Tool Reference

### Filesystem (14 tools)

- `read_file` / `read_text_file` - Read file contents
- `read_media_file` - Read images/audio as base64
- `read_multiple_files` - Batch read files
- `write_file` - Create/overwrite file
- `edit_file` - Line-based edits with diff
- `create_directory` - Create directories
- `list_directory` - List directory contents
- `list_directory_with_sizes` - List with file sizes
- `directory_tree` - Recursive tree view (JSON)
- `move_file` - Move/rename files
- `search_files` - Glob pattern search
- `get_file_info` - File metadata (size, mtime, permissions)
- `list_allowed_directories` - Show accessible paths

### Fetch (4 tools)

- `fetch` - HTTP GET request
- `fetch/post` - HTTP POST request
- `fetch/head` - HTTP HEAD request
- `fetch/options` - HTTP OPTIONS request

### Git (6 tools)

- `git/clone` - Clone repository
- `git/status` - Show working tree status
- `git/log` - Show commit logs
- `git/commit` - Create commit
- `git/push` - Push to remote
- `git/pull` - Pull from remote

### SQLite (5 tools)

- `sqlite/query` - Execute SQL query
- `sqlite/schema` - Show database schema
- `sqlite/backup` - Backup database
- `sqlite/restore` - Restore from backup
- `sqlite/analyze` - Analyze query performance

## 🔐 Security Notes

- MCP servers run with non-root user (UID 1000)
- Filesystem access restricted to configured paths
- No network access from filesystem server (security by design)
- All communication via stdio (no HTTP ports exposed)
- Kubernetes RBAC controls pod access

## 📊 Monitoring

```bash
# Check MCP server health
kubectl get pods -l 'app in (mcp-fetch,mcp-filesystem,mcp-git,mcp-sqlite,mcp-router)'

# View logs
kubectl logs -f deployment/mcp-filesystem

# Resource usage
kubectl top pods | grep mcp
```

## 🔄 Maintenance

### Update MCP Servers

```bash
# Rebuild images
cd deploy/k3s/core/mcp-servers
bash build-all-mcp-servers.sh

# Restart deployments
kubectl rollout restart deployment/mcp-filesystem
kubectl rollout restart deployment/mcp-fetch
kubectl rollout restart deployment/mcp-git
```

### Scale Replicas

```bash
# Scale up for more capacity
kubectl scale deployment mcp-fetch --replicas=5

# Scale down to save resources
kubectl scale deployment mcp-filesystem --replicas=1
```

## 📖 Additional Resources

- **Official Anthropic MCP Docs:** https://github.com/modelcontextprotocol/servers
- **Fluxibri MCP Deployment:** `deploy/k3s/core/mcp-servers/`
- **Build Scripts:** `deploy/k3s/core/mcp-servers/build-all-mcp-servers.sh`
- **Smoke Tests:** `deploy/k3s/core/mcp-servers/smoke-tests.sh`

## 🐛 Known Issues

1. **mcp-puppeteer:** Disabled due to stdio keepalive issue (exits immediately)
2. **mcp-gateway:** Legacy component, scaled to 0 replicas (not needed with stdio transport)

## 🎉 Success Verification

After configuration, test in VS Code:

1. Open VS Code Chat
2. Ask: "List the contents of the current directory using MCP filesystem"
3. Copilot should execute: `kubectl exec ... mcp-filesystem ... list_directory ...`
4. You'll see directory listing from the cluster

**You're now connected to Fluxibri MCP servers! 🚀**
