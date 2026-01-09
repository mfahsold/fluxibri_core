---
title: "GitHub Copilot Instructions"
summary: "Quick reference for configuring GitHub Copilot with Fluxibri MCP servers and recommended VSCode settings."
updated: 2026-01-09
---

# GitHub Copilot — Fluxibri integration

This file is a concise, root-level copy of our Copilot configuration guidance to improve discoverability for newcomers and operators.

> Canonical source: `.github/copilot-instructions.md` (kept up-to-date). Use that file for full configuration details and examples.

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

## Useful links

- Full Copilot config & examples: `.github/copilot-instructions.md`
- Agent architecture & workflows: `AGENTS.md`
- VSCode MCP integration guide: `docs/2_how-to/setup/VS_Code_MCP_Integration.md`

---

If you want this document expanded with screenshots, step-by-step screenshots, or a troubleshooting section (common errors & fixes), tell me which areas to prioritise and I'll add them.
