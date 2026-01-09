---
title: "Namespaces overlay (optional)"
updated: 2026-01-09
---

# Namespaces overlay (optional)

Purpose: stage all namespaces before core/apps deploys. Add manifests here and reference them in `kustomization.yaml`.

Usage:

- Add namespace YAMLs to this directory.
- Update `kustomization.yaml` resources accordingly.
- Apply via `make -C deploy/k3s namespaces-crds` or as part of `bootstrap-full`.
