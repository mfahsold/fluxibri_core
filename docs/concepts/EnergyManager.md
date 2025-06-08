---
title: Konzept: Energy Manager
summary: Erläutert den Energie-Manager und seine Hooks sowie die Auswahl des passenden Workers.
updated: 2025-06-07
---

# Energy Manager

The **Energy Manager** decides which LLM worker is active. It evaluates battery and PV data and classifies them into the modes `eco`, `balanced`, and `performance`. Sufficient solar power can even wake the large worker via Wake-on-LAN.

## Files

- `fluxibri/energy/manager.py` reads sensor data and categorizes them using thresholds.
- `fluxibri/energy/hooks.py` provides light helpers to query the current mode or wake a worker.

## Sensor Data and Thresholds

`manager.py` fetches metrics from `Settings.ENERGY_ENDPOINT`. Depending on the prefix, HTTP or MQTT is used. Expected JSON fields include `pv_w` (current PV output) and `battery_soc` (battery state). The classification is based on thresholds defined in `fluxibri.common.settings`:

- `ENG_ECO_THRESH` and `ENG_ECO_PV`
- `ENG_PERF_THRESH` and `ENG_PERF_PV`

If the SOC is below `ENG_ECO_THRESH` **or** the PV power is below `ENG_ECO_PV`, `eco` is returned. If both values exceed the performance thresholds, the mode is `performance`. Otherwise `balanced` applies.

## Hooks

`hooks.py` wraps small helpers:

- `current_mode()` forwards the mode from `get_energy_status()`.
- `wake_worker(ip, mac)` sends a magic packet via `send_magic_packet`.

## Flow

The following sequence diagram sketches how the energy status influences worker selection:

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

This process will be expanded in the future. Today the CLI already uses the return value of `get_energy_status()` and selects the large worker when in `performance` mode.
