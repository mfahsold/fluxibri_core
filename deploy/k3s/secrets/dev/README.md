---
title: "Dev Secrets (gitignored)"
updated: 2026-01-09
---

# Dev Secrets (gitignored)

Place plain Kubernetes Secrets here (YAML). Files are ignored by git; only samples remain tracked.

Usage:

- Copy `example-secret.yaml.sample` → `my-secret.yaml`
- Fill `metadata.name`, `metadata.namespace`, and `stringData`
- Apply with `make -C deploy/k3s secrets-apply-dev`
