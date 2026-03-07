---
title: "Eternal Memory MCP Reference"
summary: "Compatibility entrypoint for Eternal Memory MCP docs; canonical architecture lives in the explanation section."
updated: 2026-03-07
---

This page is a compatibility pointer to avoid duplicate documentation.

## Canonical source

For the complete and maintained Eternal Memory design, data model, and usage guidance, use:

- [Eternal Memory Architecture](../../4_explanation/architecture/ETERNAL_MEMORY.md)

## MCP-specific quick notes

- Transport pattern: MCP over SSE in cluster flows.
- Main tool concepts: `remember`, `search_semantic`, `recall`.
- Operational checks should be performed via the service runbooks in `docs/2_how-to/`.

If you need to expand behavior documentation, update the canonical architecture page first and keep this file as a short pointer.
