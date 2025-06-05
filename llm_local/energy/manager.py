from __future__ import annotations

"""Energy status retrieval and mode decision."""

import json
import time
from urllib.request import urlopen

from llm_local.common.settings import Settings


_DEF_TIMEOUT = 2


def _read_http(url: str) -> dict:
    try:
        with urlopen(url, timeout=_DEF_TIMEOUT) as resp:
            return json.load(resp)
    except Exception:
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
    pv_w = float(data.get("pv_w", 0))
    soc = float(data.get("battery_soc", 0))

    if soc < cfg.ENG_ECO_THRESH or pv_w < cfg.ENG_ECO_PV:
        return "eco"
    if soc > cfg.ENG_PERF_THRESH and pv_w > cfg.ENG_PERF_PV:
        return "performance"
    return "balanced"
