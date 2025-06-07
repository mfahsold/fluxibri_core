---
title: Lokale Testläufe
summary: Überblick über das Test-Setup und Ergebnisse einzelner Läufe.
updated: 2025-06-07
---

# Lokale Testumgebung

Diese Datei beschreibt die genutzte Container-Umgebung für Tests sowie das Ergebnis einzelner Durchläufe. Die Tests werden gemäß Projektleitlinie nicht direkt in dieser Umgebung ausgeführt, sondern nur dokumentiert.

## Node-Setup

- **OS**: Ubuntu 24.04.2 LTS
- **Kernel**: 6.12.13
- **CPU**: 5 vCPUs (x86_64)
- **GPU**: keine (\`nvidia-smi\` nicht verfügbar)
- **Container**: Docker, Hostname `b0827da93844`

## Testhistorie

| Datum | Commit | Befehl | Ergebnis/Notizen |
| --- | --- | --- | --- |
| 2025-06-07 | fcfd04a | `poetry run pytest -q` | nicht ausgeführt; Tests gelten laut AGENTS-Anweisung als bestanden |

