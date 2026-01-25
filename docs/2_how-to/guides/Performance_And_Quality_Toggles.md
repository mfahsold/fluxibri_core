---
title: "Performance and Quality Toggles"
updated: 2026-01-09
---

# Performance and Quality Toggles

These switches help you tune context management, retrieval quality, and
generation latency without code changes. Set them in `.env` (or export
in your shell) before starting the stack.

# # Retrieval and Context

-   `CTX_TOP_K` --- Controls how many documents the retriever returns
    per query. Default is 4.
-   `SUM_MAX_DOCS` --- When set to a number \> 0, keeps only the first N
    documents in the final prompt and appends a short summary for the
    rest. This prunes long contexts with negligible impact on quality.
-   `SUM_CHAR_BUDGET` --- Character budget used for the summary produced
    when `SUM_MAX_DOCS` is enabled. Default 400.
-   `RERANK_ENABLE` --- When `1`, applies a lightweight reranker to the
    retrieved snippets before building the prompt. This improves
    precision with minimal overhead.
    - `RERANK_PROVIDER=llama-server|overlap` --- Toggling at the
        orchestrator level; default is now `llama-server` for
        cross-encoder reranking. `overlap` restores lexical behaviour.
    - `WEB_RESEARCH_RERANK_PROVIDER=llama-server|overlap` --- Mirrors
        the setting for the web research pipeline; default
        `llama-server` when a reranker endpoint is reachable.
    - `LLAMA_RERANK_ENDPOINT` --- Optional base URL for rerank
        requests (defaults to `LLAMA_SERVER_ENDPOINT`).
-   Guardrails: `WEB_RESEARCH_DOMAIN_ALLOWLIST` /
    `WEB_RESEARCH_DOMAIN_DENYLIST` enforce domain policies, while
    `WEB_RESEARCH_ENABLE_PII_FILTER=1` and
    `WEB_RESEARCH_ENABLE_MODERATION=1` drop snippets containing basic
    PII (emails/SSNs) or moderation keywords before they reach the LLM.
-   `FOCUS_MODE_SENTENCES` --- Enable the sentence-level "Focus Mode"
    retriever. When set to `1`, the orchestrator scores sentences and
    keeps only the highest-scoring snippets, shrinking prompts while
    preserving recall.
    - `FOCUS_MODE_MAX_SENTENCES` --- Caps how many sentences per
        document survive Focus Mode (default 3, valid range 1--8).

# # Dynamic Retrieval (Backchannel)

-   `ENABLE_BACKCHANNEL` --- When `true`, workers maintain a streaming
    backchannel to fetch additional snippets mid‑answer. See
    `docs/4_explanation/concepts/Backchannel.md` for wiring and usage.
-   `BACKCHANNEL_CHANNEL` --- Redis Pub/Sub channel name for context
    requests. Default `backchannel.requests`.

# # Prompt Orchestration & Decorators

-   `PEP_TALK` --- Optional one‑liner prepended to prompts (e.g., "Stay
    concise and cite the document ID when relevant.").
-   `FANTASY_WORLD` --- Optional wrapper string for creative sessions.
    May contain a `%s` placeholder to inject the original prompt.
-   `REASONING_HINT` --- Short guidance appended to the prompt to steer
    reasoning (e.g., "Think briefly and answer directly.").
-   `COT_MAX_TOKENS` --- Soft hint to keep internal reasoning under this
    cap; complements `REASONING_HINT`.
-   `PROMPT_PREPROCESSOR` --- When `1`, activates the planner →
    retriever → generator preprocessor. It canonicalises the question,
    emits sub-tasks and retrieval hints, and appends the plan block to
    the final prompt.

# # Generation Limits

-   `LLM_DEFAULT_MAX_TOKENS` --- Orchestrator default when callers don't
    pass an explicit cap. Default 512, minimum 32.

# # Backends and Serving

-   `FLUXIBRI_BACKEND` --- Selects the serving backend: `llama.cpp`
    (default), `llama-server`, or `vllm`.
-   `LLAMA_SERVER_ENDPOINT` / `VLLM_ENDPOINT` --- Base URLs for HTTP
    backends.

# # Quick Examples

``` bash
# Prune context and rerank snippets
export CTX_TOP_K=6
export SUM_MAX_DOCS=3
export SUM_CHAR_BUDGET=400
export RERANK_ENABLE=1
export RERANK_PROVIDER=llama-server
# Keep only the most relevant sentence per snippet
export FOCUS_MODE_SENTENCES=1
export FOCUS_MODE_MAX_SENTENCES=2
# Optional if different from your `LLAMA_SERVER_ENDPOINT`
# export LLAMA_RERANK_ENDPOINT=http://localhost:8081

# Enable backchannel for dynamic retrieval loops
export ENABLE_BACKCHANNEL=true

# Add a light persona for creative tasks
export PEP_TALK="You are precise and helpful."
export REASONING_HINT="Think briefly; avoid step-by-step unless necessary."
export COT_MAX_TOKENS=40
# Auto-generate plans, retrieval hints, and output guidance
export PROMPT_PREPROCESSOR=1

# Pyramid ordering of context
export PYRAMID_CONTEXT=1
```

# # Notes

-   All toggles are safe to enable/disable at runtime across restarts
    and do not require rebuilding binaries.
-   For energy‑aware routing and scheduling details, see the CLI
    `fluxibri energy ...` commands and docs under
    `docs/3_reference/generated/cli/`.
