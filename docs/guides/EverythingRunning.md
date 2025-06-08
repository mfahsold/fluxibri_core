---
title: Everything Running
summary: Start the entire stack via compose with all containers.
updated: 2025-06-08
---

# Everything Running

The quick way to bring up Fluxibri is:

```bash
poetry run fluxibri dev-up
```

This command reads `fluxibri/infra/compose.yml` and starts Redis, the orchestrator, both workers, and the new `context_builder` and `energy_manager` containers.
