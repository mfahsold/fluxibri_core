---
title: "Claude Router Integration Guide"
summary: How to install Claude Code Router and point it at Fluxibri’s local coding models plus remote Claude tiers.
updated: 2025-11-11
---

## Why run a Claude router next to Fluxibri?

Claude Code Router lets us keep the Claude Code TUI while routing requests to any OpenAI-compatible endpoint (OpenRouter, DeepSeek, Ollama, or self-hosted services) without needing an Anthropic subscription.[^1] The upstream project focuses on adaptive routing (`default`, `background`, `think`, `longContext`) and per-provider transformers so we can reuse Fluxibri’s llmd-* tiers for day-to-day coding while bursting to SOTA Claude releases like Sonnet 4.5 or Opus 4.1 when a task needs extra depth.[^1][^2]

Recent research on Claude-specialized workflows highlights the router as the “adapter” layer that abstracts API keys, provider quirks, and future Anthropics updates so downstream tooling stays stable.[^3] Combining that with OpenRouter’s latest Anthropic catalog (Haiku 4.5 for latency-sensitive work, Sonnet 4.5 for agent loops, Opus 4.1 for deep debugging) gives the stack an immediate upgrade path for best-in-class coding models while Fluxibri continues to host llmd-micro/small/big/coding locally.[^4]

## Prerequisites

1. **Claude Code CLI** – Install or update with the official quickstart (`npm install -g @anthropic-ai/claude-code` or the provided shell installer).[^5]
2. **Node.js 20+** – Router dependencies (e.g., `@google/genai`) enforce `node >= 20`, so activate a current runtime via `nvm use 20` or similar before running the helper script.[^6]
3. **KubeAI gateway reachable** – Follow the unified endpoint guide so `KUBEAI_ENDPOINT` / `OPENAI_API_BASE_URL` resolves to `https://kubeai.<domain>/openai/v1`; the router reads those values automatically.[^7]
4. Optional provider keys: `OPENROUTER_API_KEY` for Anthropic cloud tiers, `FLUXIBRI_ROUTER_API_KEY` if you gate the KubeAI proxy.

## Install & configure with the helper script

Run the new setup helper from the repo root:

```bash
./scripts/setup/setup_claude_router.sh
```

What the script does:

- Installs/updates `@musistudio/claude-code-router` globally and verifies `ccr --version` is on your PATH.[^2]
- Reads `.env` / `.env.local` to detect `OPENAI_API_BASE_URL` / `KUBEAI_ENDPOINT`, favoring the canonical K3s endpoint (`https://kubeai.fluxibri.lan/openai/v1`). If nothing is set, it falls back to `http://localhost:8100/v1` and logs a warning so you know the router is still hitting the local API server.
- Respects manual overrides via `FLUXIBRI_ROUTER_OPENAI_BASE_URL` (chat endpoint), `FLUXIBRI_ROUTER_HOST`, and `FLUXIBRI_ROUTER_PORT` for air-gapped debugging.
- Copies `examples/claude-router/fluxibri-config.json` to `~/.claude-code-router/config.json`, dynamically substituting:
  - Fluxibri/KubeAI OpenAI endpoint (`https://kubeai.<domain>/openai/v1/chat/completions`)
  - Ollama endpoint for offline fallback (`/v1/chat/completions`)
  - `OPENROUTER_API_KEY` so Claude cloud tiers can be toggled on/off without editing JSON.
- Backs up any existing router config before writing a new one.

> Tip: export `OPENROUTER_API_KEY` before running the script to pre-populate the config and unlock Sonnet/Opus routing immediately.

## Config anatomy

The sample config (`examples/claude-router/fluxibri-config.json`) ships with three providers:

| Provider | Purpose | Key settings |
| --- | --- | --- |
| `fluxibri` | Routes to the KubeAI OpenAI-compatible gateway so `llmd-coding`, `llmd-small`, `llmd-big`, and `llmd-micro` stay available through the same endpoint used by Open WebUI / n8n. Uses the `maxtoken` transformer to enforce a 32 k token budget that aligns with Fluxibri’s cascade defaults. |
| `openrouter` | Surfaces Anthropic’s Sonnet 4.5 / Opus 4.1 / Haiku 4.5 offerings for long reasoning chains or `/plan` mode. Uses the upstream `openrouter` transformer to translate Claude Code payloads.[^2][^4] |
| `ollama` | Keeps one-click access to locally pulled models like `command-r:35b-instruct` or `qwen2.5-coder:7b-instruct`, matching the models declared in `.env`. Useful for offline work or low-latency background tasks. |

