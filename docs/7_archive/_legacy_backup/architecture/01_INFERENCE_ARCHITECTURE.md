---
title: "Inferenz-Architektur: Duale Strategie"
summary: "Zentrale technische Beschreibung der dualen Inferenz-Architektur, die den stabilen KubeAI-Tier und den experimentellen Petals-Sharding-Tier kombiniert."
updated: 2025-11-07
---

## 1. Kernarchitektur: Eine Duale Strategie

Die Inferenz-Fähigkeiten von Fluxibri basieren auf einer dualen Architektur, die zwei spezialisierte Backends parallel betreibt. Dieser Ansatz bietet eine robuste Lösung, die sowohl Produktionsanforderungen als auch experimentelle Flexibilität abdeckt.

- **Produktions-Tier (KubeAI):** Ein hochverfügbares, Kubernetes-natives Backend, das für Stabilität, geringe Latenz und vorhersagbare Performance optimiert ist.
- **Experimenteller Tier (Petals):** Ein dezentrales Peer-to-Peer-Netzwerk, das das Ausführen sehr großer Sprachmodelle durch "Model Sharding" auf heterogener, energieeffizienter Hardware ermöglicht.

Ein übergeordneter **Orchestrator** leitet Anfragen basierend auf Modellverfügbarkeit, Priorität und Ressourcenanforderungen an das am besten geeignete Backend weiter.

## 2. Produktions-Tier: KubeAI auf K3s

### 2.1. Design und Zweck

Dieser Tier ist das Arbeitspferd für alle Standard-Inferenzanfragen. Er ist auf Zuverlässigkeit und einfache Verwaltung ausgelegt.

- **Technologie-Stack:**
  - **Container-Orchestrierung:** K3s (Leichtgewichtiges Kubernetes)
  - **LLM-Serving:** KubeAI Operator
  - **Deployment:** Helm-Charts für reproduzierbare Setups.
- **Hardware-Profil:** Ausgelegt für dedizierte, leistungsstarke Knoten (z.B. Laptops/Server mit potenzieller GPU-Beschleunigung), die eine ganze Inferenz-Pipeline autark bewältigen können.
- **Typische Workloads:** Interaktive Chat-Anwendungen, RAG-Pipelines, API-Anfragen mit geringer Latenzanforderung.

### 2.2. Datenfluss

1. Eine Anfrage trifft auf den OpenAI-kompatiblen API-Server.
2. Der Orchestrator identifiziert die Anfrage als "Produktions-Workload".
3. Die Anfrage wird an einen KubeAI-Service im K3s-Cluster weitergeleitet.
4. Ein KubeAI-Pod (Worker) verarbeitet die Anfrage und liefert das Ergebnis zurück.

## 3. Experimenteller Tier: Petals Peer-to-Peer Sharding

### 3.1. Design und Zweck

Dieser Tier ist für die "schweren" Aufgaben und für energiebewusste Szenarien konzipiert. Er ermöglicht das Ausführen von Modellen, die für einen einzelnen Knoten zu groß wären.

- **Technologie-Stack:**
  - **Core-Framework:** Petals
  - **Kommunikation:** Dezentrales Hash-Table (DHT) für die Peer-Verwaltung.
  - **Python-Umgebung:** Verwaltet durch `uv` für schnelle, reproduzierbare Setups.
- **Hardware-Profil:** Eine heterogene Flotte von Geräten (Raspberry Pis, Laptops, etc.), die im Verbund arbeiten. Jedes Gerät hält nur einen Teil des Modells ("Shards").
- **Typische Workloads:** Batch-Verarbeitung, Forschung, Ausführung von Foundation-Modellen, die nicht auf einzelne Geräte passen.

### 3.2. Datenfluss und Sharding-Konzept

1. Ein Client (oder der Orchestrator) möchte ein sehr großes Modell ausführen.
2. Die Anfrage wird an einen beliebigen Peer im Petals-"Swarm" gesendet.
3. Der erste Peer verarbeitet die ersten Layer des Modells und leitet den Zwischenzustand an den nächsten Peer weiter, der die nächsten Layer hält.
4. Dieser Prozess wiederholt sich, bis die Anfrage durch alle notwendigen Layer des Modells "gewandert" ist.
5. Der letzte Peer in der Kette sendet das finale Ergebnis an den Client zurück.

Dieses "kooperative" Inferenzverfahren ermöglicht eine massive Skalierung bei gleichzeitig geringem Energieverbrauch pro Knoten.

## 4. Idempotente Einrichtung der Worker

Das Hinzufügen neuer Knoten zu beiden Tiers ist durch idempotente Skripte automatisiert:

- **KubeAI:** Das `scripts/cluster/join_k3s_cluster.sh` Skript sorgt für ein zuverlässiges Onboarding von K3s-Workern.
- **Petals:** Das `scripts/petals/join_petals_swarm.sh` Skript konfiguriert einen neuen Petals-Peer, installiert die exakten Abhängigkeiten mit `uv` und verbindet ihn mit dem Swarm.

Diese Automatisierung ist entscheidend für die Skalierbarkeit und Wartbarkeit der gesamten Infrastruktur.
