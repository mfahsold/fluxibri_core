"""Decode the plant exporter's wire format into policy inputs."""

from datetime import datetime, timezone
import math

from policy import Signals


PV_KEYS = ("pv_w", "solar_generation_w", "generation_w", "pv_power_w")
LOAD_KEYS = ("load_w", "house_load_w", "consumption_w")
SOC_KEYS = ("battery_soc", "battery_percent", "soc", "battery_state_percent")
CHARGE_KEYS = ("battery_charge_w", "battery_charging_w")
PRICE_KEYS = ("price_eur_kwh", "eur_per_kwh", "electricity_price_eur_kwh")
GRID_RENEWABLE_KEYS = ("grid_renewable_pct", "renewable_share_pct", "green_grid_pct")
GRID_CO2_KEYS = ("grid_co2_g_kwh", "co2_g_kwh", "carbon_intensity_g_kwh")
SURPLUS_PRICE_KEYS = ("surplus_price_eur_kwh", "spot_price_eur_kwh")
TIME_KEYS = ("ts", "timestamp", "updated_at", "time")
CENT_PRICE_KEYS = ("price_cents",)
MEASUREMENT_KEYS = frozenset(
    PV_KEYS + LOAD_KEYS + SOC_KEYS + CHARGE_KEYS + PRICE_KEYS + CENT_PRICE_KEYS
    + GRID_RENEWABLE_KEYS + GRID_CO2_KEYS + SURPLUS_PRICE_KEYS
)


def finite_number(raw):
    if isinstance(raw, bool):
        raise ValueError("boolean is not a measurement")
    try:
        value = float(raw)
    except (TypeError, ValueError, OverflowError) as exc:
        raise ValueError("expected a finite number") from exc
    if not math.isfinite(value):
        raise ValueError("expected a finite number")
    return value


def signal_value(payload, keys, default=None, minimum=None, maximum=None):
    for key in keys:
        if key in payload:
            try:
                value = finite_number(payload[key])
                if ((minimum is not None and value < minimum)
                        or (maximum is not None and value > maximum)):
                    raise ValueError("outside the supported range")
                return value
            except ValueError as exc:
                raise ValueError("%s: %s" % (key, exc)) from exc
    return default


def signals_from(payload):
    if not isinstance(payload, dict):
        raise ValueError("expected a JSON object")
    pv = signal_value(payload, PV_KEYS, minimum=0)
    if pv is None:
        raise ValueError("no PV field; accepted: %s" % ", ".join(PV_KEYS))
    price = signal_value(payload, PRICE_KEYS)
    if price is None:
        cents = signal_value(payload, CENT_PRICE_KEYS)
        if cents is not None:
            price = cents / 100
    signals = Signals(
        pv_w=pv,
        load_w=signal_value(payload, LOAD_KEYS, Signals.load_w, minimum=0),
        battery_soc=signal_value(payload, SOC_KEYS, Signals.battery_soc, minimum=0, maximum=100),
        battery_charge_w=signal_value(payload, CHARGE_KEYS, Signals.battery_charge_w, minimum=0),
        price_eur_kwh=price,
        grid_renewable_pct=signal_value(payload, GRID_RENEWABLE_KEYS, minimum=0, maximum=100),
        grid_co2_g_kwh=signal_value(payload, GRID_CO2_KEYS, minimum=0),
        surplus_price_eur_kwh=signal_value(payload, SURPLUS_PRICE_KEYS),
    )
    if not math.isfinite(signals.pv_w - signals.load_w - signals.battery_charge_w):
        raise ValueError("measurements do not yield a finite surplus")
    return signals


def sample_timestamp(payload):
    for key in TIME_KEYS:
        if key not in payload:
            continue
        raw = payload[key]
        try:
            try:
                seconds = finite_number(raw)
                return seconds / 1000 if seconds > 1e11 else seconds
            except ValueError:
                if not isinstance(raw, str):
                    raise
                parsed = datetime.fromisoformat(raw.replace("Z", "+00:00"))
                if parsed.tzinfo is None:
                    parsed = parsed.replace(tzinfo=timezone.utc)
                return parsed.timestamp()
        except (ValueError, OverflowError, OSError) as exc:
            raise ValueError("%s: expected a timestamp in epoch seconds, milliseconds or ISO 8601"
                             % key) from exc
    return None
