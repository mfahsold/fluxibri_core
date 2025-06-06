---
title: Backchannel How-To
summary: Erklärt den optionalen Backchannel, über den Worker während einer Antwort Zusatzkontext nachladen.
updated: 2025-06-06
---

# Backchannel How-To

Dieser Leitfaden erklärt, wie der optionale **Backchannel** funktioniert. Er erlaubt es den Workern, während einer laufenden Antwort zusätzliche Kontext-Snippets nachzuladen.

## Redis-Channel

Der Orchestrator hört auf dem Pub/Sub-Kanal `backchannel.requests`. Dorthin können Services JSON-Nachrichten schicken, etwa:

```json
{"job_id": "123", "query_text": "aktueller Kontext", "top_k": 2}
```

Jede Nachricht trägt die Job-ID, den Suchtext und optional `top_k`. Der Orchestrator wertet die Anfrage aus und streamt das Ergebnis zurück.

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

Ein Worker aktiviert den Backchannel mit der Einstellung `ENABLE_BACKCHANNEL`. Beim Start wird ein gRPC-Stream geöffnet und per "init"-Nachricht initialisiert. Alle eingehenden `BackchannelResponse`-Pakete werden anschließend unter `ctx:<job_id>` in Redis abgelegt. So kann ein laufender Prompt die neuen Snippets später einlesen.

