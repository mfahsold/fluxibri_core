---
title: "Archived Developer Guides (2026-01-13)"
summary: "Documentation archived due to HTTP registry migration and infrastructure changes"
updated: 2026-01-13
---

# Archived Developer Guides

**Archiviert am:** 2026-01-13
**Grund:** Registry wurde auf HTTP-only umgestellt, KubeAI entfernt, nicht-implementierte Features bereinigt

## Enthaltene Dateien

| Datei | Ursprung | Grund |
|-------|----------|-------|
| `Developer_Build_Quickstart.md` | `docs/2_how-to/dev/` | Inhalt dupliziert in anderen Guides |
| `Registry_TLS_Distributed_Build_Guide_ARCHIVED.md` | `docs/2_how-to/deploy/` | TLS wird nicht mehr verwendet |
| `Container_Registry_TLS_Setup_ARCHIVED.md` | `docs/2_how-to/setup/` | TLS wird nicht mehr verwendet |
| `TLS_Certificate_Management_ARCHIVED.md` | `docs/2_how-to/setup/` | TLS wird nicht mehr verwendet |
| `Tekton_CI_CD_Pipeline_Setup_ARCHIVED.md` | `docs/2_how-to/setup/` | Tekton nicht implementiert |
| `N8N_KUBEAI_INTEGRATION_GUIDE_ARCHIVED.md` | `docs/2_how-to/deploy/` | KubeAI wurde entfernt |
| `CURRENT_STATUS_2025-12-17_ARCHIVED.md` | `docs/5_development/` | Veralteter Status-Snapshot |
| `migration_to_v2_stack_ARCHIVED.md` | `docs/5_development/` | v2 Migration abgeschlossen |
| `v2_implementation_plan_ARCHIVED.md` | `docs/5_development/` | v2 Implementation abgeschlossen |
| `VLLM_DEPLOYMENT_READINESS_CHECKLIST_ARCHIVED.md` | `docs/5_development/` | vLLM durch Exo ersetzt |

## Aktuelle Dokumentation

Für aktuelle Registry- und Build-Anleitungen siehe:

- **Quick Reference:** `docs/3_reference/REGISTRY_BUILD_QUICKREF.md`
- **Developer Onboarding:** `docs/2_how-to/dev/Developer_Onboarding.md`
- **Developer Quickstart:** `docs/2_how-to/dev/Developer_Quickstart.md`
- **Agent Guidelines:** `AGENTS.md`

## Warum HTTP statt TLS?

Die Registry wurde am 2026-01-13 auf HTTP-only umgestellt:
- **KISS:** Keine Zertifikats-Komplexität
- **DRY:** Keine CA-Distribution auf alle Nodes nötig
- **Zuverlässig:** Keine TLS-Handshake-Fehler bei Builds
- **Private Cluster:** TLS bietet keinen Mehrwert im lokalen Netzwerk

## Warum KubeAI entfernt?

KubeAI wurde zugunsten von Exo entfernt:
- **Exo:** Distributed P2P inference ohne zentrale Koordination
- **Einfacher:** Keine separate vLLM/Ollama Deployment-Komplexität
- **Heterogen:** Unterstützt AMD, NVIDIA, CPU in einem Cluster
