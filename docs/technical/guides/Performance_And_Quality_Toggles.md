---
title: Performance and Quality Toggles
summary: Practical env switches for retrieval pruning, reranking, backchannel, and prompt decorators.
updated: 2025-09-28
---

# Performance and Quality Toggles

These switches help you tune context management, retrieval quality, and generation latency without code changes. Set them in `.env` (or export in your shell) before starting the stack.

## Retrieval and Context

- `CTX_TOP_K` — Controls how many documents the retriever returns per query. Default is 4.
- `SUM_MAX_DOCS` — When set to a number > 0, keeps only the first N documents in the final prompt and appends a short summary for the rest. This prunes long contexts with negligible impact on quality.
- `SUM_CHAR_BUDGET` — Character budget used for the summary produced when `SUM_MAX_DOCS` is enabled. Default 400.
- `RERANK_ENABLE` — When `1`, applies a lightweight reranker to the retrieved snippets before building the prompt. This improves precision with minimal overhead.
  - `RERANK_PROVIDER=overlap|llama-server` — Choose the reranker. `llama-server` uses the server’s `/v1/rerank` endpoint (batch), needs a rerank‑capable model.
  - `LLAMA_RERANK_ENDPOINT` — Optional base URL for rerank requests (defaults to `LLAMA_SERVER_ENDPOINT`).

## Dynamic Retrieval (Backchannel)

- `ENABLE_BACKCHANNEL` — When `true`, workers maintain a streaming backchannel to fetch additional snippets mid‑answer. See `docs/technical/concepts/Backchannel.md` for wiring and usage.
- `BACKCHANNEL_CHANNEL` — Redis Pub/Sub channel name for context requests. Default `backchannel.requests`.

## Prompt Decorators (Persona)

- `PEP_TALK` — Optional one‑liner prepended to prompts (e.g., "Stay concise and cite the document ID when relevant.").
- `FANTASY_WORLD` — Optional wrapper string for creative sessions. May contain a `%s` placeholder to inject the original prompt.
 - `REASONING_HINT` — Short guidance appended to the prompt to steer reasoning (e.g., "Think briefly and answer directly.").
 - `COT_MAX_TOKENS` — Soft hint to keep internal reasoning under this cap; complements `REASONING_HINT`.

## Generation Limits

- `LLM_DEFAULT_MAX_TOKENS` — Orchestrator default when callers don’t pass an explicit cap. Default 512, minimum 32.

## Backends and Serving

- `FLUXIBRI_BACKEND` — Selects the serving backend: `llama.cpp` (default), `llama-server`, or `vllm`.
- `LLAMA_SERVER_ENDPOINT` / `VLLM_ENDPOINT` — Base URLs for HTTP backends.

## Quick Examples

```bash
# Prune context and rerank snippets
export CTX_TOP_K=6
export SUM_MAX_DOCS=3
export SUM_CHAR_BUDGET=400
export RERANK_ENABLE=1
export RERANK_PROVIDER=llama-server
# Optional if different from your `LLAMA_SERVER_ENDPOINT`
# export LLAMA_RERANK_ENDPOINT=http://localhost:8081

# Enable backchannel for dynamic retrieval loops
export ENABLE_BACKCHANNEL=true

# Add a light persona for creative tasks
export PEP_TALK="You are precise and helpful."
export REASONING_HINT="Think briefly; avoid step-by-step unless necessary."
export COT_MAX_TOKENS=40

# Pyramid ordering of context
export PYRAMID_CONTEXT=1
```

## Notes

- All toggles are safe to enable/disable at runtime across restarts and do not require rebuilding binaries.
- For energy‑aware routing and scheduling details, see the CLI `fluxibri energy ...` commands and docs under `docs/technical/reference/generated/cli/`.
