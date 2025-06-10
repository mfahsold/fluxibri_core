"""Minimal energy management helpers for solar/battery status."""

from __future__ import annotations

import json
import logging
from urllib.request import urlopen

from fluxibri.common.settings import Settings

_LOG = logging.getLogger(__name__)


_DEF_TIMEOUT = 2


def _read_http(url: str) -> dict:
    """Return JSON data from ``url`` or ``{}`` on error."""

    try:
        with urlopen(url, timeout=_DEF_TIMEOUT) as resp:
            if getattr(resp, "status", 200) != 200:
                _LOG.warning("Energy HTTP status %s for %s", getattr(resp, "status", "?"), url)
                return {}
            return json.load(resp)
    except Exception as exc:
        _LOG.warning("Energy read failed: %s", exc)
        return {}


def _read_mqtt(url: str) -> dict:
    """Placeholder MQTT reader returning empty data."""
    # Real MQTT support will be implemented later.
    return {}


def _read_forecast(url: str) -> list[float]:
    """Return PV forecast array from ``url`` or empty list on error."""
    data = _read_http(url)
    if isinstance(data, dict):
        data = data.get("pv_w") or data.get("forecast")
    if not isinstance(data, list):
        return []
    result = []
    for val in data:
        try:
            result.append(float(val))
        except Exception as exc:
            _LOG.warning("Invalid forecast entry %r: %s", val, exc)
            continue
    return result


def read_metrics() -> dict:
    """Read sensor metrics via HTTP or MQTT based on ``Settings.ENERGY_ENDPOINT``."""
    cfg = Settings()
    endpoint = cfg.ENERGY_ENDPOINT
    if not endpoint:
        return {}
    if endpoint.startswith("mqtt://"):
        return _read_mqtt(endpoint)
    return _read_http(endpoint)


def read_forecast() -> list[float]:
    """Return PV forecast array if ``ENG_PV_FORECAST_URL`` is set."""
    cfg = Settings()
    if not cfg.ENG_PV_FORECAST_URL:
        return []
    return _read_forecast(cfg.ENG_PV_FORECAST_URL)


def get_energy_status() -> str:
    """Return current energy mode based on sensor metrics and thresholds."""
    cfg = Settings()
    data = read_metrics()
    solar_watts = float(data.get("pv_w", 0))
    battery_soc = float(data.get("battery_soc", 0))

    def _mode(pv_w: float) -> str:
        if battery_soc < cfg.ENG_ECO_THRESH or pv_w < cfg.ENG_ECO_PV:
            return "eco"
        if battery_soc > cfg.ENG_PERF_THRESH and pv_w > cfg.ENG_PERF_PV:
            return "performance"
        return "balanced"

    status = _mode(solar_watts)

    forecast = read_forecast()
    if forecast:
        forecast_status = _mode(max(forecast))
        ranks = {"eco": 0, "balanced": 1, "performance": 2}
        if ranks[forecast_status] > ranks[status]:
            status = forecast_status

    return status
