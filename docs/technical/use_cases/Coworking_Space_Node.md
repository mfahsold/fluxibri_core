---
title: "Use Case: Coworking Space Node"
summary: Shared local chat service for startups and freelancers.
updated: 2025-06-21
---

The hummingbird lands on a communal desk, inviting everyone to try Fluxibri.
A coworking host installs a local node so members share a private AI assistant without extra cloud fees.

## Workflow

1. Preload models and a shared knowledge base on the server.
2. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
3. Provide a web chat URL via the space intranet.
4. Monitor usage and schedule heavy jobs for sunny midday hours.
5. The energy manager balances load across CPU and GPU nodes based on the solar forecast.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `MODEL_REGISTRY` | URL for model weights |
| `CTX_DOC_DIR` | Folder with shared documents |

This scenario helps the **Community Makerspace Leader** and coworking operators offer a stable local chat service. It keeps data on-site and highlights renewable energy usage.

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
## Success Metrics

- Active users per day
- Average response time
- Percentage of requests run on solar power

