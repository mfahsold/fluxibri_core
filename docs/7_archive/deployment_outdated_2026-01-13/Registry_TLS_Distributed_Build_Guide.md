---
title: "Registry & Distributed Build Guide"
summary: "Guide for registry and distributed multi-arch builds - UPDATED 2026-01-13"
updated: 2026-01-13
---

# Registry & Distributed Build Guide

> **⚠️ WICHTIG (2026-01-13):** Die Registry verwendet jetzt **HTTP-only** (kein TLS).
> Der alte TLS-Guide wurde archiviert: `docs/7_archive/dev_guides_2026-01-13/`

## Aktuelle Dokumentation

Für Registry- und Build-Operationen siehe:

- **Quick Reference:** [`docs/3_reference/REGISTRY_BUILD_QUICKREF.md`](../../3_reference/REGISTRY_BUILD_QUICKREF.md)
- **Agent Guidelines:** [`AGENTS.md`](../../../AGENTS.md) (Abschnitt "Registry Management")

## Registry Status (Januar 2026)

| Eigenschaft | Wert |
|-------------|------|
| **Protokoll** | HTTP (kein TLS) |
| **Externer Zugriff** | `http://192.168.1.12:30500` |
| **Interner Zugriff (K8s)** | `http://10.43.173.243:5000` (ClusterIP) |
| **Namespace** | `registry` |

## Distributed Multi-Arch Build

```bash
# Builder-Status prüfen
docker buildx inspect fluxibri

# Multi-Arch Build (AMD64 + ARM64)
docker buildx build \
  --builder fluxibri \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:30500/myapp:latest \
  --push \
  .
```

**Canonical Config:** `buildkitd.toml` (Repo-Root)

## Archivierte Dokumentation

Der ursprüngliche TLS-Guide (vor HTTP-Migration) liegt unter:
`docs/7_archive/dev_guides_2026-01-13/Registry_TLS_Distributed_Build_Guide_ARCHIVED.md`
