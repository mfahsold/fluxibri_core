---
title: "Use Case: Mobile Event Booth"
summary: Run offline demos at fairs using portable solar panels.
updated: 2025-06-21
---

A small team wants to showcase Fluxibri at local festivals and tech fairs. A battery-backed server runs the stack so visitors can try a chat demo without network access.

## Workflow

1. Pre-load models and documents on the booth server.
2. On site, start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
3. Offer the local chat via tablet or laptop.
5. A lightweight energy manager pauses heavy jobs whenever the battery dips below 50%.
4. Shut down with `fluxibri down` once the event ends.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `MODEL_REGISTRY` | Local or remote URL for model weights |
| `CTX_DOC_DIR` | Folder with pre-loaded demo documents |

This scenario targets the **Event Booth Operator** persona. Portable panels keep the battery charged so the booth runs all day without grid power.

## Success Metrics
- Visitors who try the demo
- Runtime covered by battery and sun
- Team feedback on ease of use

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