Routing defaults:

- `default`: `fluxibri,llmd-coding` (maps to the coding-tier router already described in [docs/technical/guides/Model_Name_Mapping.md](../../technical/guides/Model_Name_Mapping.md))
- `background`: `ollama,mixtral:8x7b-instruct` for cheap asynchronous work
- `think`: `fluxibri,llmd-big` for multi-step reasoning
- `longContext`: `openrouter,anthropic/claude-opus-4.1` kicks in past 60 k tokens
- `webSearch`: `openrouter,anthropic/claude-sonnet-4.5:online` for remote browsing support

You can tweak these entries with `ccr model` (interactive CLI) or by editing `~/.claude-code-router/config.json` and running `ccr restart` afterwards.[^2]

## Verification workflow

1. **Start Fluxibri / verify KubeAI** – `./fluxibri up --quick` (for local workers) and confirm the gateway responds: `curl -s https://kubeai.fluxibri.lan/openai/v1/models | jq '.data[].id'`. If you’re completely offline, export `FLUXIBRI_ROUTER_OPENAI_BASE_URL=http://localhost:8100/v1` before rerunning the setup script.
2. **Launch the router** – `ccr code`. You should see the Claude Code UI with a banner that the router proxy is active.
3. **Switch models** – Use `/model fluxibri,llmd-coding` for local inference or `/model openrouter,anthropic/claude-sonnet-4.5` for cloud bursts.
4. **Run a smoke test** – Ask Claude to read `pkg/orchestrator` or apply a small patch. Responses should mention the model in the session header (Claude Code shows provider/model after `/model`).
5. **Inspect logs** – Router logs live under `~/.claude-code-router/logs/ccr-*.log`. Enable debug logging in the config if you need to trace routing decisions.

## Maintenance checklist

- **Keep Claude Code current** – Re-run `npm install -g @anthropic-ai/claude-code` or the official installer; the CLI publishes frequent fixes for MCP/tooling.[^5]
- **Update router + config** – Re-run `./scripts/setup/setup_claude_router.sh` whenever `.env` changes ports, or when you pull new upstream router releases.
- **Refresh models** – Use `docker exec fluxibri-ollama-1 ollama pull command-r:35b-instruct` for local coding upgrades and keep OpenRouter credit balances healthy for Sonnet/Opus peaks.
- **Document overrides** – When you change routing defaults (for example, pointing `think` at a Petals worker), document it alongside `docs/technical/guides/Model_Name_Mapping.md` to keep operators aligned.

## References

[^1]: “Claude Code Router | ClaudeLog” – Overview of router features (multi-provider routing, `/model` switching, context-aware tiers). https://claudelog.com/claude-code-mcps/claude-code-router/
[^2]: musistudio, “claude-code-router README” – Installation commands, config schema (`Providers`, `Router`, transformers). https://github.com/musistudio/claude-code-router
[^3]: TypeVar, “Unlock AI-Powered Coding: A Deep Dive into Claude Code Router” – Positioning the router as an adapter layer for Anthropic-focused dev workflows (2025-07-19). http://typevar.dev/articles/musistudio/claude-code-router
[^4]: OpenRouter Anthropic catalog – Latest Claude Sonnet 4.5 / Opus 4.1 / Haiku 4.5 capabilities and coding benchmarks. https://openrouter.ai/anthropic/
[^5]: Anthropic Docs, “Claude Code Quickstart” – Installation/update paths for the Claude Code CLI (brew, npm, shell installer). https://docs.anthropic.com/en/docs/claude-code/quickstart
[^6]: npm Registry, `@google/genai` package metadata – declares `node >= 20.0.0`, and the router depends on this module. https://registry.npmjs.org/@google/genai
[^7]: KubeAI Docs, “OpenAI API Compatibility” – details on the gateway’s OpenAI-compatible endpoints and usage. https://www.kubeai.org/reference/openai-api-compatibility/
