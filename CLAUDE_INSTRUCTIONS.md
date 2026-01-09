---
title: "Claude (Cline) Instructions"
summary: "Quick reference for configuring Anthropic Claude (Cline) with Fluxibri, including the Claude Code Router and example Cline settings."
updated: 2026-01-09
---

## Claude / Cline — Fluxibri integration

This file summarizes our Claude-specific guidance and points to the canonical how-to for router setup and Cline configuration.

> Canonical sources: `docs/2_how-to/integrate/Claude_Router_Setup.md` and `docs/2_how-to/setup/VS_Code_MCP_Integration.md`.

## Quick setup highlights

- Use the **Claude Code Router** (`ccr`) for local routing to Fluxibri models. Example installation:

```bash
npm install -g @musistudio/claude-code-router
```

- Copy the example config (`examples/claude-router/fluxibri-config.json`) to `~/.claude-code-router/config.json` and edit providers (OpenRouter, Anthropic tiers) as needed.

- Cline (Claude VS Code extension) MCP settings location:

```text
~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json
```

Example Cline snippet is available in `examples/cline-mcp-fluxibri-search.json`.

## Troubleshooting & tips

- Ensure Node.js 20+ is available for `ccr`.
- Use `/model fluxibri,llmd-coding` to test local model routing inside Claude Code.

## Useful links

- Full router setup: `docs/2_how-to/integrate/Claude_Router_Setup.md`
- Cline / Cline MCP settings examples: `examples/cline-mcp-fluxibri-search.json`
- Agent architecture: `AGENTS.md`

---

If you'd like, I can also add a short troubleshooting checklist (Node version, config path, example smoke tests) to this file.