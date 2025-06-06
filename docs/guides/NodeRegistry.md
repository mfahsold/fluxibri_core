---
title: Node Registry
summary: Verwaltung der Worker-Knoten im LAN.
updated: 2025-06-07
---

# Node Registry

Der Orchestrator lädt beim Start die Datei `infra/nodes.yaml` und hält dort
IP- sowie MAC-Adressen aller Worker fest. Über den gRPC-Service
`NodeRegistry` lassen sich Einträge hinzufügen und abfragen. Jedes
eingetragene Paar aus IP- und MAC-Adresse wird kurz validiert, um Tippfehler
zu vermeiden. Die YAML-Datei wird atomar überschrieben, sodass parallele
Tests im lokalen Netzwerk keine Race Conditions verursachen.

## gRPC API

- `RegisterNode` legt einen Knoten mit Namen, IP und MAC an.
- `ListNodes` gibt alle gespeicherten Einträge zurück.

Der Pfad kann über die Umgebungsvariable `NODES_FILE` angepasst werden.
