"""Minimal energy management helpers for solar/battery status."""

from __future__ import annotations

import json
import logging
from urllib.request import urlopen

from fluxibri.common.settings import Settings


_DEF_TIMEOUT = 2


def _read_http(url: str) -> dict:
    """Return JSON data from ``url`` or ``{}`` on error."""

    try:
        with urlopen(url, timeout=_DEF_TIMEOUT) as resp:
            return json.load(resp)
    except Exception as exc:
        logging.warning("Energy read failed: %s", exc)
        return {}


def _read_mqtt(url: str) -> dict:
    """Placeholder MQTT reader returning empty data."""
    # Real MQTT support will be implemented later.
    return {}


def read_metrics() -> dict:
    """Read sensor metrics via HTTP or MQTT based on ``Settings.ENERGY_ENDPOINT``."""
    cfg = Settings()
    endpoint = cfg.ENERGY_ENDPOINT
    if not endpoint:
        return {}
    if endpoint.startswith("mqtt://"):
        return _read_mqtt(endpoint)
    return _read_http(endpoint)


def get_energy_status() -> str:
    """Return current energy mode based on sensor metrics and thresholds."""
    cfg = Settings()
    data = read_metrics()
    solar_watts = float(data.get("pv_w", 0))
    battery_soc = float(data.get("battery_soc", 0))

    if battery_soc < cfg.ENG_ECO_THRESH or solar_watts < cfg.ENG_ECO_PV:
        return "eco"
    if battery_soc > cfg.ENG_PERF_THRESH and solar_watts > cfg.ENG_PERF_PV:
        return "performance"
    return "balanced"
