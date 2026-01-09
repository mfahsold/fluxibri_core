---
title: "Solar Integration for Energy-aware Scheduler"
updated: 2026-01-09
---

# Solar Integration for Energy-aware Scheduler

**Zweck**: Integration von Solaranlagen für das Energy-aware Scheduling

## Unterstützte Systeme

| Hersteller | Status | API | Dokumentation |
|------------|--------|-----|---------------|
| [SolarEdge](./solaredge/) | 🔜 Geplant | REST/ModBus | [Docs](./solaredge/README.md) |
| [SMA Sunny Boy](./sma/) | 🔜 Geplant | Sunny Portal API | [Docs](./sma/README.md) |
| [Fronius](./fronius/) | 🔜 Geplant | JSON API | [Docs](./fronius/README.md) |
| [Generic](./generic/) | 🔜 Geplant | MQTT/REST | [Docs](./generic/README.md) |

## Übersicht

Die Solar-Integration ermöglicht dem Energy-aware Scheduler:
- ☀️ **Aktuelle Produktionsdaten** abrufen
- 📊 **Prognosen** für Solarstrom-Produktion
- ⚡ **Workload-Priorisierung** bei hoher Solarproduktion
- 📈 **Historische Daten** für ML-basierte Optimierung

## Architektur

```
┌─────────────────────────────────────────────────┐
│      Energy-aware Scheduler                      │
├─────────────────────────────────────────────────┤
│                                                  │
│  ┌──────────────────────────────────┐          │
│  │   Solar Data Collector           │          │
│  │   (Prometheus Exporter)          │          │
│  └──────────────┬───────────────────┘          │
│                 │                                │
│         ┌───────┼────────┬─────────┐           │
│         ▼       ▼        ▼         ▼           │
│    ┌────────┐ ┌────┐ ┌────────┐ ┌──────┐     │
│    │SolarEdge│ │SMA │ │Fronius│ │MQTT  │     │
│    │  API   │ │API │ │  API  │ │Bridge│     │
│    └────────┘ └────┘ └────────┘ └──────┘     │
└─────────────────────────────────────────────────┘
```

## Quick Start

### 1. Welches System nutzt du?

Wähle dein Solar-System:

```bash
# SolarEdge
cd integrations/hardware/solar/solaredge/

# SMA Sunny Boy
cd integrations/hardware/solar/sma/

# Fronius
cd integrations/hardware/solar/fronius/

# Generisch (MQTT/REST)
cd integrations/hardware/solar/generic/
```

### 2. Konfiguration

Jedes System hat eine eigene Konfiguration. Beispiel SolarEdge:

```yaml
# config/solar-solaredge.yaml
solar:
  provider: solaredge
  api_endpoint: https://monitoringapi.solaredge.com
  site_id: YOUR_SITE_ID
  api_key: YOUR_API_KEY
  poll_interval: 5m
```

### 3. Deployment

```bash
# Kubernetes Deployment
kubectl apply -f manifests/solar-exporter.yaml

# Docker Compose
docker-compose -f compose/solar-exporter.yaml up -d
```

### 4. Verifikation

```bash
# Metriken prüfen
curl http://solar-exporter:9090/metrics

# Beispiel-Metriken:
# solar_power_watts 5420
# solar_energy_today_kwh 23.4
# solar_energy_total_kwh 12450.8
```

## Integration mit Energy-aware Scheduler

Der Energy-aware Scheduler nutzt diese Metriken:

```yaml
# products/energy-scheduler/config.yaml
energy:
  sources:
    solar:
      enabled: true
      metrics_endpoint: http://solar-exporter:9090/metrics
      threshold_high: 0.7    # 70% der Max-Leistung
      threshold_low: 0.3     # 30% der Max-Leistung
```

**Scheduling-Logik**:
- `solar_power > threshold_high`: Priorisiere energieintensive Workloads
- `solar_power < threshold_low`: Drossele nicht-kritische Workloads

## Metriken

Alle Solar-Integrations exportieren diese Standard-Metriken:

| Metrik | Typ | Beschreibung |
|--------|-----|--------------|
| `solar_power_watts` | Gauge | Aktuelle Leistung in Watt |
| `solar_energy_today_kwh` | Counter | Heute produzierte Energie |
| `solar_energy_total_kwh` | Counter | Gesamt produzierte Energie |
| `solar_efficiency_percent` | Gauge | Wirkungsgrad der Anlage |
| `solar_status` | Gauge | Status (0=offline, 1=online) |

## Entwicklung

### Neue Integration hinzufügen

1. Verzeichnis erstellen:
   ```bash
   mkdir integrations/hardware/solar/neuer-hersteller/
   cd integrations/hardware/solar/neuer-hersteller/
   ```

2. Files erstellen:
   - `README.md` - Dokumentation
   - `exporter.py` oder `exporter.go` - Prometheus Exporter
   - `manifests/` - Kubernetes Manifests
   - `config.example.yaml` - Konfigurations-Template

3. Standard-Metriken implementieren (siehe oben)

4. Testen und dokumentieren

## Roadmap

- [ ] SolarEdge Integration (Priorität 1)
- [ ] SMA Sunny Boy Integration
- [ ] Fronius Integration
- [ ] Generic MQTT Bridge
- [ ] Prognose-API (basierend auf Wetterdaten)
- [ ] ML-Modell für Produktions-Prognose
- [ ] Multi-Wechselrichter Support

## Support

- **Dokumentation**: [Energy Scheduler Docs](../../../products/energy-scheduler/docs/)
- **Forum**: https://community.fluxibri.org/energy-scheduler
- **GitHub**: https://github.com/fluxibri/fluxibri_core/issues

---

**Welche Solar-Anlage nutzt du?** Erstelle ein Issue mit den Details, damit wir die passende Integration priorisieren können!
