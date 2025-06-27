---
title: Basis-Einführung
summary: Erste Schritte zum Klonen des Repos und Starten des Dokumentenservers.
updated: 2025-06-23
---

*Ein Kolibri schwebt kurz auf und weist den Weg.*

Diese Anleitung zeigt in Kürze, wie du das Fluxibri-Repository klonst und die Dokumentation lokal aufrufst.

1. Repository klonen und Ordner betreten:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   ```
2. Dokumentindex erzeugen und Server starten:
   ```bash
   scripts/run_internal_doc_server.sh --watch
   ```
   Falls `go.work` auf fehlende Module verweist, führe die Befehle mit `GOWORK=off` aus.
3. Anschließend [http://127.0.0.1:8090/](http://127.0.0.1:8090/) (oder den im Terminal angezeigten Port) im Browser öffnen und die Doku erkunden.

**Merke:** Lass den Server laufen, während du arbeitest, damit neue Seiten sofort erscheinen. Ziehe regelmäßig Updates, um auf dem aktuellen Stand zu bleiben.

[English version](Repo_Quickstart.md)
