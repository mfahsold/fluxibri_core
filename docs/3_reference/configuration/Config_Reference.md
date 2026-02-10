---
title: "Configuration Reference"
summary: "Overview of configuration options and Viper patterns used in services"
updated: 2026-01-09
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
