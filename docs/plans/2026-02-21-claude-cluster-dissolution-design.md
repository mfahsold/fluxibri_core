---
title: "Claude Cluster Dissolution — Native Claude Code Integration"
summary: "Dissolve claude-pro/claude-cluster split; replace Nginx proxy + Home Isolation with native ANTHROPIC_BASE_URL alias pattern"
updated: 2026-02-21
status: approved
---

# Claude Cluster Dissolution — Native Integration Design

## Context & Motivation

The existing `claude-cluster` setup solves a problem that no longer exists. It was built around two workarounds:

1. **Model ID Hijacking** — Nginx `sub_filter` rewrites Anthropic model IDs in HTTP responses because older Claude Code versions required valid Anthropic model IDs.
2. **Home Isolation** — A separate `~/.claude-cluster/` directory per node to avoid auth conflicts between Claude Pro and the local backend.

Modern Claude Code (2025+) natively supports:
- Arbitrary `ANTHROPIC_BASE_URL` values (any OpenAI-compatible endpoint)
- Arbitrary model IDs (no validation against Anthropic's catalog)
- `ANTHROPIC_API_KEY` bypass (`sk-no-key-required`)

The entire proxy layer is therefore obsolete.

## Architecture: Before vs. After

### Before

```
claude-cluster (alias)
  └── claude-cluster.sh (100-line wrapper)
        ├── creates ~/.claude-cluster/ (Home Isolation)
        ├── kubectl get configmap (MCP sync)
        ├── ANTHROPIC_BASE_URL=http://claude.fluxibri.lan
        └── env HOME=~/.claude-cluster claude

claude.fluxibri.lan (Ingress)
  └── claude-router (Nginx Deployment)
        ├── sub_filter: model ID hijacking
        └── proxy_pass → litellm.llama-box-system:4000

# Result: 4 moving parts, SSH sync on 8 nodes, /etc/hosts entries
```

### After

```
claude          → Anthropic API (Claude Max, unchanged)
claude-local    → ANTHROPIC_BASE_URL=http://litellm... claude

# Result: 1 env variable, 1 alias, no proxy, no home isolation
```

## Design Decisions

### 1. Default remains Claude Max

`claude` continues to use `api.anthropic.com`. No changes to the primary workflow. The local cluster is the *fallback*, not the default.

### 2. New alias: `claude-local`

```bash
alias claude-local='ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000 ANTHROPIC_API_KEY=sk-no-key-required claude'
```

For nodes without direct cluster DNS (workstations), use the NodePort/Ingress URL:
```bash
alias claude-local='ANTHROPIC_BASE_URL=http://192.168.1.37:30400 ANTHROPIC_API_KEY=sk-no-key-required claude'
```

The alias is defined once per node in `~/.bashrc`. No wrapper script, no home isolation.

### 3. MCP config moves to ~/.claude/settings.json

The MCP configuration (fetch, git, searxng, memory) moves from the cluster-pulled ConfigMap into `~/.claude/settings.json`. The harmonize script will sync this file directly.

```json
{
  "mcpServers": {
    "fluxibri-memory": {
      "type": "sse",
      "url": "http://mcp-memory.default.svc.cluster.local/sse"
    },
    "fluxibri-fetch": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-fetch", "-n", "default", "--", "python", "-m", "mcp_server_fetch"]
    },
    "fluxibri-git": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-git", "-n", "default", "--", "python", "-m", "mcp_server_git"]
    },
    "fluxibri-searxng": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-searxng", "-n", "search", "--", "/app/fluxibri", "mcp", "server", "searxng"]
    }
  }
}
```

### 4. Simplified harmonize script

`scripts/ops/cluster-harmonize.sh` is replaced by `scripts/ops/harmonize-claude.sh` which does only two things per node:
- Writes `~/.claude/settings.json` (MCP config)
- Adds the `claude-local` alias to `~/.bashrc` if not present

No home isolation setup, no /etc/hosts manipulation, no `.claude.json` overwriting.

### 5. K8s cleanup

Remove from cluster:
- `deploy/k3s/apps/claude-router/` (Deployment, Service, Ingress, ConfigMap)
- `deploy/k3s/apps/claude-cluster-mcp-config-optimized.yaml`
- `fluxibri-apps` namespace (if no other apps remain there)

### 6. Node cleanup

On each of the 8 nodes (via harmonize script or manual):
- Remove `~/bin/claude-cluster`
- Remove `~/.claude-cluster/` directory
- Remove `/etc/hosts` entry for `claude.fluxibri.lan`
- Remove `alias claude-cluster` from `~/.bashrc`

## Files Affected

| Action | File/Resource |
|--------|--------------|
| **Delete** | `deploy/k3s/apps/claude-router/` |
| **Delete** | `deploy/k3s/apps/claude-cluster-mcp-config-optimized.yaml` |
| **Delete** | `scripts/ops/claude-cluster.sh` |
| **Replace** | `scripts/ops/cluster-harmonize.sh` → `scripts/ops/harmonize-claude.sh` |
| **Update** | `deploy/k3s/apps/kustomization.yaml` (remove claude-router ref) |
| **Update** | `CLAUDE.md` (remove claude-cluster tier mapping, update to native) |
| **Update** | `AGENTS.md` (remove claude-cluster architecture section) |
| **Update** | `docs/3_reference/Service_Endpoints.md` (remove fluxibri-apps/claude-router) |
| **Archive** | `docs/2_how-to/dev/Claude_Cluster_Guide.md` → `docs/7_archive/` |
| **Create** | `scripts/ops/harmonize-claude.sh` |
| **Update** | `CHANGELOG.md` |

## Out of Scope

- LiteLLM configuration — unchanged, remains the inference backend
- llama-box deployments — unchanged
- MCP server pods — unchanged
- `fluxibri-apps` namespace other apps — keep if any remain

## Validation

After implementation:
```bash
# On control plane node
claude-local --version            # Should print Claude Code version
# (model eco = LiteLLM → llama-box-eco)

# Verify default is untouched
claude --version                  # Still hits api.anthropic.com

# Verify no claude-router pods
kubectl get pods -n fluxibri-apps # Should be empty or namespace gone
```
