---
title: "Duale Inferenz-Backend-Strategie"
summary: "Architekturüberblick über den parallelen Betrieb eines stabilen KubeAI-Produktionstiers und eines experimentellen, energiebewussten Petals-Sharding-Tiers."
updated: 2025-11-07
---

## 1. Übersicht

Unsere Inferenz-Architektur basiert auf einer dualen Strategie, die zwei unabhängige, aber komplementäre Backends nutzt. Dieser Ansatz ermöglicht es uns, gleichzeitig maximale Stabilität für produktive Workloads und hohe Flexibilität für experimentelle, energieeffiziente Anwendungsfälle zu gewährleisten.

- **Produktions-Tier:** Ein auf **KubeAI** basierendes, robustes und hochverfügbares Backend für Standard-Inferenzaufgaben.
- **Experimenteller Tier:** Ein auf **Petals** basierendes, dezentrales Backend, das energiebewusstes Model-Sharding über eine heterogene Flotte von Geräten ermöglicht.

## 2. Produktions-Tier: KubeAI

### 2.1. Zweck und Ziele

Der KubeAI-Tier ist für alle kritischen und latenzempfindlichen Inferenz-Workloads zuständig. Er dient als verlässliche Grundlage für unsere Kernanwendungen.

- **Stabilität:** Bietet eine vorhersagbare und stabile Performance.
- **Einfachheit:** Nutzt Standard-Kubernetes-Konzepte und ist einfach zu verwalten.
- **Skalierbarkeit:** Kann bei Bedarf durch Hinzufügen dedizierter, leistungsstarker Knoten skaliert werden.

### 2.2. Architektur

- **Orchestrierung:** KubeAI-Operator auf einem K3s-Cluster.
- **Hardware:** Dedizierte, leistungsstarke Knoten (z.B. ThinkPad mit potenzieller GPU-Nutzung).
- **Modelle:** Standardisierte, quantisierte Modelle, die effizient auf einem einzelnen Knoten laufen können.

## 3. Experimenteller Tier: Petals Sharding

### 3.1. Zweck und Ziele

Der Petals-Tier ist unsere Innovationsplattform. Er ermöglicht es uns, sehr große Sprachmodelle auszuführen, indem die Last auf viele kleine, energieeffiziente Geräte verteilt wird.

- **Energieeffizienz:** Optimiert für den Betrieb auf Low-Power-Hardware wie Raspberry Pis.
- **Ressourcennutzung:** Nutzt die kollektive Leistung ungenutzter oder heterogener Geräte im Netzwerk.
- **Flexibilität:** Ermöglicht das Experimentieren mit modernsten, sehr großen Modellen, die auf einem einzelnen Gerät nicht laufen würden.

### 3.2. Architektur

- **Orchestrierung:** Dezentrales, Peer-to-Peer-Netzwerk ("Swarm"), das von Petals selbst verwaltet wird.
- **Hardware:** Eine heterogene Flotte von Geräten, einschließlich Raspberry Pis und Laptops im CPU-Modus.
- **Modelle:** Große Modelle (z.B. Llama-2-7b und größer) werden in "Layer" zerlegt und auf die verschiedenen Peers im Swarm verteilt. Ein Client sendet eine Anfrage an den Swarm, und die Anfrage "wandert" von Peer zu Peer, um die verschiedenen Layer des Modells zu durchlaufen.

## 4. Zusammenspiel und Routing

Die beiden Tiers arbeiten parallel. Eine übergeordnete Routing-Logik (zukünftige Implementierung im Orchestrator) wird entscheiden, welches Backend für eine bestimmte Anfrage am besten geeignet ist.

**Beispielhafte Routing-Regeln:**

- Anfrage erfordert hohe Stabilität und geringe Latenz -> **KubeAI-Tier**
- Anfrage betrifft ein sehr großes Modell, das nur im Sharding-Modus verfügbar ist -> **Petals-Tier**
- Anfrage hat niedrige Priorität und kann energieeffizient im Hintergrund verarbeitet werden -> **Petals-Tier**

Dieser duale Ansatz gibt uns die Freiheit, neue Technologien zu erproben, ohne die Stabilität unserer Kerninfrastruktur zu gefährden.
