---
title: "Battery Management System Integration"
updated: 2026-01-09
---

# Battery Management System Integration

**Zweck**: Integration von Batteriespeichern für optimiertes Energy-aware Scheduling

## Unterstützte Systeme

| System | Status | API | Dokumentation |
|--------|--------|-----|---------------|
| [Tesla Powerwall](./tesla-powerwall/) | 🔜 Geplant | Local API | [Docs](./tesla-powerwall/README.md) |
| [LG Chem RESU](./lg-chem/) | 🔜 Geplant | Via Inverter | [Docs](./lg-chem/README.md) |
| [BYD Battery-Box](./byd/) | 🔜 Geplant | ModBus | [Docs](./byd/README.md) |
| [Generic](./generic/) | 🔜 Geplant | MQTT/REST | [Docs](./generic/README.md) |

## Übersicht

Die Battery-Integration ermöglicht dem Energy-aware Scheduler:
- 🔋 **Ladezustand** (State of Charge) überwachen
- ⚡ **Lade-/Entlade-Leistung** optimieren
- 📊 **Kapazität** und Gesundheitszustand tracken
- 🎯 **Intelligente Workload-Planung** basierend auf Batteriezustand

## Architektur

```
┌─────────────────────────────────────────────────┐
│      Energy-aware Scheduler                      │
├─────────────────────────────────────────────────┤
│                                                  │
│  ┌──────────────────────────────────┐          │
│  │   Battery Monitoring Service     │          │
│  │   (Prometheus Exporter)          │          │
│  └──────────────┬───────────────────┘          │
│                 │                                │
│         ┌───────┼────────┬─────────┐           │
│         ▼       ▼        ▼         ▼           │
│    ┌────────┐ ┌────┐ ┌────┐ ┌──────┐         │
│    │ Tesla  │ │ LG │ │BYD │ │MQTT  │         │
│    │   API  │ │API │ │API │ │Bridge│         │
│    └────────┘ └────┘ └────┘ └──────┘         │
└─────────────────────────────────────────────────┘
```

## Quick Start

### 1. Welches System nutzt du?

```bash
# Tesla Powerwall
cd integrations/hardware/battery/tesla-powerwall/

# LG Chem RESU
cd integrations/hardware/battery/lg-chem/

# BYD Battery-Box
cd integrations/hardware/battery/byd/

# Generisch (MQTT/REST)
cd integrations/hardware/battery/generic/
```

### 2. Konfiguration

Beispiel Tesla Powerwall:

```yaml
# config/battery-tesla.yaml
battery:
  provider: tesla_powerwall
  ip: 192.168.1.100
  password: YOUR_PASSWORD
  poll_interval: 10s

  # Thresholds für Scheduling
  min_soc: 30        # Minimum State of Charge (30%)
  reserve_soc: 20    # Reserve für Notfälle (20%)
  max_discharge: 5000 # Max Entladeleistung in Watt
```

### 3. Deployment

```bash
# Kubernetes
kubectl apply -f manifests/battery-monitor.yaml

# Docker Compose
docker-compose -f compose/battery-monitor.yaml up -d
```

### 4. Verifikation

```bash
# Metriken prüfen
curl http://battery-monitor:9090/metrics

# Beispiel-Metriken:
# battery_soc_percent 85.5
# battery_power_watts -2500  # Negative = Entladung
# battery_capacity_kwh 13.5
# battery_health_percent 98.2
```

## Integration mit Energy-aware Scheduler

```yaml
# products/energy-scheduler/config.yaml
energy:
  sources:
    battery:
      enabled: true
      metrics_endpoint: http://battery-monitor:9090/metrics
      min_soc: 30           # Workloads pausieren bei <30%
      optimal_soc: 80       # Workloads priorisieren bei >80%
      max_discharge_rate: 5000  # Max 5kW Entladung
```

**Scheduling-Logik**:
- `battery_soc > optimal_soc`: Starte energieintensive Workloads
- `battery_soc < min_soc`: Pausiere nicht-kritische Workloads
- `solar + battery > workload_demand`: Nutze nur Eigenstrom

## Use Cases

### 1. Peak-Shaving
Vermeide Netzbezug während Spitzenlastzeiten:

