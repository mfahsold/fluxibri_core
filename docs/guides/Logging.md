---
title: Logging
summary: Übersicht über logging.yml, Log-Dateien und das Anpassen des Log-Levels.
updated: 2025-06-07
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.

# Logging

Dieser Leitfaden fasst das zentrale Logging-Setup zusammen. `init_logging_and_metrics()` lädt die Datei `logging.yml` und richtet alle Handler ein.

## Aufbau von logging.yml

- Konsolen-Handler mit farbiger Ausgabe auf `DEBUG`-Level.
- Rotierende File-Handler unter `logs/` (je 5&nbsp;MiB, fünf Backups).
- Spezielle Logger für Orchestrator und Worker weisen eigene Dateien zu.
- Der `root`-Logger steht standardmäßig auf `INFO`.

## Log-Dateien

| Datei | Zweck |
| --- | --- |
| `logs/app.log` | Meldungen des Orchestrators und allgemeiner Code |
| `logs/worker_small.log` | Logs des kleinen Workers |
| `logs/worker_big.log` | Logs des großen Workers |
| `logs/worker_ctx.log` | Context Builder und Kontext-Worker |
| `logs/self_rag.log` | Self-RAG-Worker |
| `logs/agent.log` | Agent Runner |

Das Verzeichnis `logs/` wird beim Start automatisch erstellt.

## Log-Level ändern

Über die Environment-Variable `LOG_LEVEL` lässt sich das Root-Level überschreiben. Beispiel:

```bash
LOG_LEVEL=DEBUG poetry run fluxibri dev-up
```

Damit erscheinen detailliertere Meldungen sowohl in der Konsole als auch in den Log-Dateien.
