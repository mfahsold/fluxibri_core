---
title: CLI Quickstart
summary: Anleitung zur Nutzung von Fluxibri über die Kommandozeile.
updated: 2025-06-06
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.
# CLI Quickstart

Dieser Leitfaden zeigt, wie du **Fluxibri** von der Kommandozeile aus nutzt. Er richtet sich an Entwickler, die erste Experimente mit dem Orchestrator und den Workern durchführen möchten.

## Voraussetzungen
- Python 3.11 (für 3.12 fehlt derzeit das `faiss-cpu`-Wheel)
- `poetry` installiert
- laufender `redis-server` (lokal oder im Netzwerk)

## Installation

```bash
poetry install
poetry run build-proto
```

> **Troubleshooting:** Wer Python 3.12 einsetzt, muss wegen des fehlenden
> `faiss-cpu`-Wheels auf die
> [Docker-Build-Schritte](../concepts/DeploymentSetup.md#containerisierung)
> ausweichen.

## Dienste starten

Um alle Kernkomponenten in einem Terminal zu starten, verwende:

```bash
poetry run fluxibri dev-up
```

`dev-up` nutzt standardmäßig die Datei `redis.conf` im Projektroot.
Möchtest du eine eigene Konfiguration verwenden, setze zuvor
`REDIS_CONF=/pfad/zu/redis.conf`.

Dadurch werden Orchestrator, Worker und Hilfsdienste im Hintergrund gestartet.

Zum Aufräumen der Docker-Umgebung steht das Kommando

```bash
poetry run fluxibri cleanup --force
```

bereit. Mit `--prune-volumes` werden auch verwaiste Volumes entfernt.
Das Kommando ruft intern `scripts/cleanup_env.py` auf und ist sinnvoll,
bevor du neue Images baust oder nach einem `git pull` neu startest.

## Erstes Prompt testen

In einem zweiten Terminal kannst du nun ein Prompt an den Orchestrator schicken und die Antwort tokenweise verfolgen:

```bash
poetry run python -m fluxibri.prompt_composer.cli "Hallo Welt"
```

Optional lässt sich das große Modell aktivieren:

```bash
poetry run python -m fluxibri.prompt_composer.cli "Schreibe einen Haiku" --big
```

Weitere Flags findest du mit:

```bash
poetry run python -m fluxibri.prompt_composer.cli --help
```

## Naming Workshop

Der Kreativ-Workshop demonstriert mehrere kleine Worker, die gemeinsam
Namensideen kommentieren.  Starte ihn einfach mit:

```bash
poetry run fluxibri workshop
```

Mit ``--stream`` werden die Antworten tokenweise ausgegeben.  Eine erweiterte
Variante samt Feedback-Logging kannst du über ``poetry run alpha-workshop``
ausprobieren. Führe die Befehle im Projekt-Wurzelverzeichnis aus, damit
``Marketing_Namensideen.md`` aus ``docs/business`` gefunden wird.
