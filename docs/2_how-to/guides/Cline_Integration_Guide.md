---
title: "Cline Integration Guide"
updated: 2026-01-09
---

# Cline Integration Guide

*Cline greets Fluxibri; we provide the hand shake.*

This guide shows how to invoke Fluxibri from
[Cline](https://github.com/cline/cline) using the REST API or the
optional CLI bridge. Follow these steps to keep session memory aligned
with Fluxibri's JSONL logs and Redis-backed context store.

# # 1. REST entry point

The API server exposes an OpenAI-compatible chat endpoint:

    POST http://localhost:8100/v1/chat/completions
    Content-Type: application/json

Minimal request body:

``` json
{
  "conversation_id": "cline-session-1",
  "messages": [
    { "role": "system", "content": "You are Fluxibri" },
    { "role": "user", "content": "Summarise the latest log entries" }
  ]
}
```

Important details:

-   `conversation_id` maps to Fluxibri's session memory. All follow-up
    turns should reuse the same value.
-   Responses return `choices[0].message.content` (assistant answer).
    When streaming you receive SSE payloads identical zu OpenAI.
-   Redis chat memory is stored under `chat:<conversation_id>:msgs`.
    Session snippets are merged with Warp-Core focus sentences before
    each turn.
-   JSONL transcripts live unter `~/.fluxibri/chat/<session>.jsonl`,
    written whenever du `fluxibri ask --session` nutzt oder den
    REST-Endpunkt mit `conversation_id` bedienst.

# ## Cline configuration snippet

In `cline.config.json` you can add:

``` json
{
  "models": {
    "fluxibri": {
      "type": "openai-compatible",
      "baseUrl": "http://localhost:8100/v1",
      "apiKey": "dummy",
      "chatCompletionsPath": "/chat/completions",
      "defaultModel": "fluxibri-local"
    }
  },
  "defaultModel": "fluxibri"
}
```

Cline passes all prompts to `/v1/chat/completions`. Ensure the API
server runs (`./fluxibri api chat --stream`).

# # 2. CLI bridge (optional)

Für lokale Shells oder Cline's `command`-Tool bietet Fluxibri jetzt
einen nativen Befehl:

``` bash
echo "Diagnose the last deployment" | fluxibri cline bridge --session ops-2025
```

Wichtige Flags:

-   `--session ID` (Standard `cline-default`)
-   `--history/--no-history` -- JSONL-Verlauf vorab auf stderr drucken
-   `--docs/--no-docs` -- die aktuell genutzten Snippets auf stderr
    anzeigen

Der Befehl nutzt dieselbe gRPC-Anbindung wie `fluxibri ask`, schreibt
die JSONL-Logs unter `~/.fluxibri/chat/<ID>.jsonl` und respektiert die
Redis-Session-Memory-Einstellungen.

# # 3. Operational tips

-   **Logs & memory**: JSONL traces sind leichtgewichtig; für
    tiefergehende Session-Vektoren bitte Backlog-Eintrag `MEM-02`
    beachten.
-   **TLS**: Falls Cline remote läuft, setze `API_PORT` und optional
    TLS-Proxy (`nginx` o.ä.).
-   **Monitoring**:
    `curl -s localhost:8000/metrics | rg 'session_memory'` zeigt
    eingelagerte Sätze, `... | rg 'worker_claim'` überwacht die
    Redis-Reclaim-Metriken.

# # 4. Next steps

-   Automatisiere Tests: `fluxibri cline bridge` in CI gegen
    Sample-Prompts laufen lassen.
-   Für produktive Cline-Anbindungen Secrets verwalten
    (`cline.config.json` außerhalb des Repos, Proxy Auth).
-   Sobald Cline die REST-Integration nutzt, kannst du Warp-Core
    Verfeinerungen (ephemere Vektor-Shards etc.) wieder priorisieren.

Takeaway: Ein gültiger `conversation_id` + der REST/CLI-Baustein
reichen, damit Cline sauber Sessions mit Fluxibri führt.
