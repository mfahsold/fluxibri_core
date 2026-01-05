---
title: "Legacy Makefiles Archive"
summary: "Archived Makefile.old from deploy/k3s/ directory"
updated: 2026-01-06
---

# Legacy Makefiles Archive

## Context

Archived on 2026-01-06 as part of DRY refactoring effort.

## Files Archived

- `Makefile.old` from `deploy/k3s/` directory

## Why Archived

The old Makefile was superseded by the current `deploy/k3s/Makefile` which follows:
- DRY principles (single source of truth in config-global.yaml)
- KISS principles (simplified targets)
- SOTA 2026 best practices

## Migration Notes

No migration needed. All functionality from Makefile.old is covered by:
- `deploy/k3s/Makefile` - Current production Makefile
- `scripts/ops/*` - Operational scripts
- `deploy/k3s/config-global.yaml` - Centralized configuration

## Recovery

If you need to restore this file:
```bash
cp docs/7_archive/legacy_makefiles_2026-01-06/Makefile.old deploy/k3s/
```
