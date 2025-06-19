---
title: "Use Case: Mobile Event Booth"
summary: Run offline demos at fairs using portable solar panels.
updated: 2025-08-30
---

A colourful hummingbird draws a curious crowd to the booth.
A small team wants to showcase Fluxibri at local festivals and tech fairs. A battery-backed server runs the stack so visitors can try a chat demo without network access.

## Workflow

1. Pre-load models and documents on the booth server.
2. On site, start the stack:
   ```bash
   bash scripts/fluxi.sh up
   ```
3. Offer the local chat via tablet or laptop.
4. Shut down with `fluxi.sh down` once the event ends.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `MODEL_REGISTRY` | Local or remote URL for model weights |
| `CTX_DOC_DIR` | Folder with pre-loaded demo documents |

This scenario targets the **Event Booth Operator** persona. Portable panels keep the battery charged so the booth runs all day without grid power.

## Success Metrics

- Number of demo sessions per hour
- Battery runtime without external power

For build commands and container setup, see [../guides/Quickstart.md](../guides/Quickstart.md).
