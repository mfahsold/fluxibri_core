---
title: Backchannel How-To
summary: Erklärt den optionalen Backchannel, über den Worker während einer Antwort Zusatzkontext nachladen.
updated: 2025-06-07
---

# Backchannel How-To

Dieser Leitfaden erklärt, wie der optionale **Backchannel** funktioniert.
Er erlaubt es den Workern, während einer laufenden Antwort zusätzliche
Kontext-Snippets nachzuladen.

## Redis-Channel

Der Orchestrator hört auf dem Pub/Sub-Kanal `backchannel.requests`. Dorthin können Services JSON-Nachrichten schicken, etwa:

```json
{"job_id": "123", "query_text": "aktueller Kontext", "top_k": 2}
```

Jede Nachricht enthält die Job-ID, den Suchtext und optional `top_k`.
Der Orchestrator wertet die Anfrage aus und streamt das Ergebnis zurück.

## BackchannelService RPC

In [proto/fluxibri/orchestrator/grpc_api.proto](../../proto/fluxibri/orchestrator/grpc_api.proto) ist der Dienst definiert:

```proto
service BackchannelService {
  rpc Backchannel(stream BackchannelRequest)
      returns (stream BackchannelResponse);
}
```

`BackchannelRequest` und `BackchannelResponse` beinhalten jeweils `job_id`, den Suchtext und die gefundenen Dokumente.

## Worker-Integration

Ein Worker aktiviert den Backchannel über die Einstellung `ENABLE_BACKCHANNEL`.
Beim Start öffnet er einen gRPC-Stream, sendet eine "init"-Nachricht und wartet
auf Antworten. Weitere Kontextanfragen veröffentlicht der Worker über den
Redis-Kanal `backchannel.requests` (siehe `send_backchannel_request`). Der
Orchestrator ruft den Retriever auf, streamt die Treffer zurück und der Worker
legt jedes Paket unter `ctx:<job_id>` in Redis ab. Laufende Prompts können die
Snippets so dynamisch nachladen.

Vor dem ersten Aufruf sollte der Worker `wait_for_backchannel()` nutzen, um
zu prüfen, dass der Hintergrund-Thread bereit ist.

### Ablauf
1. Worker startet den gRPC-Stream und sendet `init`.
2. Zusätzliche Kontextanfragen veröffentlicht der Worker via `send_backchannel_request` auf `backchannel.requests`.
3. `BackchannelService` zieht die Anfrage aus Redis, führt einen Retrieval-Schritt aus und überträgt die Dokumente über den Stream.
4. Der Worker legt die empfangenen Snippets unter `ctx:<job_id>` ab, sodass der Prompt sie einlesen kann.

