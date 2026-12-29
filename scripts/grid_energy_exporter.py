#!/usr/bin/env python3
"""Stdlib-only renewable grid /energy v2 exporter for Powergate.

Fetches community grid signals (Fraunhofer Energy-Charts, Bundesnetzagentur
SMARD, aWATTar) and/or a local evcc meter, merges them into Powergate's /energy
v2 JSON contract, and serves them over loopback HTTP (default 127.0.0.1:9102).

Fail-closed by construction:
- Pure parsers take explicit ``now_s`` and ``max_age_s`` (no I/O, no clocks).
- Bounded HTTP reads (<= 2 MiB), socket timeouts (<= 10 s), zero redirects.
- Every configured upstream must succeed, stay monotonic in ``ts``, and remain
  fresh within ``--max-age-s`` (default 900 s). If any configured upstream
  fails, returns malformed or backwards-timestamped data, or exceeds
  ``--max-age-s``, ``GET /energy`` returns HTTP 503
  ``{"error": "stale_upstream"}`` — never silently dropping ``evcc`` / CO2 /
  local meter fields and never fabricating a sunny or green reading.

Powergate staleness alignment:
- Powergate defaults to ``ENERGY_STALE_MAX=30`` for fast local meters.
- Because Energy-Charts and SMARD publish 15-minute slots (up to 899 s old) and
  this exporter caches aWATTar/evcc readings for ``--cache-s 300``, set
  ``ENERGY_STALE_MAX=900`` (matching ``--max-age-s 900``) alongside
  ``POLICY_JSON='{"allow_green_grid": true}'`` when wiring Powergate to this
  exporter (or ``3600`` when consuming hourly SMARD price feeds).

Examples:
    python3 scripts/grid_energy_exporter.py \\
        --energy-charts-country de --awattar-region de

    python3 scripts/grid_energy_exporter.py \\
        --smard-renewable-url https://www.smard.de/app/chart_data/... \\
        --smard-total-url https://www.smard.de/app/chart_data/... \\
        --smard-price-url https://www.smard.de/app/chart_data/... --once

    python3 scripts/grid_energy_exporter.py \\
        --evcc-url http://127.0.0.1:7070/api/state \\
        --energy-charts-country de --once

    ENERGY_ENDPOINT=http://127.0.0.1:9102/energy ENERGY_STALE_MAX=900 \\
        POLICY_JSON='{"allow_green_grid": true}' python3 powergate/server.py
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from datetime import datetime, timezone
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import ipaddress
import json
import math
import re
import socket
import sys
import threading
import time
from typing import Any, Callable, Dict, List, Mapping, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

DEFAULT_HOST = "127.0.0.1"
DEFAULT_PORT = 9102
DEFAULT_CACHE_S = 300.0
DEFAULT_MAX_AGE_S = 900.0
DEFAULT_TIMEOUT_S = 5.0
MAX_TIMEOUT_S = 10.0
MAX_RESPONSE_BYTES = 2 * 1024 * 1024  # 2 MiB
DEFAULT_LOAD_W = 120.0
EVCC_FUTURE_SKEW_S = 5.0

ENERGY_CHARTS_TEMPLATE = "https://api.energy-charts.info/ren_share_forecast?country=%s"
AWATTAR_TEMPLATES = {
    "de": "https://api.awattar.de/v1/marketdata",
    "at": "https://api.awattar.at/v1/marketdata",
}
COUNTRY_RE = re.compile(r"^[a-z]{2,4}$")
EVCC_KEYS = ("pvPower", "homePower", "batterySoc", "batteryPower", "tariffGrid", "tariffCo2")
EVCC_TIME_KEYS = ("ts", "timestamp", "updated", "updated_at", "time")


def _reject_json_constant(token: str) -> None:
    raise ValueError("non-finite JSON constant %r is not allowed" % token)


def finite_float(
    raw: Any,
    name: str,
    *,
    minimum: Optional[float] = None,
    maximum: Optional[float] = None,
) -> float:
    """Parse a finite float, rejecting booleans, NaN, inf, and out-of-range values."""
    if isinstance(raw, bool) or raw is None:
        raise ValueError("%s: expected a finite number" % name)
    try:
        value = float(raw)
    except (TypeError, ValueError, OverflowError) as exc:
        raise ValueError("%s: expected a finite number" % name) from exc
    if not math.isfinite(value):
        raise ValueError("%s: expected a finite number" % name)
    if minimum is not None and value < minimum:
        raise ValueError("%s: must be >= %g, got %g" % (name, minimum, value))
    if maximum is not None and value > maximum:
        raise ValueError("%s: must be <= %g, got %g" % (name, maximum, value))
    # Avoid negative zero in serialized JSON.
    return 0.0 if value == 0.0 else value


def parse_timestamp_s(raw: Any, name: str) -> float:
    """Parse epoch seconds, epoch milliseconds (> 1e11), or ISO-8601 into epoch seconds."""
    if isinstance(raw, bool) or raw is None:
        raise ValueError("%s: expected a timestamp" % name)
    if isinstance(raw, str):
        text = raw.strip()
        if not text:
            raise ValueError("%s: empty timestamp" % name)
        try:
            numeric = finite_float(text, name, minimum=0.0)
            return numeric / 1000.0 if numeric > 1e11 else numeric
        except ValueError:
            pass
        try:
            parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        except ValueError as exc:
            raise ValueError("%s: invalid ISO-8601 timestamp" % name) from exc
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=timezone.utc)
        epoch = parsed.timestamp()
        if not math.isfinite(epoch) or epoch < 0.0:
            raise ValueError("%s: timestamp out of range" % name)
        return epoch
    numeric = finite_float(raw, name, minimum=0.0)
    return numeric / 1000.0 if numeric > 1e11 else numeric


def validate_bind_host(host: str, *, allow_non_loopback: bool = False) -> str:
    """Restrict bind host to loopback addresses unless explicitly overridden."""
    if not isinstance(host, str):
        raise ValueError("host must be a string")
    cleaned = host.strip()
    if not cleaned or any(ch.isspace() or ord(ch) < 32 for ch in cleaned):
        raise ValueError("host must be a non-empty address without whitespace")
    if cleaned.lower() == "localhost":
        return "127.0.0.1"
    try:
        addr = ipaddress.ip_address(cleaned)
    except ValueError as exc:
        if not allow_non_loopback:
            raise ValueError(
                "host %r is not a loopback IP (use 127.0.0.1, ::1, or localhost)" % cleaned
            ) from exc
        return cleaned
    if not allow_non_loopback and not addr.is_loopback:
        raise ValueError(
            "host %r is not loopback; pass --allow-non-loopback to bind externally" % cleaned
        )
    return str(addr)


def validate_upstream_url(url: str) -> str:
    """Allow only well-formed http/https upstream URLs without control characters."""
    if not isinstance(url, str):
        raise ValueError("upstream URL must be a string")
    cleaned = url.strip()
    if not cleaned or any(ch.isspace() or ord(ch) < 32 for ch in cleaned):
        raise ValueError("upstream URL must not be empty or contain whitespace")
    parsed = urllib.parse.urlsplit(cleaned)
    if parsed.scheme not in ("http", "https") or not parsed.hostname:
        raise ValueError("upstream URL must use http:// or https:// with a hostname")
    return cleaned


def redact_url(url: str) -> str:
    """Remove credentials and query parameters from a URL before logging."""
    try:
        parsed = urllib.parse.urlsplit(url)
    except ValueError:
        return "<invalid-url>"
    host = parsed.hostname or ""
    if ":" in host:
        host = "[%s]" % host
    netloc = "%s:%d" % (host, parsed.port) if parsed.port else host
    query = "?<redacted>" if parsed.query else ""
    return "%s://%s%s%s" % (parsed.scheme, netloc, parsed.path, query)


def _validate_clock_bounds(now_s: float, max_age_s: float) -> Tuple[float, float]:
    now = finite_float(now_s, "now_s", minimum=0.0)
    max_age = finite_float(max_age_s, "max_age_s", minimum=0.0)
    return now, max_age


# ---------------------------------------------------------------------------
# Pure upstream parsers (zero I/O, zero clocks)
# ---------------------------------------------------------------------------

def parse_energy_charts(
    payload: Any,
    now_s: float,
    *,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Dict[str, Any]:
    """Parse Fraunhofer Energy-Charts /ren_share_forecast or /signal JSON.

    Selects the latest non-null sample with ``ts <= now_s`` within ``max_age_s``.
    Any invalid, non-finite, or out-of-range share in the selected slot fails
    closed with ``ValueError``.
    """
    now, max_age = _validate_clock_bounds(now_s, max_age_s)
    if not isinstance(payload, Mapping):
        raise ValueError("energy-charts: expected a JSON object")
    raw_times = payload.get("unix_seconds")
    if not isinstance(raw_times, list) or not raw_times:
        raise ValueError("energy-charts: missing or empty unix_seconds list")

    share_key = None
    for candidate in ("ren_share", "share"):
        if candidate in payload and payload[candidate] is not None:
            share_key = candidate
            break
    if share_key is None:
        raise ValueError("energy-charts: missing ren_share or share list")
    raw_shares = payload[share_key]
    if not isinstance(raw_shares, list) or len(raw_shares) != len(raw_times):
        raise ValueError("energy-charts: %s length must match unix_seconds" % share_key)

    past_samples: List[Tuple[float, Any]] = []
    for raw_ts, raw_val in zip(raw_times, raw_shares):
        ts = parse_timestamp_s(raw_ts, "unix_seconds")
        if ts <= now:
            past_samples.append((ts, raw_val))

    if not past_samples:
        raise ValueError("energy-charts: no sample at or before now_s")

    # Inspect newest candidate <= now_s first; never hide a corrupt latest value
    # by silently falling back to an older slot.
    past_samples.sort(key=lambda item: item[0], reverse=True)
    for ts, raw_val in past_samples:
        if raw_val is None:
            continue
        share = finite_float(raw_val, share_key, minimum=0.0, maximum=100.0)
        if now - ts > max_age:
            raise ValueError(
                "energy-charts: latest sample is %.0fs old (max %gs)" % (now - ts, max_age)
            )
        return {
            "grid_renewable_pct": share,
            "ts": int(ts),
        }

    raise ValueError("energy-charts: no non-null sample at or before now_s")


def _parse_awattar_with_expiry(
    payload: Any,
    now_s: float,
    *,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Tuple[Dict[str, Any], float]:
    """Parse aWATTar /v1/marketdata JSON and return ``(reading, interval_end_s)``."""
    now, _max_age = _validate_clock_bounds(now_s, max_age_s)
    if not isinstance(payload, Mapping):
        raise ValueError("awattar: expected a JSON object")
    items = payload.get("data")
    if not isinstance(items, list) or not items:
        raise ValueError("awattar: missing or empty data list")

    matched: Optional[Tuple[float, float]] = None
    for entry in items:
        if not isinstance(entry, Mapping):
            raise ValueError("awattar: each data entry must be an object")
        start_s = parse_timestamp_s(entry.get("start_timestamp"), "start_timestamp")
        end_s = parse_timestamp_s(entry.get("end_timestamp"), "end_timestamp")
        if end_s <= start_s:
            raise ValueError("awattar: end_timestamp must exceed start_timestamp")
        unit = entry.get("unit")
        if unit is not None:
            if not isinstance(unit, str) or unit.strip().lower() != "eur/mwh":
                raise ValueError("awattar: unsupported unit %r (expected Eur/MWh)" % (unit,))
        price_mwh = finite_float(entry.get("marketprice"), "marketprice")
        if start_s <= now < end_s:
            price_kwh = round(price_mwh / 1000.0, 6)
            if price_kwh == 0.0:
                price_kwh = 0.0
            if matched is not None and matched[0] != price_kwh:
                raise ValueError("awattar: conflicting active intervals for now_s")
            matched = (price_kwh, end_s)

    if matched is None:
        raise ValueError("awattar: no active interval covers now_s")

    reading = {
        "surplus_price_eur_kwh": matched[0],
        "ts": int(now),
    }
    return reading, matched[1]


def parse_awattar(
    payload: Any,
    now_s: float,
    *,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Dict[str, Any]:
    """Parse aWATTar /v1/marketdata JSON into ``surplus_price_eur_kwh`` + ``ts``.

    Matches the active half-open interval ``start_timestamp <= now_s < end_timestamp``
    and converts EUR/MWh to EUR/kWh (preserving negative surplus spot prices).
    """
    reading, _end_s = _parse_awattar_with_expiry(payload, now_s, max_age_s=max_age_s)
    return reading


def parse_evcc(
    payload: Any,
    now_s: float,
    *,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Dict[str, Any]:
    """Parse local evcc /api/state JSON into Powergate /energy v2 fields.

    Follows evcc's sign convention for ``batteryPower``: negative watts mean
    charging into the battery (mapped to positive ``battery_charge_w``), while
    positive watts mean discharging (mapped to ``battery_charge_w = 0.0``).
    """
    now, max_age = _validate_clock_bounds(now_s, max_age_s)
    if not isinstance(payload, Mapping):
        raise ValueError("evcc: expected a JSON object")

    state: Mapping[str, Any] = payload
    if not any(key in payload for key in EVCC_KEYS) and isinstance(payload.get("result"), Mapping):
        state = payload["result"]

    out: Dict[str, Any] = {}
    if state.get("pvPower") is not None:
        out["pv_w"] = finite_float(state["pvPower"], "pvPower", minimum=0.0)
    if state.get("homePower") is not None:
        out["load_w"] = finite_float(state["homePower"], "homePower", minimum=0.0)
    if state.get("batterySoc") is not None:
        out["battery_soc"] = finite_float(state["batterySoc"], "batterySoc", minimum=0.0, maximum=100.0)
    if state.get("batteryPower") is not None:
        bat_w = finite_float(state["batteryPower"], "batteryPower")
        out["battery_charge_w"] = 0.0 if bat_w >= 0.0 else -bat_w
    if state.get("tariffGrid") is not None:
        out["price_eur_kwh"] = finite_float(state["tariffGrid"], "tariffGrid")
    if state.get("tariffCo2") is not None:
        out["grid_co2_g_kwh"] = finite_float(state["tariffCo2"], "tariffCo2", minimum=0.0)

    if not out:
        raise ValueError("evcc: payload contains no supported measurements")

    source_ts: Optional[float] = None
    for key in EVCC_TIME_KEYS:
        raw_ts = state.get(key) if key in state else payload.get(key)
        if raw_ts is not None:
            source_ts = parse_timestamp_s(raw_ts, key)
            break

    if source_ts is not None:
        if source_ts - now > EVCC_FUTURE_SKEW_S:
            raise ValueError("evcc: timestamp is in the future")
        if now - source_ts > max_age:
            raise ValueError(
                "evcc: sample is %.0fs old (max %gs)" % (now - source_ts, max_age)
            )
        out["ts"] = int(source_ts)
    else:
        out["ts"] = int(now)

    return out


def _extract_smard_past_series(
    payload: Any,
    now: float,
    name: str,
) -> Dict[float, Any]:
    """Validate a SMARD chart_data JSON payload and keep entries with ``ts <= now``."""
    if not isinstance(payload, Mapping):
        raise ValueError("%s: expected a JSON object" % name)
    series = payload.get("series")
    if not isinstance(series, list) or not series:
        raise ValueError("%s: missing or empty series list" % name)

    past: Dict[float, Any] = {}
    for idx, entry in enumerate(series):
        if not isinstance(entry, (list, tuple)) or len(entry) != 2:
            raise ValueError(
                "%s: series[%d] must be a [timestamp, value] pair" % (name, idx)
            )
        ts = parse_timestamp_s(entry[0], "%s.series[%d].ts" % (name, idx))
        if ts > now:
            continue
        val = entry[1]
        if ts in past:
            prev = past[ts]
            if isinstance(prev, bool) != isinstance(val, bool) or prev != val:
                raise ValueError("%s: conflicting duplicate timestamp %g" % (name, ts))
        past[ts] = val
    return past


def parse_smard_renewable_share(
    ren_payload: Any,
    total_payload: Any,
    now_s: float,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Dict[str, Any]:
    """Parse two SMARD ``series`` payloads into ``grid_renewable_pct`` + ``ts``.

    Computes ``min(100.0, ren / total * 100.0)`` at the latest aligned non-null
    bucket with ``ts <= now_s`` within ``max_age_s``. Trailing ``null`` buckets
    (standard in SMARD weekly JSON chunks) and future slots are skipped cleanly;
    non-finite values, booleans, negative renewable output, zero or negative
    total load/generation, and stale timestamps fail closed with ``ValueError``.
    """
    now, max_age = _validate_clock_bounds(now_s, max_age_s)
    ren_past = _extract_smard_past_series(ren_payload, now, "smard-renewable")
    total_past = _extract_smard_past_series(total_payload, now, "smard-total")
    if not ren_past or not total_past:
        raise ValueError("smard-renewable: no sample at or before now_s")

    for ts in sorted(set(ren_past) | set(total_past), reverse=True):
        raw_ren = ren_past.get(ts)
        raw_total = total_past.get(ts)
        # Validate non-null values at newer buckets first so corrupt data is
        # never hidden behind a trailing null on the peer series.
        ren_val: Optional[float] = None
        if raw_ren is not None:
            ren_val = finite_float(raw_ren, "smard-renewable.value", minimum=0.0)
        total_val: Optional[float] = None
        if raw_total is not None:
            total_val = finite_float(raw_total, "smard-total.value")
            if total_val <= 0.0:
                raise ValueError(
                    "smard-total.value: must be > 0, got %g" % total_val
                )
        if ren_val is None or total_val is None:
            continue
        if now - ts > max_age:
            raise ValueError(
                "smard-renewable: latest aligned sample is %.0fs old (max %gs)"
                % (now - ts, max_age)
            )
        pct = round(min(100.0, (ren_val / total_val) * 100.0), 2)
        if pct == 0.0:
            pct = 0.0
        return {
            "grid_renewable_pct": pct,
            "ts": int(ts),
        }

    raise ValueError("smard-renewable: no aligned non-null sample at or before now_s")


def parse_smard_price(
    payload: Any,
    now_s: float,
    max_age_s: float = DEFAULT_MAX_AGE_S,
) -> Dict[str, Any]:
    """Parse a SMARD day-ahead wholesale price ``series`` (EUR/MWh) into EUR/kWh.

    Selects the latest non-null bucket with ``ts <= now_s`` within ``max_age_s``
    and converts EUR/MWh to EUR/kWh (preserving negative wholesale prices).
    Trailing ``null`` buckets and future day-ahead slots are skipped cleanly;
    non-finite values, booleans, and stale timestamps fail closed.
    """
    now, max_age = _validate_clock_bounds(now_s, max_age_s)
    past = _extract_smard_past_series(payload, now, "smard-price")
    if not past:
        raise ValueError("smard-price: no sample at or before now_s")

    for ts in sorted(past, reverse=True):
        raw_val = past[ts]
        if raw_val is None:
            continue
        price_mwh = finite_float(raw_val, "smard-price.value")
        if now - ts > max_age:
            raise ValueError(
                "smard-price: latest sample is %.0fs old (max %gs)"
                % (now - ts, max_age)
            )
        price_kwh = round(price_mwh / 1000.0, 6)
        if price_kwh == 0.0:
            price_kwh = 0.0
        return {
            "surplus_price_eur_kwh": price_kwh,
            "ts": int(ts),
        }

    raise ValueError("smard-price: no non-null sample at or before now_s")


def merge_readings(
    readings: Sequence[Mapping[str, Any]],
    *,
    default_load_w: float = DEFAULT_LOAD_W,
) -> Dict[str, Any]:
    """Combine one or more validated readings into one /energy v2 snapshot.

    Supports both hybrid mode (local meter/evcc + public grid signals) and
    grid-only mode for renters without rooftop PV (explicit ``pv_w: 0.0``).
    Earlier readings take precedence when multiple sources report the same key.
    """
    load_default = finite_float(default_load_w, "default_load_w", minimum=0.0)
    if not readings:
        raise ValueError("no readings to merge")

    field_bounds: Dict[str, Tuple[Optional[float], Optional[float]]] = {
        "pv_w": (0.0, None),
        "load_w": (0.0, None),
        "battery_soc": (0.0, 100.0),
        "battery_charge_w": (0.0, None),
        "grid_renewable_pct": (0.0, 100.0),
        "grid_co2_g_kwh": (0.0, None),
        "surplus_price_eur_kwh": (None, None),
        "price_eur_kwh": (None, None),
    }

    chosen: Dict[str, float] = {}
    timestamps: List[int] = []
    for index, reading in enumerate(readings):
        if not isinstance(reading, Mapping):
            raise ValueError("reading[%d] must be a mapping" % index)
        if reading.get("ts") is None:
            raise ValueError("reading[%d] is missing ts" % index)
        ts_val = parse_timestamp_s(reading["ts"], "ts")
        timestamps.append(int(ts_val))
        for key, (low, high) in field_bounds.items():
            if key in reading and reading[key] is not None:
                validated = finite_float(reading[key], key, minimum=low, maximum=high)
                if key not in chosen:
                    chosen[key] = validated

    merged: Dict[str, Any] = {
        "pv_w": chosen.get("pv_w", 0.0),
        "load_w": chosen.get("load_w", load_default),
        "battery_soc": chosen.get("battery_soc", 0.0),
        "battery_charge_w": chosen.get("battery_charge_w", 0.0),
    }
    for optional_key in (
        "grid_renewable_pct",
        "grid_co2_g_kwh",
        "surplus_price_eur_kwh",
        "price_eur_kwh",
    ):
        if optional_key in chosen:
            merged[optional_key] = chosen[optional_key]
    merged["ts"] = max(timestamps)

    if not math.isfinite(merged["pv_w"] - merged["load_w"] - merged["battery_charge_w"]):
        raise ValueError("merged measurements do not yield a finite surplus")
    return merged


# ---------------------------------------------------------------------------
# Bounded HTTP client (no redirects, <= 2 MiB, <= 10 s timeout)
# ---------------------------------------------------------------------------

class _NoRedirectHandler(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        if fp is not None:
            try:
                fp.close()
            except OSError:
                pass
        raise urllib.error.HTTPError(
            redact_url(req.full_url),
            code,
            "redirects are disabled",
            headers,
            None,
        )


def fetch_json(
    url: str,
    timeout_s: float = DEFAULT_TIMEOUT_S,
    *,
    max_bytes: int = MAX_RESPONSE_BYTES,
) -> Any:
    """Fetch a bounded JSON payload without following redirects."""
    clean_url = validate_upstream_url(url)
    timeout = finite_float(timeout_s, "timeout_s", minimum=0.01, maximum=MAX_TIMEOUT_S)
    if max_bytes <= 0 or max_bytes > MAX_RESPONSE_BYTES:
        raise ValueError("max_bytes must be between 1 and %d" % MAX_RESPONSE_BYTES)

    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}),
        _NoRedirectHandler(),
    )
    request = urllib.request.Request(
        clean_url,
        headers={
            "Accept": "application/json",
            "User-Agent": "fluxibri-grid-exporter/2",
        },
        method="GET",
    )
    try:
        with opener.open(request, timeout=timeout) as response:
            status = getattr(response, "status", 200)
            if status != 200:
                raise urllib.error.HTTPError(
                    redact_url(clean_url),
                    status,
                    "unexpected upstream HTTP status",
                    response.headers,
                    None,
                )
            body = response.read(max_bytes + 1)
    except urllib.error.HTTPError as exc:
        if exc.fp is not None:
            try:
                exc.fp.close()
            except OSError:
                pass
        raise urllib.error.HTTPError(
            redact_url(clean_url),
            exc.code,
            exc.reason,
            exc.headers,
            None,
        ) from None
    if len(body) > max_bytes:
        raise ValueError("upstream response exceeds %d bytes" % max_bytes)
    try:
        text = body.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise ValueError("upstream response is not valid UTF-8") from exc
    return json.loads(text, parse_constant=_reject_json_constant)


# ---------------------------------------------------------------------------
# Fail-closed TTL cache & source orchestration
# ---------------------------------------------------------------------------

SUPPORTED_SOURCES = ("evcc", "energy-charts", "smard-renewable", "awattar", "smard-price")


@dataclass(frozen=True)
class SourceSpec:
    name: str
    url: str
    total_url: str = ""


@dataclass
class _SourceCacheEntry:
    reading: Optional[Dict[str, Any]] = None
    fetched_at: Optional[float] = None
    valid_until: Optional[float] = None
    last_ts: Optional[int] = None
    last_error: str = ""


def _parse_source(
    name: str,
    payload: Any,
    now_s: float,
    max_age_s: float,
) -> Tuple[Dict[str, Any], Optional[float]]:
    if name == "energy-charts":
        return parse_energy_charts(payload, now_s, max_age_s=max_age_s), None
    if name == "awattar":
        return _parse_awattar_with_expiry(payload, now_s, max_age_s=max_age_s)
    if name == "evcc":
        return parse_evcc(payload, now_s, max_age_s=max_age_s), None
    if name == "smard-price":
        return parse_smard_price(payload, now_s, max_age_s=max_age_s), None
    raise ValueError("unknown source %r" % (name,))


class GridEnergyCache:
    """Thread-safe fail-closed TTL cache over one or more upstream sources."""

    def __init__(
        self,
        sources: Sequence[SourceSpec],
        *,
        cache_s: float = DEFAULT_CACHE_S,
        max_age_s: float = DEFAULT_MAX_AGE_S,
        timeout_s: float = DEFAULT_TIMEOUT_S,
        default_load_w: float = DEFAULT_LOAD_W,
        fetcher: Callable[[str, float], Any] = fetch_json,
        clock: Callable[[], float] = time.time,
    ) -> None:
        if not sources:
            raise ValueError("at least one upstream source is required")
        self.cache_s = finite_float(cache_s, "cache_s", minimum=0.0)
        self.max_age_s = finite_float(max_age_s, "max_age_s", minimum=0.001)
        if self.cache_s > self.max_age_s:
            raise ValueError("cache_s must not exceed max_age_s")
        self.timeout_s = finite_float(timeout_s, "timeout_s", minimum=0.01, maximum=MAX_TIMEOUT_S)
        self.default_load_w = finite_float(default_load_w, "default_load_w", minimum=0.0)
        validated_sources: List[SourceSpec] = []
        for spec in sources:
            if spec.name not in SUPPORTED_SOURCES:
                raise ValueError("unknown source %r" % (spec.name,))
            clean_url = validate_upstream_url(spec.url)
            if spec.name == "smard-renewable":
                if not spec.total_url:
                    raise ValueError("smard-renewable requires total_url")
                clean_total = validate_upstream_url(spec.total_url)
                validated_sources.append(SourceSpec(spec.name, clean_url, clean_total))
            else:
                if spec.total_url:
                    raise ValueError("total_url is only valid for smard-renewable")
                validated_sources.append(SourceSpec(spec.name, clean_url))
        self.sources: Tuple[SourceSpec, ...] = tuple(validated_sources)
        if len({spec.name for spec in self.sources}) != len(self.sources):
            raise ValueError("duplicate source names are not allowed")
        self._fetcher = fetcher
        self._clock = clock
        self._lock = threading.Lock()
        self._last_emitted_ts: Optional[int] = None
        self._entries: Dict[str, _SourceCacheEntry] = {
            spec.name: _SourceCacheEntry() for spec in self.sources
        }

    def _entry_usable(self, entry: _SourceCacheEntry, now_s: float) -> bool:
        if entry.reading is None or entry.fetched_at is None:
            return False
        if now_s - entry.fetched_at > self.max_age_s:
            return False
        ts = float(entry.reading["ts"])
        if now_s - ts > self.max_age_s:
            return False
        if ts - now_s > EVCC_FUTURE_SKEW_S:
            return False
        if entry.valid_until is not None and now_s >= entry.valid_until:
            return False
        return True

    def _entry_fresh(self, entry: _SourceCacheEntry, now_s: float) -> bool:
        if not self._entry_usable(entry, now_s):
            return False
        assert entry.fetched_at is not None
        return 0.0 <= (now_s - entry.fetched_at) < self.cache_s

    def snapshot(
        self,
        now_s: Optional[float] = None,
    ) -> Tuple[Optional[Dict[str, Any]], Dict[str, str]]:
        """Return ``(merged_snapshot, source_errors)``; snapshot is ``None`` if any source is unusable."""
        now = finite_float(self._clock() if now_s is None else now_s, "now_s", minimum=0.0)
        errors: Dict[str, str] = {}
        valid_readings: List[Dict[str, Any]] = []

        with self._lock:
            for spec in self.sources:
                entry = self._entries[spec.name]
                if not self._entry_fresh(entry, now):
                    redacted_target = redact_url(spec.url)
                    try:
                        if spec.name == "smard-renewable":
                            ren_raw = self._fetcher(spec.url, self.timeout_s)
                            redacted_target = redact_url(spec.total_url)
                            total_raw = self._fetcher(spec.total_url, self.timeout_s)
                            redacted_target = "%s, %s" % (
                                redact_url(spec.url),
                                redact_url(spec.total_url),
                            )
                            reading = parse_smard_renewable_share(
                                ren_raw, total_raw, now, max_age_s=self.max_age_s
                            )
                            valid_until: Optional[float] = None
                        else:
                            raw = self._fetcher(spec.url, self.timeout_s)
                            reading, valid_until = _parse_source(
                                spec.name, raw, now, self.max_age_s
                            )
                        reading_ts = int(reading["ts"])
                        if entry.last_ts is not None and reading_ts < entry.last_ts:
                            raise ValueError(
                                "%s: timestamp moved backwards (%d < %d)"
                                % (spec.name, reading_ts, entry.last_ts)
                            )
                    except (ValueError, json.JSONDecodeError) as exc:
                        # Malformed, non-finite, stale, or backwards payloads fail closed immediately.
                        entry.reading = None
                        entry.fetched_at = None
                        entry.valid_until = None
                        entry.last_error = "%s (%s)" % (exc, redacted_target)
                    except (OSError, urllib.error.URLError, http.client.HTTPException) as exc:
                        # Transient transport errors retain a prior snapshot only within max_age_s.
                        entry.last_error = "%s (%s)" % (
                            type(exc).__name__,
                            redacted_target,
                        )
                        if not self._entry_usable(entry, now):
                            entry.reading = None
                            entry.fetched_at = None
                            entry.valid_until = None
                    else:
                        entry.reading = reading
                        entry.fetched_at = now
                        entry.valid_until = valid_until
                        entry.last_ts = int(reading["ts"])
                        entry.last_error = ""

                if entry.last_error:
                    errors[spec.name] = entry.last_error
                if self._entry_usable(entry, now):
                    assert entry.reading is not None
                    valid_readings.append(entry.reading)

            if len(valid_readings) != len(self.sources):
                return None, errors

            merged = merge_readings(valid_readings, default_load_w=self.default_load_w)
            if self._last_emitted_ts is not None and merged["ts"] < self._last_emitted_ts:
                errors["_clock"] = "merged timestamp moved backwards (%d < %d)" % (
                    merged["ts"],
                    self._last_emitted_ts,
                )
                return None, errors
            self._last_emitted_ts = merged["ts"]
            return merged, errors

    def health(self, now_s: Optional[float] = None) -> Dict[str, Any]:
        """Passive readiness view without triggering upstream HTTP fetches."""
        now = finite_float(self._clock() if now_s is None else now_s, "now_s", minimum=0.0)
        with self._lock:
            usable_ages: List[float] = []
            source_states: Dict[str, str] = {}
            for spec in self.sources:
                entry = self._entries[spec.name]
                if self._entry_usable(entry, now):
                    assert entry.reading is not None
                    usable_ages.append(max(0.0, now - float(entry.reading["ts"])))
                    source_states[spec.name] = "fresh" if self._entry_fresh(entry, now) else "cached"
                elif entry.last_error:
                    source_states[spec.name] = "error"
                else:
                    source_states[spec.name] = "cold"
            all_usable = len(usable_ages) == len(self.sources)
            return {
                "ok": True,
                "sources": [spec.name for spec in self.sources],
                "source_states": source_states,
                "has_fresh_snapshot": all_usable,
                "snapshot_age_s": round(min(usable_ages), 1) if all_usable else None,
            }


# ---------------------------------------------------------------------------
# Loopback HTTP server
# ---------------------------------------------------------------------------

def make_handler(cache: GridEnergyCache):
    """Build a ThreadingHTTPServer request handler bound to ``cache``."""

    class GridEnergyHandler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def _send_json(self, status: int, payload: Mapping[str, Any], *, head_only: bool = False) -> None:
            blob = json.dumps(payload, allow_nan=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(blob)))
            self.end_headers()
            if not head_only:
                self.wfile.write(blob)

        def _handle_read(self, *, head_only: bool) -> None:
            path = urllib.parse.urlsplit(self.path).path
            if path == "/healthz":
                self._send_json(200, cache.health(), head_only=head_only)
                return
            if path == "/energy":
                snapshot, _errors = cache.snapshot()
                if snapshot is None:
                    self._send_json(503, {"error": "stale_upstream"}, head_only=head_only)
                    return
                self._send_json(200, snapshot, head_only=head_only)
                return
            self._send_json(404, {"error": "not_found"}, head_only=head_only)

        def do_GET(self) -> None:
            self._handle_read(head_only=False)

        def do_HEAD(self) -> None:
            self._handle_read(head_only=True)

        def _method_not_allowed(self) -> None:
            blob = json.dumps({"error": "method_not_allowed"}, allow_nan=False).encode("utf-8")
            self.send_response(405)
            self.send_header("Allow", "GET, HEAD")
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(blob)))
            self.end_headers()
            self.wfile.write(blob)

        do_POST = _method_not_allowed
        do_PUT = _method_not_allowed
        do_DELETE = _method_not_allowed
        do_PATCH = _method_not_allowed

        def log_message(self, fmt: str, *args: Any) -> None:
            # Stay silent by default so query parameters or client details never log.
            return

    return GridEnergyHandler


def build_sources_from_args(args: argparse.Namespace) -> List[SourceSpec]:
    """Resolve CLI source flags in merge priority order (local meter first)."""
    sources: List[SourceSpec] = []
    if args.evcc_url:
        sources.append(SourceSpec("evcc", validate_upstream_url(args.evcc_url)))

    if args.energy_charts_url and args.energy_charts_country:
        raise ValueError("specify only one of --energy-charts-url or --energy-charts-country")
    ec_url = args.energy_charts_url
    if not ec_url and args.energy_charts_country:
        code = args.energy_charts_country.strip().lower()
        if not COUNTRY_RE.fullmatch(code):
            raise ValueError("invalid --energy-charts-country %r (expected 2-4 lowercase letters)" % code)
        ec_url = ENERGY_CHARTS_TEMPLATE % code
    if ec_url:
        sources.append(SourceSpec("energy-charts", validate_upstream_url(ec_url)))

    smard_ren_url = args.smard_renewable_url
    smard_total_url = args.smard_total_url
    if bool(smard_ren_url) != bool(smard_total_url):
        raise ValueError(
            "--smard-renewable-url/--smard-url and --smard-total-url must be specified together"
        )
    if smard_ren_url and smard_total_url:
        sources.append(
            SourceSpec(
                "smard-renewable",
                validate_upstream_url(smard_ren_url),
                total_url=validate_upstream_url(smard_total_url),
            )
        )

    if args.awattar_url and args.awattar_region:
        raise ValueError("specify only one of --awattar-url or --awattar-region")
    aw_url = args.awattar_url
    if not aw_url and args.awattar_region:
        region = args.awattar_region.strip().lower()
        if region not in AWATTAR_TEMPLATES:
            raise ValueError("unsupported --awattar-region %r (use de or at)" % region)
        aw_url = AWATTAR_TEMPLATES[region]
    if aw_url:
        sources.append(SourceSpec("awattar", validate_upstream_url(aw_url)))

    if args.smard_price_url:
        sources.append(
            SourceSpec("smard-price", validate_upstream_url(args.smard_price_url))
        )

    if not sources:
        raise ValueError(
            "configure at least one source (--energy-charts-url/--energy-charts-country, "
            "--smard-renewable-url + --smard-total-url, --smard-price-url, "
            "--awattar-url/--awattar-region, or --evcc-url)"
        )
    return sources


class _ThreadingHTTPServerV6(ThreadingHTTPServer):
    address_family = socket.AF_INET6


def make_server(host: str, port: int, cache: GridEnergyCache) -> ThreadingHTTPServer:
    """Create a loopback-validated HTTP server supporting both IPv4 and IPv6."""
    server_cls = _ThreadingHTTPServerV6 if ":" in host else ThreadingHTTPServer
    return server_cls((host, port), make_handler(cache))


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description=(
            "Serve Powergate's /energy v2 contract from renewable grid and local "
            "evcc sources (fail-closed if any configured source fails or goes stale)."
        ),
        epilog=(
            "Powergate alignment: Powergate defaults to ENERGY_STALE_MAX=30 for fast "
            "local meters. When consuming 15-minute Energy-Charts/SMARD slots or 300s "
            "cached aWATTar/evcc readings from this exporter, set ENERGY_STALE_MAX=900 "
            "(matching --max-age-s 900; or 3600 for hourly SMARD price feeds) and "
            "POLICY_JSON='{\"allow_green_grid\": true}'."
        ),
    )
    parser.add_argument("--host", default=DEFAULT_HOST,
                        help="bind address (loopback only by default; default: 127.0.0.1)")
    parser.add_argument("--allow-non-loopback", action="store_true",
                        help="explicitly permit binding --host to a non-loopback address")
    parser.add_argument("--port", type=int, default=DEFAULT_PORT,
                        help="listen port (default: 9102)")
    parser.add_argument("--energy-charts-url", default="",
                        help="Fraunhofer Energy-Charts /ren_share_forecast or /signal URL")
    parser.add_argument("--energy-charts-country", default="",
                        help="shorthand Energy-Charts country code (e.g. de, at, fr)")
    parser.add_argument("--smard-renewable-url", "--smard-url", dest="smard_renewable_url",
                        default="",
                        help="Bundesnetzagentur SMARD renewable generation series URL (pair with --smard-total-url)")
    parser.add_argument("--smard-total-url", default="",
                        help="Bundesnetzagentur SMARD total load/generation series URL (pair with --smard-renewable-url)")
    parser.add_argument("--smard-price-url", default="",
                        help="Bundesnetzagentur SMARD day-ahead wholesale price series URL (EUR/MWh)")
    parser.add_argument("--awattar-url", default="",
                        help="aWATTar /v1/marketdata URL")
    parser.add_argument("--awattar-region", default="", choices=("", "de", "at"),
                        help="shorthand aWATTar region (de or at)")
    parser.add_argument("--evcc-url", default="",
                        help="local evcc /api/state URL (combined with grid signals if both set)")
    parser.add_argument("--cache-s", type=float, default=DEFAULT_CACHE_S,
                        help="upstream cache TTL in seconds (default: 300)")
    parser.add_argument("--max-age-s", type=float, default=DEFAULT_MAX_AGE_S,
                        help="maximum reading staleness before failing closed; align Powergate ENERGY_STALE_MAX to this value (default: 900)")
    parser.add_argument("--timeout", type=float, default=DEFAULT_TIMEOUT_S,
                        help="upstream HTTP socket timeout in seconds (max 10; default: 5)")
    parser.add_argument("--default-load-w", type=float, default=DEFAULT_LOAD_W,
                        help="fallback load_w in grid-only mode (default: 120)")
    parser.add_argument("--once", action="store_true",
                        help="fetch once, print /energy JSON to stdout, and exit")
    return parser


def main(argv: Optional[Sequence[str]] = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        if not 0 <= args.port <= 65535:
            raise ValueError("--port must be between 0 and 65535")
        bind_host = validate_bind_host(args.host, allow_non_loopback=args.allow_non_loopback)
        sources = build_sources_from_args(args)
        cache = GridEnergyCache(
            sources,
            cache_s=args.cache_s,
            max_age_s=args.max_age_s,
            timeout_s=args.timeout,
            default_load_w=args.default_load_w,
        )
    except ValueError as exc:
        print("configuration error: %s" % exc, file=sys.stderr)
        return 2

    if args.once:
        snapshot, errors = cache.snapshot()
        if snapshot is None:
            print(json.dumps({"error": "stale_upstream", "sources_failed": len(errors)}),
                  file=sys.stderr)
            return 1
        print(json.dumps(snapshot, allow_nan=False))
        return 0

    server = make_server(bind_host, args.port, cache)
    host_display = "[%s]" % bind_host if ":" in bind_host else bind_host
    bound_port = server.server_address[1]
    print("grid energy exporter listening on http://%s:%d/energy" % (host_display, bound_port))
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
