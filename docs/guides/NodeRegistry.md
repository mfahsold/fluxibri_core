---
title: Node Registry
summary: Verwaltung der Worker-Knoten im LAN.
updated: 2025-06-07
---

> **Note**: English is the main project language. This guide is still in German and awaits translation. Contributions are welcome.
# Node Registry

Der Orchestrator lädt beim Start die Datei `infra/nodes.yaml` und hält dort
IP- sowie MAC-Adressen aller Worker fest. Über den gRPC-Service
`NodeRegistry` lassen sich Einträge hinzufügen und abfragen. Jedes
eingetragene Paar aus IP- und MAC-Adresse wird kurz validiert, um Tippfehler
zu vermeiden. Die YAML-Datei wird atomar überschrieben, sodass parallele
Tests im lokalen Netzwerk keine Race Conditions verursachen.

Ein Ausschnitt der Datei zeigt das erwartete Format:

```yaml
worker_small:
  ip: 192.168.1.20
  mac: "00:11:22:33:44:55"
worker_big:
  ip: 192.168.1.21
  mac: "66:77:88:99:AA:BB"
```

## gRPC API

- `RegisterNode` legt einen Knoten mit Namen, IP und MAC an.
- `ListNodes` gibt alle gespeicherten Einträge zurück.

Der Pfad kann über die Umgebungsvariable `NODES_FILE` angepasst werden, z.B. in der `.env`:

```bash
NODES_FILE=/home/user/custom_nodes.yaml
```

Ein kurzer Aufruf mit `grpcurl` registriert einen Knoten und listet ihn anschließend:

```bash
grpcurl -plaintext -d '{"name":"worker_small","ip":"192.168.1.20","mac":"00:11:22:33:44:55"}' \
  localhost:50051 fluxibri.orchestrator.NodeRegistry/RegisterNode
grpcurl -plaintext localhost:50051 fluxibri.orchestrator.NodeRegistry/ListNodes
```
