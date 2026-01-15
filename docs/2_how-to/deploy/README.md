---
title: "Deployment Guides"
summary: "Fluxibri deployment documentation"
updated: 2026-01-15
---

# Deployment Guides

## Primary Documentation

- **[Canonical Deployment](CANONICAL_DEPLOYMENT.md)** — Build and release guide (Buildx + BuildKit)

## Quick Start

```bash
cd deploy/k3s
make verify          # Check environment
make cluster-doctor  # Health check
make help            # All commands
```

Historical docs preserved on branch: `archive/docs-7_archive-2026-01`
