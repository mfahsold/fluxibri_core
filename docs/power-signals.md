---
title: Connect a solar meter and battery to Powergate
description: Send solar production, household load and battery readings to Fluxibri. See how Powergate calculates surplus for local AI inference.
updated: 2026-12-29
search:
  boost: 1.3
---

<a id="power-signals"></a>

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Energy</div>

# Connect a solar meter to Powergate

Send solar production, household load and battery readings to Fluxibri. See how Powergate calculates surplus for local AI inference.

</div>

A solar meter or inverter can tell Fluxibri how much power the panels
produce, how much the home draws and whether the battery is charging.
Powergate uses those readings to decide which local requests can run.
[Switch from the simulator to your inverter](guide.md#connect-the-inverter)

The meter integration supplies one JSON object over HTTP GET. The fields below
also work with a local exporter such as a script that reads your inverter.

## Contract

```json
{
  "pv_w": 412,
  "load_w": 130,
  "battery_soc": 68,
  "battery_charge_w": 40,
  "price_eur_kwh": 0.28
}
```

Only `pv_w` is required; every other key falls back to a default (0 W battery
charge, 120 W house load, 0 % battery, no price). These aliases are accepted:

| Field | Keys |
|---|---|
| production | `pv_w`, `solar_generation_w`, `generation_w`, `pv_power_w` |
| house load | `load_w`, `house_load_w`, `consumption_w` |
| battery | `battery_soc`, `battery_percent`, `soc`, `battery_state_percent` |
| battery charging | `battery_charge_w`, `battery_charging_w` |
| price | `price_eur_kwh`, `eur_per_kwh`, `electricity_price_eur_kwh`, or `price_cents` |
| renewable grid share (v2, optional) | `grid_renewable_pct`, `renewable_share_pct`, `green_grid_pct` |
| grid carbon intensity (v2, optional) | `grid_co2_g_kwh`, `co2_g_kwh`, `carbon_intensity_g_kwh` |
| surplus / spot price (v2, optional) | `surplus_price_eur_kwh`, `spot_price_eur_kwh` |

Send the key your exporter reports. If several aliases are present, the gate
uses the first listed alias. Each provided measurement must be finite.
Production, household load, battery charging, and `grid_co2_g_kwh` must be
nonnegative; battery state of charge and `grid_renewable_pct` must be within
0–100 percent; `surplus_price_eur_kwh` accepts any finite number including
negative European renewable surplus prices (for example `-0.05`). A missing
optional measurement uses its documented default (or stays absent for the
three `/energy` v2 grid fields, which `GET /power["signals"]` echoes only when
present). An invalid measurement (non-finite, boolean, wrong type, or
out-of-range) invalidates the snapshot immediately and fails closed.

`make check-exporter URL=http://host:9100/energy` applies this table to a real
endpoint and prints the decision the gate would take.

## Surplus

```text
surplus = pv_w - load_w - battery_charge_w - policy.reserve_w
```

`reserve_w` (default 100 W) belongs to the house. Charging the battery is not
free power, so it is subtracted before anything else happens.

## Tiers

The table gives the default interactive text thresholds. The opt-in
green-grid path (`allow_green_grid`, default `false`) runs after PV surplus
and battery buffer and before the cheap-tariff path (`allow_cheap_grid`, also
default `false`). Background jobs wait for the batch threshold. Vision, voice,
and burst have their own surplus thresholds, independent of the text battery,
green-grid, and tariff paths.

| Surplus | Tier | Model | `max_tokens` |
|---|---|---|---|
| ≥ 900 W | large (batch budget) | large | 8192 |
| ≥ 450 W | large | large | 2048 |
| ≥ 100 W | small | small | 512 |
| below, battery ≥ 70 % | small | small | 512 |
| below, clean green grid and `allow_green_grid` | small (`reason: "green_grid"`) | small | 512 |
| below, cheap tariff and `allow_cheap_grid` | small | small | 512 |
| otherwise | idle | — | `503` |

Green-grid admission (`POLICY_JSON` fields: `allow_green_grid` default
`false`, `green_grid_min_renewable_pct` default `75.0` in `[0, 100]`,
`green_grid_max_co2_g_kwh` default `150.0` `>= 0`, and
`green_grid_max_price_eur_kwh` default `0.05` finite with negatives allowed)
is strictly fail-closed:

- Requires at least one positive grid signal:
  `grid_renewable_pct >= green_grid_min_renewable_pct` **or**
  `surplus_price_eur_kwh <= green_grid_max_price_eur_kwh`.
- Enforces the CO₂ veto: whenever `grid_co2_g_kwh` is present, it must
  satisfy `grid_co2_g_kwh <= green_grid_max_co2_g_kwh`; a high-CO₂ grid is
  never admitted even at a negative spot price.
- Stale or missing signals always fail closed (`stale_signal`), even when
  `allow_green_grid` is `true`.

Tune with `POLICY_JSON`, from the repository root:

```bash
POLICY_JSON='{"reserve_w": 150, "large_threshold_w": 600, "burst_min_surplus_w": 500}' \
  python3 powergate/server.py
```

`burst_min_surplus_w` (default `500.0 W`, finite `>= 0.0`) governs the
`GET /power["burst"]` verdict (`{"allowed": bool, "min_surplus_w": float}`)
used by multi-model solar-burst research runs; like every other threshold, it
fails closed on stale or refused readings.

Unknown keys are rejected at startup instead of being silently ignored, as
are thresholds that do not ascend (`small <= large <= batch`) and token caps
outside 1–32768. `make config ENV_FILE=powergate.env` prints the resolved
policy without starting anything.

### Retry guidance

`interactive_retry_after_s` (120 s) covers an unpaid interactive request or
tier floor. `scarcity_retry_after_s` (300 s) applies when text is refused
with the battery below its floor and PV production below `low_production_w`
(50 W), or when voice is refused with zero or negative surplus. These fields
change the suggested wait. The admission thresholds above still decide
whether work can run. Background jobs use `background_retry_after_s` (900 s).

## Renewable grid exporter

Fluxibri ships two contract-identical `/energy` v2 loopback exporters (default
`127.0.0.1:9102`, optional standalone process strictly outside `rust-gate/` so
Powergate stays loopback-only and free of public-web fetching):

- **Bare-metal Rust binary (`bridges/energy-exporter-rust/`, binary
  `fluxibri-energy-exporter`):** Build offline with `make energy-exporter`
  (`build/cargo.noindex/release/fluxibri-energy-exporter`, built with
  `cargo --locked`, built-in `rustls` + `ring` + `webpki-roots` TLS, zero async
  runtime and zero OpenSSL linkage).
- **Stdlib Python reference (`scripts/grid_energy_exporter.py`):** Zero-dependency
  reference implementation kept in cross-language contract parity by
  `bridges/energy-exporter-rust/tests/python_parity.rs`.

Both accept the exact same CLI flags and merge Fraunhofer Energy-Charts
(`--energy-charts-country de`), Bundesnetzagentur SMARD
(`--smard-renewable-url` / `--smard-url` + `--smard-total-url`, and optional
`--smard-price-url`), aWATTar spot prices (`--awattar-region de|at`), and an
optional local `evcc` meter (`--evcc-url`). In grid-only renter mode they emit
explicit `pv_w: 0.0` (with `load_w: 120.0`, `battery_soc: 0.0`,
`battery_charge_w: 0.0`); in hybrid mode they combine local
PV/load/battery/CO₂ readings with public grid signals. Both bind loopback-only
by default (requiring `--allow-non-loopback` for external interfaces), cap
upstream reads at `<= 2 MiB` with `<= 10 s` socket deadlines, forbid HTTP
redirects, and redact URL credentials and query strings from diagnostics.

For SMARD `chart_data` JSON endpoints (`{"series": [[ts_ms, value], ...]}`):

- `--smard-renewable-url` (alias `--smard-url`) and `--smard-total-url` must be
  paired together; the exporter matches the latest aligned non-null bucket
  `<= now` within `--max-age-s` and emits `grid_renewable_pct`
  (`min(100.0, ren / total * 100.0)` so net-export periods against domestic
  load clamp cleanly at `100.0`, while `ren < 0` or `total <= 0` fail closed).
- `--smard-price-url` parses a SMARD day-ahead wholesale price series in
  EUR/MWh (`value / 1000.0` -> `surplus_price_eur_kwh`, preserving negative
  prices).
- Trailing `null` buckets (standard in weekly SMARD chunks) and future slots
  are skipped cleanly; non-finite values (`NaN`, `Infinity`), booleans,
  corrupt pairs, and stale or backwards timestamps fail closed immediately.

Every configured upstream must succeed, keep monotonic `ts`, and stay within
`--max-age-s` (default `900` s). If any configured upstream fails, returns
malformed or backwards-timestamped data, or goes stale, `GET /energy` fails
closed with HTTP `503 {"error": "stale_upstream"}` so CO₂ veto fields
(`grid_co2_g_kwh`) and local meter values are never silently dropped.

Because Energy-Charts and quarter-hour SMARD series publish 15-minute slots
(up to 899 s old) and cached aWATTar/`evcc` readings retain their source `ts`
across `--cache-s 300`, Powergate's default `ENERGY_STALE_MAX=30` will reject
them as stale. Set **`ENERGY_STALE_MAX=900`** (matching `--max-age-s 900`, or
`3600` when consuming hourly SMARD price feeds) and enable `allow_green_grid`
when pairing Powergate with either exporter:

```bash
# Bare-metal Rust exporter (build once, then run Energy-Charts + aWATTar)
make energy-exporter
build/cargo.noindex/release/fluxibri-energy-exporter \
  --energy-charts-country de --awattar-region de

# Stdlib Python reference (identical CLI flags and /energy v2 contract)
python3 scripts/grid_energy_exporter.py \
  --energy-charts-country de --awattar-region de

# Bundesnetzagentur SMARD (renewable generation / total load + day-ahead price)
build/cargo.noindex/release/fluxibri-energy-exporter \
  --smard-renewable-url https://www.smard.de/app/chart_data/<ren_filter>/DE/<ren_series>.json \
  --smard-total-url https://www.smard.de/app/chart_data/<total_filter>/DE/<total_series>.json \
  --smard-price-url https://www.smard.de/app/chart_data/4169/DE/<price_series>.json

ENERGY_ENDPOINT=http://127.0.0.1:9102/energy \
  ENERGY_STALE_MAX=900 \
  POLICY_JSON='{"allow_green_grid": true}' \
  python3 powergate/server.py

ENERGY_STALE_MAX=900 python3 scripts/exporter_check.py \
  --url http://127.0.0.1:9102/energy
```

## Writing an exporter

Any language, any host, as long as it answers `/energy` with the JSON above.
A Shelly plug that reports the house load, an inverter cloud API, or Home
Assistant template sensor all work. Keep it boring:

- refresh every 5–15 s, the gate caches for `ENERGY_TTL` seconds;
- report watts as numbers, not strings with units;
- when a value is unknown, omit the key rather than sending `-1`;
- put it behind the same loopback boundary as the gate if it exposes credentials.

## Checking an exporter

```bash
make check-exporter URL=http://127.0.0.1:9100/energy
python3 scripts/exporter_check.py --url ... --samples 2 --interval 5   # are values moving?
python3 scripts/exporter_check.py --url ... --gate http://127.0.0.1:8091  # same verdict?
```

Exit 0 means the gate can use the latest snapshot. Exit 1 identifies an
invalid measurement, timestamp or failed connection. Numeric strings, unused
keys and unchanged measurements can produce warnings.

An optional `ts`, `timestamp`, `updated_at` or `time` field records the
exporter's acquisition time as epoch seconds, epoch milliseconds or ISO 8601.
The gate and checker use this time for freshness. Clock skew into the future
may be at most `ENERGY_TTL` seconds. Without a source timestamp, the gate measures
age from its own fetch.

## Trying it without a plant

`scripts/fake_plant.py` serves the contract from made-up numbers:

```bash
python3 scripts/fake_plant.py --pv 700 --load 120 --soc 55      # steady
python3 scripts/fake_plant.py --curve 120 --pv 800             # half-day curve
ENERGY_ENDPOINT=http://127.0.0.1:9100/energy python3 powergate/server.py
curl -s localhost:8091/power | python3 -m json.tool
```

### Replay a policy or simulate inference draw

Run either experiment from the checkout. Both return JSON and exit without
starting a service. Add `--details` to see each probe and its verdict.

```bash
python3 scripts/plant_sim.py --replay --scenario transitions --details
python3 scripts/plant_sim.py --closed-loop --scenario transitions \
  --start-soc 5 --inference-w 400 --inference-seconds 120
python3 scripts/plant_sim.py --closed-loop --peak-pv 1500 --days 2
```

Replay tests text policy against the same signal stream for each run. Its
synthetic trace covers a day by default, with new seeded appliance events
each day. The nine-probe fixture gives a brief surplus, a cloud, a household
load spike and an exporter outage. At the default 30-second step, the
last reading can still pay for work during the first missed sample. The
second missed sample is stale.

Use `--replay --trace FILE.jsonl` to test recorded data. Each line contains
the probe time in seconds and the exporter reading, or `null` for a missed
reading. Times must increase and, if the reading has its own timestamp,
both clocks must use the same time origin. For example:

```json
{"at_s": 0, "signals": {"pv_w": 2000, "load_w": 140, "battery_soc": 85}}
{"at_s": 30, "signals": null}
{"at_s": 60, "signals": null}
```

The closed-loop experiment tries one synthetic text request at each tick
when its slot is free. The configured draw runs for the request's length
even if solar power falls during that interval. Later probes see the
changed battery state. It records house and inference demand, charge,
discharge, losses, and grid import and export. It checks the AC balance and
the battery's change in stored energy. Charge and discharge efficiencies
each default to 95% offline. Repeat with
`--inference-w 0` for a same-seed reference without inference draw.

Both experiments use Powergate's text policy and freshness rule. They
omit live routing, worker and circuit health, the daily admission ledger
and HTTP cache timing. Closed-loop results use configured draw and duration
in place of hardware measurements.

## When the signal is missing

When the exporter cannot be reached, Powergate uses a last valid snapshot
only within `ENERGY_STALE_MAX` (default 30 s for fast local solar meters; set
`ENERGY_STALE_MAX=900` to match `--max-age-s 900` when using 15-minute grid
signals from `fluxibri-energy-exporter` or `scripts/grid_energy_exporter.py`). The same cache interval limits
retries after an error. A malformed, expired or out-of-order export closes
admission immediately until a valid reading arrives. The chat and voice
preview, voice renewal and actual request all use the same freshness decision.
Development mode supplies a simulated reading. Operator views identify it,
and the model's power-status tool only reports that the values are simulated.
