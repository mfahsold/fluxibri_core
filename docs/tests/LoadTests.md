---
title: Load-Tests mit Locust
summary: Anleitung zum Durchführen von Load-Tests auf der gRPC-Schnittstelle mit Locust.
updated: 2025-06-06
---

# Load-Tests mit Locust

Dieser Leitfaden zeigt, wie die gRPC-Schnittstelle des Orchestrators mit **Locust** unter Last getestet wird. Das Skript `loadtests/locustfile.py` simuliert mehrere Nutzer, die `GenerateStream` aufrufen.

## Vorbereitung

Stelle sicher, dass die Entwicklungsabhängigkeiten installiert sind und der Orchestrator läuft:

```bash
poetry install --with dev
poetry run build-proto
poetry run fluxibri dev-up
```

## Locust starten


Für lokale Hardware ohne große GPU empfiehlt es sich, mit wenigen Nutzern zu starten:

```bash
poetry run locust -f loadtests/locustfile.py --headless -u 5 -r 2 -t 30s
```

Damit bleibt die CPU-Auslastung moderat und du erhältst trotzdem erste Latenzwerte.

Bei Bedarf kannst du `-u` und `-r` erhöhen, um die Last schrittweise zu steigern:

```bash
poetry run locust -f loadtests/locustfile.py --headless -u 50 -r 50 -t 1m
```

Falls der Orchestrator auf einer anderen Adresse erreichbar ist, kannst du `GRPC_HOST` und `GRPC_PORT` setzen:

```bash
GRPC_HOST=192.168.2.20 GRPC_PORT=50051 \
  poetry run locust -f loadtests/locustfile.py --headless -u 5 -r 2 -t 30s
```
Nach dem Lauf meldet Locust die p95-Latenz und den Speicherverbrauch des Testprozesses.

## Automatisierte Tests

Der Workflow `.github/workflows/nightly-loadtest.yml` startet jeden Nacht einen kurzen Testlauf und nutzt dafür das gleiche Skript.
