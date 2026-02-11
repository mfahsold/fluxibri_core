---
title: "LiteLLM Configuration Reference"
summary: "Technical reference for configuring LiteLLM provider shims and tool calling"
updated: 2026-02-11
---

# LiteLLM Configuration Reference

This guide details the specific configurations required to make local (`llama-box`) and cloud (`Together AI`) models reliably support tool calling within the Fluxibri cluster.

## 1. Local Models (`llama-box`)

Local models running on `llama.cpp` often struggle with OpenAI's strict `parallel_tool_calls` format.

**Key Requirements:**
1. **Disable Parallel Tools**: `parallel_tool_calls: false` is mandatory.
2. **Generic Shim**: Use `openai/qwen2.5` (or similar active open model ID) instead of `openai/gpt-4o`. This prevents LiteLLM from applying GPT-4o specific tokenization heuristics that break local models.

**Example Config (`litellm.yaml`):**

```yaml
  - model_name: perf
    litellm_params:
      model: openai/qwen2.5                  # Generic shim
      api_base: http://llama-box-api-performance:8080/v1
      api_key: "not-needed"
      parallel_tool_calls: false             # CRITICAL FIX
    model_info:
      supports_function_calling: true
      supports_streaming: true
```

## 2. Cloud Models (Together AI)

The native `together_ai` provider in LiteLLM has issues with proprietary token formats (e.g., `<|tool_calls_section_begin|>`) for certain models like Kimi or Mistral.

**Key Requirements:**
1. **Use OpenAI Provider**: Bypass the `together_ai` provider logic completely.
2. **Direct API Base**: Set `api_base: https://api.together.xyz/v1`.
3. **Model ID**: Use the full HF-style ID (e.g., `moonshotai/Kimi-K2.5`).

**Example Config (`litellm.yaml`):**

```yaml
  - model_name: cloud-k25
    litellm_params:
      model: openai/moonshotai/Kimi-K2.5     # Use openai/ prefix
      api_base: https://api.together.xyz/v1  # Direct endpoint
      api_key: "os.environ/TOGETHER_AI_API_KEY"
```

## 3. Config File Schema (`litellm.yaml`)

LiteLLM's config file has distinct top-level sections. Placing a parameter in the wrong section causes a startup crash (`Application startup failed`).

| Section | Purpose | Example Keys |
| :--- | :--- | :--- |
| `litellm_settings` | SDK-level behavior | `drop_params`, `set_model_capabilities`, `stream_tools_support` |
| `model_list` | Model definitions & routing targets | `model_name`, `litellm_params`, `model_info` |
| `general_settings` | Proxy-wide server settings | `health_check_interval`, `master_key`, `database_url` |
| `router_settings` | Load-balancing & routing logic | `routing_strategy`, `enable_health_checks`, `num_retries` |

**Common mistake:** `health_check_interval` belongs in `general_settings`, **not** `router_settings`. Placing it under `router_settings` crashes the proxy on startup (see [#3350](https://github.com/mfahsold/fluxibri_core/issues/3350)).

```yaml
# CORRECT
general_settings:
  health_check_interval: 30

router_settings:
  routing_strategy: simple-shuffle
  enable_health_checks: true

# WRONG — causes ValueError on startup
router_settings:
  health_check_interval: 30    # NOT a valid router_settings parameter
```

> **Canonical config:** `deploy/k3s/llama-box/litellm.yaml`

## 4. Tool Definition (MCP SearXNG)

For tool providers (like `mcp-searxng`), strict output limits are required to prevent context overflows.

**Environment Variables:**
*   `PYTHONUNBUFFERED=1`: Prevents I/O buffering timeouts (Exit 137).
*   `SEARXNG_MAX_RESULTS=5`: Hard limit on search entries.
*   `SEARXNG_SNIPPET_LENGTH=500`: Hard limit on characters per entry.

