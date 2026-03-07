---
title: "DX Quick Reference"
summary: "Bridge page for daily developer operations; canonical commands are documented in active how-to and quickstart docs."
updated: 2026-03-07
---

# DX Quick Reference

This page exists to preserve historical links.

## Canonical Sources

- [Common Commands](../guides/CommonCommands.md)
- [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md)

## High-Frequency Commands

```bash
# Local compose baseline
cd deploy/compose && docker compose up -d litellm llama-box

# Cluster status
fluxibri cluster status

# Service discovery
fluxibri cluster services
```

For complete command coverage, use [Common Commands](../guides/CommonCommands.md).
