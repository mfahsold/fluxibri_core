---
title: "Configuration Reference"
summary: "Overview of configuration options and Viper patterns used in services"
updated: 2026-02-11
---

# Configuration Reference

Fluxibri services follow the Viper-based configuration hierarchy:

1. ENV vars
2. `.env.local` (gitignored)
3. `config.toml`
4. `.env`
5. Defaults

Examples:

```go
registry := viper.GetString("registry.url")
image := fmt.Sprintf("%s/llama-box:latest", registry)
```

See `deploy/k3s/config-global.yaml` for canonical values used in kustomize overlays.

## LiteLLM Proxy Configuration

The LiteLLM unified proxy config lives in `deploy/k3s/llama-box/litellm.yaml` (ConfigMap).

For detailed schema, parameter placement rules, and common pitfalls, see:
- [LiteLLM Configuration Reference](../../2_how-to/dev/LiteLLM_Configuration_Reference.md)
