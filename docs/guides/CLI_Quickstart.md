# CLI Quickstart

Dieser Leitfaden zeigt, wie du **llm_local** von der Kommandozeile aus nutzt. Er richtet sich an Entwickler, die erste Experimente mit dem Orchestrator und den Workern durchführen möchten.

## Voraussetzungen
- Python 3.11+
- `poetry` installiert
- laufender `redis-server` (lokal oder im Netzwerk)

## Installation

```bash
poetry install
poetry run build-proto
```

## Dienste starten

Um alle Kernkomponenten in einem Terminal zu starten, verwende:

```bash
poetry run llm_local dev-up
```

`dev-up` nutzt standardmäßig die Datei `redis.conf` im Projektroot.
Möchtest du eine eigene Konfiguration verwenden, setze zuvor
`REDIS_CONF=/pfad/zu/redis.conf`.

Dadurch werden Orchestrator, Worker und Hilfsdienste im Hintergrund gestartet.

## Erstes Prompt testen

In einem zweiten Terminal kannst du nun ein Prompt an den Orchestrator schicken und die Antwort tokenweise verfolgen:

```bash
poetry run python -m llm_local.prompt_composer.cli "Hallo Welt"
```

Optional lässt sich das große Modell aktivieren:

```bash
poetry run python -m llm_local.prompt_composer.cli "Schreibe einen Haiku" --big
```

Weitere Flags findest du mit:

```bash
poetry run python -m llm_local.prompt_composer.cli --help
```

## Naming Workshop

Der Kreativ-Workshop demonstriert mehrere kleine Worker, die gemeinsam
Namensideen kommentieren.  Starte ihn einfach mit:

```bash
poetry run llm_local workshop
```

Mit ``--stream`` werden die Antworten tokenweise ausgegeben.  Eine erweiterte
Variante samt Feedback-Logging kannst du über ``poetry run alpha-workshop``
ausprobieren. Führe die Befehle im Projekt-Wurzelverzeichnis aus, damit
``MarketingIdeas.md`` aus ``docs/business`` gefunden wird.
