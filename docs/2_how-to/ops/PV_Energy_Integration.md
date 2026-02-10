---
title: "PV + Battery Integration (Energy Signals)"
summary: Wire PV inverters and batteries into Fluxibri’s energy telemetry so scheduling can react to green power and node availability.
updated: 2025-12-16
---

# PV + Battery Integration (Energy Signals)

This guide shows how to feed solar/battery/grid price signals into Fluxibri so workloads can steer toward green/available power. It uses the built-in energy telemetry (Honey Badger path) consumed by the API server and the scheduler components under `products/energy-scheduler/core/energy`.

## What you need

- PV inverter and (optional) battery that expose metrics (Modbus TCP/MQTT/REST/HTTP JSON).
- Grid price feed (e.g., ElectricityMaps/WattTime) or local tariff API.
- A lightweight exporter that normalizes signals to an HTTP JSON endpoint reachable from the cluster.

## Signal contract (HTTP JSON)

The metrics fetcher expects a JSON object; keys are configurable via env vars. Defaults it looks for:

- Solar power (W): `pv_w`, `solar_generation_w`, `generation_w`, `pv_power_w`
- Battery state (%): `battery_soc`, `battery_percent`, `soc`, `battery_state_percent`
- Battery available energy (kWh/mWh): `battery_available_mwh`, `battery_available_kwh`, `battery_energy_mwh`, `battery_energy_kwh`
- Price (€/kWh or cents): `price_eur_kwh`, `eur_per_kwh`, `electricity_price_eur_kwh`

Example JSON:

```json
{
  "pv_w": 2850,
  "battery_percent": 76.5,
  "battery_available_kwh": 6.2,
  "price_cents": 24.1
}
```

## Configure Fluxibri

Set these env vars (or config keys) for the API server / energy telemetry:

- `ENERGY_TELEMETRY_ENABLED=true`
- `ENERGY_ENDPOINT=http://your-exporter.local:9100/energy` (REST JSON as above)
- `ENERGY_ENDPOINT_TOKEN` or `ENERGY_ENDPOINT_USERNAME` / `ENERGY_ENDPOINT_PASSWORD` if you need auth
- `ENERGY_PRICE_KEY` etc. to override default keys (comma-separated), e.g. `ENERGY_PRICE_KEY=price_cents`
- `ENG_TARIFF_URL` if you use a separate grid price API
- `ENERGY_TELEMETRY_INTERVAL=5s` (poll interval)
- `ENERGY_TELEMETRY_HTTP_TIMEOUT=3s` (per request)
- `ENERGY_TELEMETRY_CACHE=5s` (cache window)

Optional: accept signals from upstream proxies by headers (handled by `HTTPHeaderParser`):

- `X-Energy-Solar`: JSON with `generation_w`
- `X-Energy-Battery`: JSON with `percent`, `available_mwh`
- `X-Energy-Price`: JSON with `eur_kwh`
- `X-Energy-Budget`, `X-Energy-Budget-Mode`, `X-Energy-Tier` for manual overrides

## Lightweight exporter examples

- **Node-RED/Telegraf:** Poll inverter via Modbus TCP, map fields to the JSON contract, expose via `http_listener_v2`.
- **Python snippet (requests + flask):**

```python
from flask import Flask, jsonify
import requests

app = Flask(__name__)

@app.get("/energy")
def energy():
    # Replace with real inverter API calls
    solar_w = read_modbus_solar_w()
    batt_pct, batt_kwh = read_battery()
    price_cents = fetch_grid_price_cents()
    return jsonify({
        "pv_w": solar_w,
        "battery_percent": batt_pct,
        "battery_available_kwh": batt_kwh,
        "price_cents": price_cents
    })
```

Keep the endpoint on a stable host accessible from the cluster; secure it with token/basic auth if exposed beyond the LAN.

## Verify signals

1. Enable telemetry and restart the API server.
2. Call `GET /api/v1/energy/status` or `GET /api/v1/energy/stream` (SSE) to see live `solar_generation_w`, `battery_percent`, `battery_available_mwh`, `electricity_price_eur_kwh`.
3. Check API server logs for `energy telemetry running in stub mode` — if you see this, your endpoint/config is missing or failing.

## Scheduling implications (roadmap)

- Telemetry feeds the energy-aware components; upcoming Honey Badger + scheduler work will:
  - Annotate nodes with energy cost/availability.
  - Steer Big-tier jobs to GPUs when power is available; scale-to-zero otherwise.
  - Delay batch jobs to green windows (grid intensity, solar/battery state).
- To prepare: keep signals fresh (<10s), ensure exporters survive inverter/battery hiccups, and label nodes with hardware capabilities to let the scheduler respond to dynamic join/leave.

## Troubleshooting

- Exporter reachable? `curl $ENERGY_ENDPOINT` from inside the cluster.
- Auth correct? Test with `curl -H "Authorization: Bearer $TOKEN"` if set.
- Keys wrong? Override `ENERGY_*_KEY` vars to match your JSON.
- Price zeros? If your inverter doesn’t expose price, set `ENG_TARIFF_URL` to a grid API.
