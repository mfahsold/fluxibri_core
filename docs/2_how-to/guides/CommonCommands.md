---
title: "Common Commands"
updated: 2026-01-23
---

## Common Commands

This guide is a **hub**. Canonical commands live in the dedicated references below to avoid duplication.

## Canonical References

- [DEVELOPER_QUICKSTART.md](../../../DEVELOPER_QUICKSTART.md) — onboarding and setup
- [docs/2_how-to/dev/DX_Quick_Reference.md](../dev/DX_Quick_Reference.md) — day‑to‑day cluster commands
- [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../deploy/CANONICAL_DEPLOYMENT.md) — build/push/deploy flow
- [docs/2_how-to/dev/Environment_Setup.md](../dev/Environment_Setup.md) — prerequisites and tooling
- [CONTRIBUTING.md](../../../CONTRIBUTING.md) — tests, quality gates, workflow

## Minimal Daily Flow (summary)

```bash
cd deploy/k3s
make dev-setup
make dev-check
```

For test/build commands, use the Makefile and CONTRIBUTING.md as the single source of truth.
