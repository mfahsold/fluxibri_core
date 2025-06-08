---
title: Everything Running
summary: Start the entire stack via compose without extra containers.
updated: 2025-06-08
---

# Everything Running

The quick way to bring up Fluxibri is:

```bash
poetry run fluxibri dev-up
```

This command reads `fluxibri/infra/compose.yml` and starts Redis, the orchestrator and both workers. The `context_builder` and `energy_manager` modules are loaded inside the orchestrator for now. Separate containers do not exist yet.