```
06:00-10:00: Batterie laden mit Solarstrom
10:00-18:00: Workloads aus Solar + Batterie
18:00-22:00: Batterie schonen (Netzstrom teuer)
22:00-06:00: Batterie laden aus Netz (günstig)
```

### 2. Solar-Maximierung
Nutze überschüssigen Solarstrom für Workloads:

```
Solar > Verbrauch + Batterieladung?
  → Starte GPU-Workloads (Bildgenerierung, Training)
```

### 3. Notstrom-Reserve
Behalte Reserve für kritische Services:

```yaml
battery:
  reserve_soc: 20  # 20% Reserve
  critical_services:
    - openwebui      # Chat muss laufen
    - monitoring     # Monitoring muss laufen
  defer_services:
    - comfyui        # Bildgen kann warten
    - batch-jobs     # Batch-Jobs verschieben
```

## Metriken

Standard-Metriken für alle Battery-Integrations:

| Metrik | Typ | Beschreibung |
|--------|-----|--------------|
| `battery_soc_percent` | Gauge | Ladezustand in % (0-100) |
| `battery_power_watts` | Gauge | Aktuelle Leistung (+ = Laden, - = Entladen) |
| `battery_capacity_kwh` | Gauge | Nutzbare Kapazität in kWh |
| `battery_health_percent` | Gauge | Gesundheitszustand in % |
| `battery_cycles_total` | Counter | Anzahl Ladezyklen |
| `battery_temperature_celsius` | Gauge | Temperatur in °C |
| `battery_status` | Gauge | Status (0=offline, 1=standby, 2=charging, 3=discharging) |

## Sicherheit

### Wichtige Überlegungen

- ⚠️ **Tiefentladung vermeiden**: `min_soc` nie unter Herstellervorgabe
- ⚠️ **Zyklen schonen**: Intelligente Lade-/Entlade-Strategie
- ⚠️ **Temperatur überwachen**: Bei Überhitzung Workloads stoppen
- ⚠️ **Reserve einhalten**: Notstromfähigkeit sicherstellen

### Alarme konfigurieren

```yaml
# alertmanager-config.yaml
alerts:
  - name: battery_low
    expr: battery_soc_percent < 20
    action: pause_non_critical_workloads

  - name: battery_critical
    expr: battery_soc_percent < 10
    action: shutdown_all_ai_workloads

  - name: battery_overtemp
    expr: battery_temperature_celsius > 45
    action: emergency_shutdown
```

## Entwicklung

### Neue Integration hinzufügen

1. Verzeichnis erstellen:
   ```bash
   mkdir integrations/hardware/battery/neues-system/
   ```

2. Standard-Interface implementieren:
   - Prometheus Exporter
   - Standard-Metriken (siehe oben)
   - Health Checks
   - Config-Validation

3. Dokumentieren und testen

## Roadmap

- [ ] Tesla Powerwall Integration (Priorität 1)
- [ ] LG Chem RESU (via SolarEdge)
- [ ] BYD Battery-Box (ModBus)
- [ ] Generic MQTT Bridge
- [ ] Predictive Maintenance (ML-basiert)
- [ ] Multi-Battery Support
- [ ] Batterie-Degradation Tracking

## Kosten-Nutzen-Analyse

### Beispiel: Coworking Space

**Setup**:
- 10 kWp Solar
- 13.5 kWh Batterie (Tesla Powerwall)
- 2x GPU-Server (je 300W Last)

**Ohne Energy Scheduler**:
- 600W konstant = 14.4 kWh/Tag
- 30% Solar → 4.3 kWh
- 70% Netz → 10.1 kWh × 30ct = **3,03 €/Tag**

**Mit Energy Scheduler**:
- Workloads in Solarzei ten → 80% Solar
- Batterie-Pufferung → 15% Batterie
- Nur 5% Netz → 0.7 kWh × 30ct = **0,21 €/Tag**

**Einsparung**: 2,82 €/Tag = **1.030 €/Jahr** 🎉

## Support

- **Dokumentation**: [Energy Scheduler Docs](../../../products/energy-scheduler/docs/)
- **Forum**: https://community.fluxibri.org/energy-scheduler
- **GitHub**: https://github.com/fluxibri/fluxibri_core/issues

---

**Welches Batterie-System nutzt du?** Hilf uns, die richtige Integration zu priorisieren!
