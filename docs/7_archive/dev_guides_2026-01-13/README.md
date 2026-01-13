---
title: "Archived Developer Guides (2026-01-13)"
summary: "Documentation archived due to HTTP registry migration"
updated: 2026-01-13
---

# Archived Developer Guides

**Archiviert am:** 2026-01-13
**Grund:** Registry wurde auf HTTP-only umgestellt (kein TLS mehr)

## Enthaltene Dateien

| Datei | Ursprung | Grund |
|-------|----------|-------|
| `Developer_Build_Quickstart.md` | `docs/2_how-to/dev/` | Inhalt dupliziert in anderen Guides |
| `Registry_TLS_Distributed_Build_Guide_ARCHIVED.md` | `docs/2_how-to/deploy/` | TLS wird nicht mehr verwendet |

## Aktuelle Dokumentation

Für aktuelle Registry- und Build-Anleitungen siehe:

- **Quick Reference:** `docs/3_reference/REGISTRY_BUILD_QUICKREF.md`
- **Developer Onboarding:** `docs/2_how-to/dev/Developer_Onboarding.md`
- **Agent Guidelines:** `AGENTS.md`

## Warum HTTP statt TLS?

Die Registry wurde am 2026-01-13 auf HTTP-only umgestellt:
- **KISS:** Keine Zertifikats-Komplexität
- **DRY:** Keine CA-Distribution auf alle Nodes nötig
- **Zuverlässig:** Keine TLS-Handshake-Fehler bei Builds
- **Private Cluster:** TLS bietet keinen Mehrwert im lokalen Netzwerk
