---
title: "GitHub Copilot Instructions"
summary: "Quick reference for configuring GitHub Copilot with Fluxibri MCP servers and recommended VSCode settings."
updated: 2026-01-09
---

## GitHub Copilot — Fluxibri integration

This file is a concise, root-level copy of our Copilot configuration guidance to improve discoverability for newcomers and operators. It follows DRY: for full examples see `.github/copilot-instructions.md`.

## Quick setup (VS Code)

1. Install GitHub Copilot extension in VS Code.
2. Add an MCP server entry that points Copilot to the Fluxibri filesystem router. Example (settings.json):

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri-filesystem": {
          "command": "kubectl",
          "args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
          "description": "Fluxibri filesystem access (workspace)"
        }
      }
    }
  }
}
```

## Smoke test

- Manual stdio smoke test: ensure the MCP server is reachable via `kubectl exec` and responds to JSON-RPC:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace
```

- Quick Copilot smoke: open a file in a workspace inside VSCode and ask Copilot to complete or explain a function; if workspace-aware completions appear, connectivity is working.

## Troubleshooting & common errors

- No suggestions / disconnected: Verify `kubectl exec` works (see manual stdio smoke test). Ensure VSCode Copilot extension has the MCP server registered under `github.copilot.advanced.mcp` and points to the correct `deployment/mcp-filesystem`.
- Permission or kubeconfig errors: Ensure your kubeconfig is valid and has permissions for `exec`; use the canonical kubeconfig fetch: `ssh <user>@<control-plane-ip> 'sudo cat /etc/rancher/k3s/k3s.yaml' | sed ... > ~/.kube/config`.
- Extension not installing: `code --install-extension GitHub.copilot` and restart VSCode.
- If the manual stdio test returns errors, inspect router logs: `kubectl logs -l app=mcp-router` and filesystem server logs: `kubectl logs -l app=mcp-filesystem`.

## Useful commands

- Install Copilot extension: `code --install-extension GitHub.copilot`
- Manual stdio test (see above): `kubectl exec` + JSON-RPC example


## Useful links

- Full Copilot config & examples: `.github/copilot-instructions.md`
- Agent architecture & workflows: `AGENTS.md`
- VSCode MCP integration guide: `docs/2_how-to/setup/VS_Code_MCP_Integration.md`

---

If you want this document expanded with screenshots, step-by-step screenshots, or a troubleshooting section (common errors & fixes), tell me which areas to prioritise and I'll add them.
