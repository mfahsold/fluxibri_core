---
title: "Use Case: Classroom KI Lab"
summary: Offline AI assistant for schools with strict data policies.
updated: 2025-06-21
---

A tiny hummingbird flits across the whiteboard, showing how lightweight local AI can be.
A tech-savvy teacher runs Fluxibri on a small server so students ask questions without touching the cloud.

## Workflow

1. Preload models and lesson material on the classroom server.
2. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
3. Let students connect via tablets or laptops to run local chat queries.
4. Schedule heavy imports after lunch when rooftop panels peak.
5. The energy manager keeps the small node active and wakes the large one only when the solar forecast looks good.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `MODEL_REGISTRY` | Local or remote URL for models |
| `CTX_DOC_DIR` | Folder with lesson documents |

This setup serves the **Tech-savvy Teacher** persona. It keeps school data safe while giving students hands-on AI experience.
## Success Metrics

- Number of student queries per lesson
- Teacher satisfaction with the interface
- Zero incidents of data leaving the school network


For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
