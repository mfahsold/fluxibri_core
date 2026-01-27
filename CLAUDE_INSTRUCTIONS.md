---
title: "Claude CLI / Cluster Instructions"
summary: "Quick reference for using Claude Code with Fluxibri's unified gateway"
updated: 2026-01-27
---

## Claude Code — Cluster Integration

Fluxibri provides a **Unified Gateway** for the Claude CLI to leverage cluster intelligence and Together AI models.

### Quick Start (Cluster Mode)

Use the isolated cluster script to start the CLI:

```bash
# Aliased as 'claude-cluster' in harmonized environments
bash scripts/ops/claude-cluster.sh
```

### Switching Models

Inside the CLI, use the `/model` command. Available IDs:

- `claude-3-5-sonnet-20241022` (**Local 7B performance**) - Default for coding and MCP.
- `claude-haiku-4-5-20251001` (**Local 0.5B eco**) - Very fast, low energy consumption.
- `claude-opus-4-5-20251101` (**Together Qwen3-Coder**) - Flagship intelligence for complex logic.
- `together-mistral-2501` (**Together Mistral-Small 24B**) - Knowledge-dense cloud reasoning.
- `together-glm-4.7` (**Together GLM-4.7**) - SOTA speed/intelligence ratio.

### Claude (Cline) - VS Code Extension

Cline (Claude VS Code extension) MCP settings location:

```text
~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json
```

Example config available in `examples/cline-mcp-fluxibri-search.json`.

## Useful Links

- Agent guidelines: [AGENTS.md](AGENTS.md)
- Service endpoints: [docs/3_reference/Service_Endpoints.md](docs/3_reference/Service_Endpoints.md)
