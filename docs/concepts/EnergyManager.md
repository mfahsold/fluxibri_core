---
title: Konzept: Energy Manager
summary: Erläutert den Energie-Manager und seine Hooks sowie die Auswahl des passenden Workers.
updated: 2025-06-07
---

# Energy Manager

Der **Energy Manager** steuert, welcher LLM-Worker aktiv ist. Er wertet Batterie- und PV-Daten aus und unterteilt sie in die Modi `eco`, `balanced` und `performance`. Genügend Solarstrom kann sogar den großen Worker über Wake-on-LAN wecken.

## Dateien

- `fluxibri/energy/manager.py` liest Sensordaten und ordnet sie per Schwellwerten ein.
- `fluxibri/energy/hooks.py` stellt schlanke Helfer bereit, um den aktuellen Modus abzufragen oder einen Worker zu wecken.


## Sensordaten und Schwellenwerte

Die Datei `manager.py` ruft Metriken über `Settings.ENERGY_ENDPOINT` ab. Je nach Prefix werden HTTP oder MQTT genutzt. Erwartet werden JSON-Felder wie `pv_w` (aktuelle PV-Leistung) und `battery_soc` (Akkustand). Die Einstufung erfolgt über die Schwellenwerte aus `fluxibri.common.settings`:

- `ENG_ECO_THRESH` und `ENG_ECO_PV`
- `ENG_PERF_THRESH` und `ENG_PERF_PV`

Liegt der SOC unter `ENG_ECO_THRESH` **oder** die PV-Leistung unter `ENG_ECO_PV`, wird `eco` zurückgegeben. Sind beide Werte oberhalb der Performance-Schwellen, lautet der Modus `performance`. Ansonsten gilt `balanced`.

## Hooks

`hooks.py` kapselt kleine Helfer:

- `current_mode()` reicht den Modus von `get_energy_status()` durch.
- `wake_worker(ip, mac)` sendet ein Magic-Packet über `send_magic_packet`.

## Ablauf

Das folgende Sequenzdiagramm skizziert, wie der Energie-Status die Worker-Wahl beeinflusst:

```mermaid
sequenceDiagram
    participant C as Client
    participant O as Orchestrator
    participant E as EnergyManager
    participant S as Worker-S
    participant L as Worker-L

    C->>O: Generate(prompt)
    O->>E: get_energy_status()
    E-->>O: eco/balanced/performance
    alt performance
        O->>E: wake_worker(L)
        O->>L: job.big
    else eco or balanced
        O->>S: job.small
    end
```

Dieser Ablauf wird in Zukunft weiter ausgebaut. Bereits heute nutzt das CLI die Rückgabe von `get_energy_status()` und wählt bei `performance` den großen Worker.

