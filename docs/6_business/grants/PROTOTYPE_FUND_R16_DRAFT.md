---
title: "Prototype Fund Runde 16 - Antragsentwurf"
summary: "Entwurf für die Bewerbung beim Prototype Fund (Fokus: Energy Scheduler)"
updated: 2025-11-30
---

# Prototype Fund Runde 16: Fluxibri Energy Scheduler

**Status:** Entwurf (Draft)
**Fokus:** Green AI Infrastructure & Energy-Aware Scheduling
**Fördersumme:** bis zu 95.000 € (Team-Bewerbung)
**Laufzeit:** 6 Monate

---

## 1. Projektname
**Fluxibri Energy Scheduler**: Demokratisierung von nachhaltiger, lokaler KI-Infrastruktur.

## 2. Kurzbeschreibung (Elevator Pitch)
Fluxibri ermöglicht kleinen Organisationen (NGOs, FabLabs, Bildung), moderne KI-Modelle (LLMs) datensouverän und klimaneutral zu betreiben. Unsere Open-Source-Software verschiebt rechenintensive KI-Aufgaben automatisch in Zeitfenster, in denen lokale Solarenergie oder grüne Netzenergie verfügbar ist. Wir kombinieren existierende Cloud-Native-Standards (Kubernetes, KEDA) mit Smart-Home-Logik (Home Assistant), um "Green AI" von einem abstrakten Konzept zu einer installierbaren Realität zu machen.

## 3. Welches gesellschaftliche Problem löst ihr?
Der Energieverbrauch von KI explodiert. Gleichzeitig sind kleine, gemeinwohlorientierte Organisationen oft von der Nutzung moderner KI ausgeschlossen, weil:
1.  **Kosten:** Kommerzielle Cloud-APIs und 24/7-Serverbetrieb sind teuer.
2.  **Nachhaltigkeit:** Der CO2-Fußabdruck von KI-Infrastruktur ist oft intransparent und hoch.
3.  **Komplexität:** Es fehlt an einfachen Tools, um "überschüssigen" Solarstrom für nützliche Rechenarbeit zu nutzen, statt ihn billig einzuspeisen oder abzuregeln.

Es droht ein "AI Divide", bei dem nur finanzstarke Akteure von KI profitieren, während die ökologischen Kosten vergesellschaftet werden.

## 4. Wie wollt ihr das Problem lösen? (Technische Umsetzung)
Wir entwickeln den **Fluxibri Energy Scheduler**, ein Open-Source-Modul für Kubernetes-Cluster auf heterogener Hardware (z.B. Raspberry Pi + gebrauchte Gaming-GPUs).

**Kernfunktionen:**
*   **Solar-Aware Scaling:** KI-Worker skalieren automatisch basierend auf lokalen Sensordaten (z.B. Home Assistant: "Solarüberschuss > 500W"). Ein technischer Proof-of-Concept (PoC) mittels KEDA Metrics API existiert bereits.
*   **Eco-Mode:** Nicht-kritische Workloads werden pausiert, wenn der Strom "schmutzig" oder die Batterie leer ist.
*   **Hardware-Recycling:** Optimierung für Consumer-Hardware (NVIDIA RTX 3090/4090), um Elektroschrott zu vermeiden (statt neuer A100 Server).

**Architektur (Open Source Stack):**
*   **Observability:** Nutzung von *Kepler* (CNCF) zur präzisen Energiemessung auf Pod-Ebene.
*   **Decision:** Nutzung von *KEDA* (Kubernetes Event-driven Autoscaling) zur Anbindung an Smart-Home-APIs.
*   **Optimization:** Integration von *Zeus* (ml.energy) zur dynamischen Anpassung von GPU-Power-Limits für maximale Effizienz (Tokens/Watt).

Das Projekt liefert keine "neue" KI, sondern die fehlende **Infrastruktur-Schicht**, um KI nachhaltig zu betreiben.

## 5. Wen wollt ihr erreichen? (Zielgruppe)
1.  **FabLabs & Makerspaces:** Haben oft Solaranlagen, IT-Wissen und Bedarf an KI für Mitglieder.
2.  **NGOs & Vereine:** Wollen KI nutzen (z.B. für Dokumentenanalyse), müssen aber streng auf Kosten und Datenschutz achten.
3.  **Bildungseinrichtungen:** Schulen/Unis, die "Green IT" praktisch lehren wollen.

## 6. Umsetzungsplan (Meilensteine für 6 Monate)

*   **Monat 1-2: Prototyping & Integration**
    *   Integration von Kepler und Home Assistant in den Fluxibri-Stack.
    *   Entwicklung des KEDA "Solar-Scalers".
*   **Monat 3-4: Optimierung & UX**
    *   Implementierung des "Eco-Mode" Toggles im User Interface.
    *   Integration von Zeus für GPU-Power-Capping.
*   **Monat 5-6: Dokumentation & Pilotierung**
    *   Erstellung von "Blueprints" für typische Hardware-Setups (z.B. "Solar-AI-Box").
    *   Validierung in einem Partner-FabLab.
    *   Veröffentlichung als "One-Click-Install" Helm Chart.

## 7. Warum Open Source?
Klimaschutz und digitale Souveränität sind globale Herausforderungen, die nicht durch proprietäre Silos gelöst werden können. Durch die Veröffentlichung unter Apache 2.0 ermöglichen wir:
*   **Transparenz:** Jeder kann nachprüfen, ob die "Green AI" Behauptungen stimmen.
*   **Adaption:** Andere Projekte können unseren Scheduler nutzen, um ihre eigene Infrastruktur grüner zu machen.
*   **Community:** Wir bauen auf Giganten (Kubernetes, Prometheus, Home Assistant) auf und geben unsere spezialisierten Anpassungen zurück.
