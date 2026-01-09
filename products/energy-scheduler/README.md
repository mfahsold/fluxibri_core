---
title: "Fluxibri Energy-aware Scheduler"
updated: 2026-01-09
---

# Fluxibri Energy-aware Scheduler

**Unsere Eigenentwicklung für CO₂-optimierte KI-Workload-Verteilung**

## Überblick

Der Energy-aware Scheduler ist das Alleinstellungsmerkmal von Fluxibri. Er ermöglicht es, KI-Workloads intelligent auf Zeiten hoher Verfügbarkeit erneuerbarer Energien zu verschieben und so den CO₂-Fußabdruck dramatisch zu reduzieren.

## ☀️ Kernfunktionen

### 1. Solarstrom-Priorisierung
- Erkennt Zeiten hoher Solarstrom-Produktion
- Priorisiert nicht-zeitkritische Workloads während Solarspitzen
- Drosselt energieintensive Tasks bei niedriger Solarproduktion

### 2. Batterie-Integration
- Überwacht Batterieladezustand
- Optimiert Lade-/Entladezyklen
- Vermeidet Netzbezug während Spitzenlastzeiten

### 3. Workload-Klassifizierung
- **Zeitkritisch**: Sofortige Ausführung (Chat, Echtzeit-Inference)
- **Verzögerbar**: Ausführung bei günstiger Energiebilanz (Batch-Jobs, Modell-Training)
- **Flexibel**: Anpassbare Priorität je nach Energieverfügbarkeit

### 4. CO₂-Reporting
- Echtzeit-Dashboard für Energieverbrauch
- CO₂-Bilanz pro Workload
- Vergleich: Solar vs. Netz vs. Batterie

## 🏗️ Architektur

\`\`\`
┌─────────────────────────────────────────────────┐
│           Energy-aware Scheduler                 │
├─────────────────────────────────────────────────┤
│                                                  │
│  ┌──────────────┐      ┌──────────────┐        │
│  │   Energy     │      │   Workload   │        │
│  │   Monitor    │──────│  Classifier  │        │
│  └──────────────┘      └──────────────┘        │
│         │                     │                  │
│         ▼                     ▼                  │
│  ┌──────────────────────────────────┐          │
│  │    Scheduling Decision Engine    │          │
│  └──────────────────────────────────┘          │
│                   │                              │
└───────────────────┼──────────────────────────────┘
                    │
        ┌───────────┼───────────┐
        ▼           ▼           ▼
  ┌─────────┐ ┌─────────┐ ┌─────────┐
  │ Solar   │ │ Battery │ │  Grid   │
  │ Monitor │ │   BMS   │ │ Monitor │
  └─────────┘ └─────────┘ └─────────┘
\`\`\`

## 🔌 Integrationen

### Solaranlagen
- **SolarEdge** - via ModBus API
- **SMA Sunny Boy** - via Sunny Portal API
- **Fronius** - via JSON API
- **Generisch** - via MQTT/REST

### Batterie-Management-Systeme
- **Tesla Powerwall** - via lokale API
- **LG Chem RESU** - via SolarEdge
- **BYD Battery-Box** - via ModBus
- **Generisch** - via ModBus/REST/MQTT

### Stromnetze
- **EPEX Spot** - Strompreise in Echtzeit
- **Awattar** - Dynamische Tarife
- **Tibber** - Smart Charging API

Siehe [Integrations-Guide](./integrations/README.md) für Setup-Anleitungen.

## 📊 Dashboard

Das Energy-aware Scheduling Dashboard zeigt:

- **Aktueller Energiemix**: Solar / Batterie / Netz (Echtzeit)
- **Workload-Verteilung**: Zeitkritisch vs. Verzögerbar
- **CO₂-Einsparung**: Vergleich zu reinem Netzbetrieb
- **Prognose**: Solarproduktion & optimale Ausführungszeiten
- **Kosten**: Energiekosten pro Workload

![Energy Dashboard](./docs/assets/energy-dashboard-screenshot.png)

## 🚀 Schnellstart

### 1. Installation

Der Energy-aware Scheduler ist in allen Fluxibri-Installationen enthalten:

\`\`\`bash
# Teil der Standard-Installation
./scripts/deploy-fluxibri.sh --enable-energy-scheduler
\`\`\`

### 2. Konfiguration

\`\`\`yaml
# config/energy-scheduler.yaml
energy:
  sources:
    solar:
      enabled: true
      provider: solaredge
      api_endpoint: https://monitoringapi.solaredge.com
      site_id: YOUR_SITE_ID
      api_key: YOUR_API_KEY

    battery:
      enabled: true
      provider: tesla_powerwall
      ip: 192.168.1.100
      password: YOUR_PASSWORD

    grid:
      enabled: true
      provider: awattar
      region: DE

  scheduling:
    solar_priority_threshold: 0.7  # 70% solar = hohe Priorität
    battery_min_level: 0.3          # Min. 30% Batteriestand
    defer_non_critical_hours: 4     # Max. 4h Verzögerung
\`\`\`

### 3. Workload klassifizieren

Markieren Sie Workloads mit Labels:

\`\`\`yaml
# kubernetes-job.yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: model-training
  labels:
    fluxibri.energy/priority: deferrable
    fluxibri.energy/max-delay: 8h
spec:
  # ...
\`\`\`

Prioritäten:
- \`critical\` - Sofortige Ausführung
- \`high\` - Bevorzugt bei gutem Energiemix
- \`normal\` - Standard
- \`deferrable\` - Wartet auf optimale Energiebedingungen

## 📈 Einsparungspotenzial

Basierend auf Referenzinstallationen:

| Szenario | CO₂-Reduktion | Kosteneinsparung | Investition |
|----------|---------------|------------------|-------------|
| Klein (Coworking) | 40-60% | 200-400 €/Jahr | Solar: 5k-10k € |
| Mittel (FabLab) | 50-70% | 500-1000 €/Jahr | Solar: 10k-20k € |
| Groß (Bildung) | 60-80% | 1000-3000 €/Jahr | Solar: 20k-50k € |

*Annahme: 50% Eigenbedarf, Rest Einspeisung, 30ct/kWh Netzbezug, 8ct/kWh Einspeisung*

## 🛡️ Lizenzierung

Der Energy-aware Scheduler ist **proprietär**, aber:

- ✅ **Kostenfreie Nutzung** für alle Fluxibri-Installationen
- ✅ **Open Core Modell**: Basis-Funktionalität ist frei
- ✅ **Premium Features** (z.B. Multi-Site-Optimierung) optional kostenpflichtig

Siehe [Lizenz](./LICENSE.md) für Details.

## 📚 Dokumentation

- [Konzept & Architektur](./docs/architecture.md)
- [Integrations-Guide](./integrations/README.md)
- [API-Referenz](./docs/api-reference.md)
- [Best Practices](./docs/best-practices.md)
- [FAQ](./docs/faq.md)

## 💼 Kommerzielle Nutzung

Für kommerzielle Premium-Features kontaktieren Sie uns:
- **E-Mail**: sales@fluxibri.org
- **Telefon**: +49 (0) 123 456789

## Entwickelt mit ❤️ von Fluxibri

Der Energy-aware Scheduler ist unser Beitrag zu einer nachhaltigeren KI-Zukunft.
