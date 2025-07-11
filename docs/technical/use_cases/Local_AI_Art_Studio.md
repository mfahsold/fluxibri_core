---
title: "Use Case: Local AI Art Studio"
summary: Experiment with generative models without uploading artwork.
updated: 2025-06-22
---

The hummingbird flutters across a digital canvas, inviting creative play.
An intercultural artist recently settled in Germany wants to explore AI
techniques while keeping all sketches and drafts offline. Fluxibri enables
local experiments so none of the family's heritage pieces leave the studio.

## Workflow

1. Collect digital works in a private folder.
2. Import the images or text notes:
   ```bash
   go run ./cmd/import_documents /path/to/artwork
   ```
3. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Query the assistant to suggest styles or generate variations.
5. Schedule heavy tasks for sunny hours so the energy manager uses solar power.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with artwork drafts |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

This scenario celebrates the **Intercultural Artist** persona.
Fluxibri keeps sensitive pieces private while offering local AI support.

## Success Metrics
- New works created per week
- Solar share of compute time
- Comfort with AI-assisted workflows

For build commands and container setup,
see the [Quickstart section](../../README.md#quickstart).
