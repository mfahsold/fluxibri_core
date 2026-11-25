# Power signals

The gate consumes exactly one thing: a JSON object behind an HTTP GET.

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

The aliases exist because exporters disagree on names: an inverter app says
`pv_power_w`, a Shelly plug says `consumption_w`. Send whichever your hardware
reports; the gate takes the first key it finds and defaults the rest.

## Surplus

```text
surplus = pv_w - load_w - battery_charge_w - policy.reserve_w
```

`reserve_w` (default 100 W) belongs to the house. Charging the battery is not
free power, so it is subtracted before anything else happens.

## Tiers

| Surplus | Tier | Model | `max_tokens` |
|---|---|---|---|
| ≥ 900 W | large (batch budget) | large | 1024 |
| ≥ 450 W | large | large | 512 |
| ≥ 100 W | small | small | 256 |
| below, battery ≥ 70 % | small | small | 256 |
| below, cheap tariff and `allow_cheap_grid` | small | small | 256 |
| otherwise | idle | — | `503` |

Tune with `POLICY_JSON`, from the repository root:

```bash
POLICY_JSON='{"reserve_w": 150, "large_threshold_w": 600}' \
  python3 powergate/server.py
```

Unknown keys are rejected at startup instead of being silently ignored.

## Writing an exporter

Any language, any host, as long as it answers `/energy` with the JSON above.
A Shelly plug that reports the house load, an inverter cloud API, or Home
Assistant template sensor all work. Keep it boring:

- refresh every 5–15 s, the gate caches for `ENERGY_TTL` seconds;
- report watts as numbers, not strings with units;
- when a value is unknown, omit the key rather than sending `-1`;
- put it behind the same loopback boundary as the gate if it exposes credentials.

## Trying it without a plant

`scripts/fake_plant.py` serves the contract from made-up numbers:

```bash
python3 scripts/fake_plant.py --pv 700 --load 120 --soc 55      # steady
python3 scripts/fake_plant.py --curve 120 --pv 800             # half-day curve
ENERGY_ENDPOINT=http://127.0.0.1:9100/energy python3 powergate/server.py
curl -s localhost:8090/power | python3 -m json.tool
```

## When the signal is missing

The gate refuses with `503 stale power signal` once the last good snapshot is
older than `ENERGY_STALE_MAX` (default 300 s). For development,
`POWERGATE_MODE=off` bypasses the budget entirely.
