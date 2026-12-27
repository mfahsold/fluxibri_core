"""Structured weather forecasts via BrightSky (DWD) and Open-Meteo.

Pure stdlib implementation: no API keys, no third-party dependencies, and
fail-closed behavior when a location is missing, ambiguous, out of range, or
upstream JSON is invalid or unreachable.
"""

from __future__ import annotations

from collections import Counter
from dataclasses import dataclass
import datetime as _datetime
import ipaddress
import json
import math
import os
import re
import socket
import ssl
from typing import Any, Callable, Dict, List, Mapping, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

_USER_AGENT = "Fluxibri/1.0 (+https://github.com/mfahsold/fluxibri_core)"
_MAX_RESPONSE_BYTES = 2 * 1024 * 1024
_MAX_LOCATION_CHARS = 120
_MAX_FORECAST_DAYS = 7

_GEOCODE_ENDPOINT = "https://geocoding-api.open-meteo.com/v1/search"
_BRIGHTSKY_ENDPOINT = "https://api.brightsky.dev/weather"
_OPEN_METEO_ENDPOINT = "https://api.open-meteo.com/v1/forecast"

_BRIGHTSKY_SOURCE_URL = "https://brightsky.dev"
_OPEN_METEO_SOURCE_URL = "https://open-meteo.com"

_CA_BUNDLE_CANDIDATES = (
    "/opt/homebrew/etc/ca-certificates/cert.pem",
    "/usr/local/etc/ca-certificates/cert.pem",
    "/etc/ssl/certs/ca-certificates.crt",
)

# Relative/deictic placeholders that name no concrete city.
_PLACEHOLDER_LOCATIONS = frozenset({
    "hier",
    "bei uns",
    "bei mir",
    "vor ort",
    "draussen",
    "draußen",
    "standort",
    "mein standort",
    "unser standort",
    "aktueller standort",
    "mein ort",
    "unser ort",
    "meine position",
    "hier in meiner position",
    "in meiner position",
    "in meiner nähe",
    "in meiner naehe",
    "in der nähe",
    "in der naehe",
    "zuhause",
    "zu hause",
    "unbekannt",
    "here",
    "current location",
    "my location",
    "my position",
    "location",
})

_WEEKDAYS_DE = (
    "Montag",
    "Dienstag",
    "Mittwoch",
    "Donnerstag",
    "Freitag",
    "Samstag",
    "Sonntag",
)

_BRIGHTSKY_ICONS_DE: Dict[str, str] = {
    "clear-day": "Sonnig",
    "clear-night": "Klar",
    "partly-cloudy-day": "Teilweise bewölkt",
    "partly-cloudy-night": "Teilweise bewölkt",
    "cloudy": "Bewölkt",
    "fog": "Nebel",
    "wind": "Windig",
    "rain": "Regen",
    "sleet": "Schneeregen",
    "snow": "Schneefall",
    "hail": "Hagel",
    "thunderstorm": "Gewitter",
}

_BRIGHTSKY_CONDITIONS_DE: Dict[str, str] = {
    "dry": "Trocken",
    "fog": "Nebel",
    "rain": "Regen",
    "sleet": "Schneeregen",
    "snow": "Schneefall",
    "hail": "Hagel",
    "thunderstorm": "Gewitter",
}

_BRIGHTSKY_SEVERITY = {
    "thunderstorm": 6,
    "hail": 5,
    "snow": 4,
    "sleet": 4,
    "rain": 3,
    "fog": 2,
    "wind": 1,
}

_WMO_CODES_DE: Dict[int, str] = {
    0: "Klar",
    1: "Überwiegend klar",
    2: "Teilweise bewölkt",
    3: "Bewölkt",
    45: "Nebel",
    48: "Reifnebel",
    51: "Leichter Nieselregen",
    53: "Mäßiger Nieselregen",
    55: "Starker Nieselregen",
    56: "Leichter gefrierender Nieselregen",
    57: "Starker gefrierender Nieselregen",
    61: "Leichter Regen",
    63: "Mäßiger Regen",
    65: "Starker Regen",
    66: "Leichter gefrierender Regen",
    67: "Starker gefrierender Regen",
    71: "Leichter Schneefall",
    73: "Mäßiger Schneefall",
    75: "Starker Schneefall",
    77: "Schneegriesel",
    80: "Leichte Regenschauer",
    81: "Mäßige Regenschauer",
    82: "Starke Regenschauer",
    85: "Leichte Schneeschauer",
    86: "Starke Schneeschauer",
    95: "Gewitter",
    96: "Gewitter mit leichtem Hagel",
    99: "Gewitter mit starkem Hagel",
}

_ISO_DATE_RE = re.compile(r"^(\d{4})-(\d{2})-(\d{2})$")
_DE_DATE_RE = re.compile(r"^(\d{1,2})\.(\d{1,2})\.(\d{4})$")


@dataclass(frozen=True)
class WeatherResult:
    ok: bool
    text: str
    place: str = ""
    source_title: str = ""
    source_url: str = ""
    source_excerpt: str = ""
    error_code: str = ""


class _ProviderUnavailable(RuntimeError):
    """Network, timeout, or HTTP error talking to an upstream weather service."""


class _InvalidProviderResponse(ValueError):
    """Malformed, incomplete, or non-numeric upstream weather payload."""


def _is_finite_number(value: Any) -> bool:
    return (
        not isinstance(value, bool)
        and isinstance(value, (int, float))
        and math.isfinite(float(value))
    )


def _is_de_bbox(lat: float, lon: float) -> bool:
    """True for Germany and immediate DACH border coordinates covered by DWD/BrightSky."""
    return 47.0 <= lat <= 55.2 and 5.8 <= lon <= 15.2


def _ssl_context() -> ssl.SSLContext:
    env_ca = os.environ.get("SSL_CERT_FILE", "").strip()
    if env_ca and os.path.isfile(env_ca):
        return ssl.create_default_context(cafile=env_ca)
    try:
        import certifi  # type: ignore[import-not-found]
        ca = certifi.where()
        if ca and os.path.isfile(ca):
            return ssl.create_default_context(cafile=ca)
    except Exception:
        pass
    for candidate in _CA_BUNDLE_CANDIDATES:
        if os.path.isfile(candidate):
            return ssl.create_default_context(cafile=candidate)
    return ssl.create_default_context()


def _is_public_https_url(url: str) -> bool:
    try:
        parsed = urllib.parse.urlsplit(url)
    except ValueError:
        return False
    if parsed.scheme != "https" or not parsed.hostname or parsed.username or parsed.password:
        return False
    try:
        infos = socket.getaddrinfo(parsed.hostname, None)
    except OSError:
        return False
    seen = False
    for info in infos:
        raw_ip = str(info[4][0]).split("%", 1)[0]
        try:
            ip = ipaddress.ip_address(raw_ip)
        except ValueError:
            return False
        if ip.version == 6 and ip.ipv4_mapped is not None:
            ip = ip.ipv4_mapped
        if (
            not ip.is_global
            or ip.is_private
            or ip.is_loopback
            or ip.is_link_local
            or ip.is_multicast
            or ip.is_unspecified
            or ip.is_reserved
        ):
            return False
        seen = True
    return seen


def _default_fetch_json(url: str, timeout: float = 10.0) -> Any:
    if not _is_public_https_url(url):
        raise _ProviderUnavailable("refused non-public weather endpoint")
    request = urllib.request.Request(
        url,
        headers={
            "User-Agent": _USER_AGENT,
            "Accept": "application/json",
        },
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout, context=_ssl_context()) as response:
            payload = response.read(_MAX_RESPONSE_BYTES + 1)
    except (urllib.error.URLError, TimeoutError, OSError) as error:
        raise _ProviderUnavailable(str(error)) from error
    if len(payload) > _MAX_RESPONSE_BYTES:
        raise _InvalidProviderResponse("weather response exceeds size limit")
    try:
        return json.loads(payload.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as error:
        raise _InvalidProviderResponse("weather response is not valid JSON") from error


def _call_json(fetch_json: Callable[[str, float], Any], url: str, timeout: float) -> Any:
    try:
        return fetch_json(url, timeout)
    except (_ProviderUnavailable, _InvalidProviderResponse):
        raise
    except (urllib.error.URLError, TimeoutError, OSError) as error:
        raise _ProviderUnavailable(str(error)) from error
    except ValueError as error:
        raise _InvalidProviderResponse(str(error)) from error


def _parse_target_date(raw: str) -> Optional[_datetime.date]:
    text = str(raw or "").strip()
    if not text:
        return None
    iso = _ISO_DATE_RE.fullmatch(text)
    if iso:
        try:
            return _datetime.date(int(iso[1]), int(iso[2]), int(iso[3]))
        except ValueError:
            return None
    de = _DE_DATE_RE.fullmatch(text)
    if de:
        try:
            return _datetime.date(int(de[3]), int(de[2]), int(de[1]))
        except ValueError:
            return None
    return None


def _clean_location(value: str) -> str:
    cleaned = " ".join(str(value or "").split()).strip(" ,.;:!?\"'„“«»")
    if not cleaned or len(cleaned) > _MAX_LOCATION_CHARS:
        return ""
    if any(ord(ch) < 32 or ord(ch) == 127 for ch in cleaned):
        return ""
    if cleaned.casefold() in _PLACEHOLDER_LOCATIONS:
        return ""
    return cleaned


def _extract_config_location(
    config_location: Optional[Mapping[str, Any]],
) -> Tuple[str, Optional[float], Optional[float], str]:
    if not isinstance(config_location, Mapping):
        return "", None, None, ""
    city = _clean_location(str(config_location.get("city") or ""))
    raw_lat = config_location.get("lat")
    raw_lon = config_location.get("lon")
    lat = float(raw_lat) if _is_finite_number(raw_lat) and -90.0 <= float(raw_lat) <= 90.0 else None
    lon = float(raw_lon) if _is_finite_number(raw_lon) and -180.0 <= float(raw_lon) <= 180.0 else None
    if (lat is None) != (lon is None):
        lat, lon = None, None
    tz = str(config_location.get("timezone") or "").strip()
    return city, lat, lon, tz


def _geocode_place(
    query: str,
    fetch_json: Callable[[str, float], Any],
    timeout: float,
    *,
    maps_config: Optional[Mapping[str, Any]] = None,
) -> Tuple[float, float, str, str]:
    if isinstance(maps_config, Mapping) and maps_config.get("geocoder_url"):
        try:
            from .maps import MapError, _resolve as resolve_tachyon

            pin = resolve_tachyon(str(maps_config["geocoder_url"]), query)
            lat = float(pin["lat"])
            lon = float(pin["lon"])
            label = str(pin.get("title") or query).strip() or query
            tz = "Europe/Berlin" if _is_de_bbox(lat, lon) else "auto"
            return lat, lon, label, tz
        except (MapError, OSError, ValueError):
            pass

    params = urllib.parse.urlencode({
        "name": query,
        "count": 1,
        "language": "de",
        "format": "json",
    })
    data = _call_json(fetch_json, f"{_GEOCODE_ENDPOINT}?{params}", timeout)
    if not isinstance(data, Mapping):
        raise _InvalidProviderResponse("geocoding response must be a JSON object")
    results = data.get("results")
    if results is None:
        return math.nan, math.nan, "", ""
    if not isinstance(results, list):
        raise _InvalidProviderResponse("geocoding results must be a list")
    if not results:
        return math.nan, math.nan, "", ""
    first = results[0]
    if not isinstance(first, Mapping):
        raise _InvalidProviderResponse("geocoding entry must be an object")
    lat_raw = first.get("latitude")
    lon_raw = first.get("longitude")
    if not (_is_finite_number(lat_raw) and _is_finite_number(lon_raw)):
        raise _InvalidProviderResponse("geocoding coordinates missing or invalid")
    lat = float(lat_raw)
    lon = float(lon_raw)
    if not (-90.0 <= lat <= 90.0 and -180.0 <= lon <= 180.0):
        raise _InvalidProviderResponse("geocoding coordinates out of range")
    name = str(first.get("name") or query).strip() or query
    country = str(first.get("country") or "").strip()
    admin1 = str(first.get("admin1") or "").strip()
    parts = [name]
    if admin1 and admin1.casefold() != name.casefold() and not country:
        parts.append(admin1)
    if country and country.casefold() != name.casefold():
        parts.append(country)
    tz = str(first.get("timezone") or "").strip() or ("Europe/Berlin" if _is_de_bbox(lat, lon) else "auto")
    return lat, lon, ", ".join(parts), tz


def _format_mm(value: float) -> str:
    return f"{max(0.0, value):.1f}".replace(".", ",")


def _format_day_header(day: _datetime.date) -> str:
    return f"{_WEEKDAYS_DE[day.weekday()]}, {day.strftime('%d.%m.%Y')}"


def _dominant_brightsky_label(rows: Sequence[Mapping[str, Any]]) -> str:
    daytime = [row for row in rows if 6 <= row["hour"] <= 21] or list(rows)
    severe: List[Tuple[int, str]] = []
    icons: List[str] = []
    for row in daytime:
        icon = row.get("icon") or ""
        cond = row.get("condition") or ""
        if icon in _BRIGHTSKY_SEVERITY:
            severe.append((_BRIGHTSKY_SEVERITY[icon], icon))
        elif cond in _BRIGHTSKY_SEVERITY:
            severe.append((_BRIGHTSKY_SEVERITY[cond], cond))
        if icon in _BRIGHTSKY_ICONS_DE:
            icons.append(icon)
        elif cond in _BRIGHTSKY_CONDITIONS_DE:
            icons.append(cond)
    if severe:
        top_key = max(severe, key=lambda item: item[0])[1]
        return _BRIGHTSKY_ICONS_DE.get(top_key) or _BRIGHTSKY_CONDITIONS_DE.get(top_key, "Wechselhaft")
    if icons:
        common = Counter(icons).most_common(1)[0][0]
        return _BRIGHTSKY_ICONS_DE.get(common) or _BRIGHTSKY_CONDITIONS_DE.get(common, "Bewölkt")
    return "Keine Angabe zur Wetterlage"


def _snapshot_parts(rows: Sequence[Mapping[str, Any]]) -> str:
    targets = (("Morgens", 8), ("Mittags", 14), ("Abends", 20))
    pieces: List[str] = []
    for label, target_hour in targets:
        best = None
        best_dist = 3
        for row in rows:
            temp = row.get("temperature")
            if temp is None:
                continue
            dist = abs(row["hour"] - target_hour)
            if dist < best_dist:
                best_dist = dist
                best = temp
        if best is not None:
            pieces.append(f"{label} {round(best)} °C")
    return ", ".join(pieces)


def _fetch_brightsky(
    lat: float,
    lon: float,
    target_dates: Sequence[_datetime.date],
    tz: str,
    fetch_json: Callable[[str, float], Any],
    timeout: float,
) -> Tuple[List[Dict[str, Any]], str]:
    start_day = min(target_dates)
    end_day = max(target_dates)
    query_tz = tz if tz and tz != "auto" else "Europe/Berlin"
    params = urllib.parse.urlencode({
        "lat": f"{lat:.4f}",
        "lon": f"{lon:.4f}",
        "date": start_day.isoformat(),
        "last_date": (end_day + _datetime.timedelta(days=1)).isoformat(),
        "tz": query_tz,
    })
    data = _call_json(fetch_json, f"{_BRIGHTSKY_ENDPOINT}?{params}", timeout)
    if not isinstance(data, Mapping):
        raise _InvalidProviderResponse("BrightSky response must be a JSON object")
    weather_rows = data.get("weather")
    if not isinstance(weather_rows, list) or not weather_rows:
        raise _InvalidProviderResponse("BrightSky returned no weather records")

    by_day: Dict[_datetime.date, List[Dict[str, Any]]] = {}
    wanted = set(target_dates)
    for item in weather_rows:
        if not isinstance(item, Mapping):
            continue
        ts_raw = item.get("timestamp")
        if not isinstance(ts_raw, str) or len(ts_raw) < 13:
            continue
        day = _parse_target_date(ts_raw[:10])
        if day is None or day not in wanted:
            continue
        try:
            hour = int(ts_raw[11:13])
        except ValueError:
            continue
        temp_raw = item.get("temperature")
        temp = float(temp_raw) if _is_finite_number(temp_raw) else None
        precip_raw = item.get("precipitation")
        precip = float(precip_raw) if _is_finite_number(precip_raw) else None
        prob_raw = item.get("precipitation_probability")
        if not _is_finite_number(prob_raw):
            prob_raw = item.get("precipitation_probability_6h")
        prob = float(prob_raw) if _is_finite_number(prob_raw) else None
        wind_raw = item.get("wind_speed")
        wind = float(wind_raw) if _is_finite_number(wind_raw) else None
        gust_raw = item.get("wind_gust_speed")
        gust = float(gust_raw) if _is_finite_number(gust_raw) else None
        by_day.setdefault(day, []).append({
            "hour": hour,
            "temperature": temp,
            "precipitation": precip,
            "precip_prob": prob,
            "wind": wind,
            "gust": gust,
            "icon": str(item.get("icon") or "").strip().lower(),
            "condition": str(item.get("condition") or "").strip().lower(),
        })

    summaries: List[Dict[str, Any]] = []
    for day in target_dates:
        rows = by_day.get(day) or []
        temps = [r["temperature"] for r in rows if r["temperature"] is not None]
        if not temps:
            continue
        precips = [r["precipitation"] for r in rows if r["precipitation"] is not None]
        probs = [r["precip_prob"] for r in rows if r["precip_prob"] is not None]
        winds = [r["wind"] for r in rows if r["wind"] is not None]
        summaries.append({
            "date": day,
            "condition": _dominant_brightsky_label(rows),
            "temp_min": min(temps),
            "temp_max": max(temps),
            "apparent_min": None,
            "apparent_max": None,
            "precip_sum": sum(precips) if precips else 0.0,
            "precip_prob": max(probs) if probs else None,
            "wind_max": max(winds) if winds else None,
            "snapshot": _snapshot_parts(rows),
        })

    if not summaries:
        raise _InvalidProviderResponse("BrightSky returned no usable temperatures for target dates")

    station = ""
    sources = data.get("sources")
    if isinstance(sources, list):
        for src in sources:
            if isinstance(src, Mapping) and isinstance(src.get("station_name"), str) and src["station_name"].strip():
                station = src["station_name"].strip()
                break
    return summaries, station


def _fetch_open_meteo(
    lat: float,
    lon: float,
    target_dates: Sequence[_datetime.date],
    forecast_days: int,
    fetch_json: Callable[[str, float], Any],
    timeout: float,
) -> Tuple[List[Dict[str, Any]], str]:
    params = urllib.parse.urlencode({
        "latitude": f"{lat:.4f}",
        "longitude": f"{lon:.4f}",
        "daily": ",".join((
            "weather_code",
            "temperature_2m_max",
            "temperature_2m_min",
            "apparent_temperature_max",
            "apparent_temperature_min",
            "precipitation_sum",
            "precipitation_probability_max",
            "wind_speed_10m_max",
        )),
        "timezone": "auto",
        "forecast_days": forecast_days,
    })
    data = _call_json(fetch_json, f"{_OPEN_METEO_ENDPOINT}?{params}", timeout)
    if not isinstance(data, Mapping):
        raise _InvalidProviderResponse("Open-Meteo response must be a JSON object")
    daily = data.get("daily")
    if not isinstance(daily, Mapping):
        raise _InvalidProviderResponse("Open-Meteo response lacks daily forecast block")
    times = daily.get("time")
    t_max_list = daily.get("temperature_2m_max")
    t_min_list = daily.get("temperature_2m_min")
    if (
        not isinstance(times, list)
        or not times
        or not isinstance(t_max_list, list)
        or not isinstance(t_min_list, list)
        or len(t_max_list) != len(times)
        or len(t_min_list) != len(times)
    ):
        raise _InvalidProviderResponse("Open-Meteo daily arrays are missing or misaligned")

    codes = daily.get("weather_code") if isinstance(daily.get("weather_code"), list) else []
    app_max_list = daily.get("apparent_temperature_max") if isinstance(daily.get("apparent_temperature_max"), list) else []
    app_min_list = daily.get("apparent_temperature_min") if isinstance(daily.get("apparent_temperature_min"), list) else []
    precip_list = daily.get("precipitation_sum") if isinstance(daily.get("precipitation_sum"), list) else []
    prob_list = daily.get("precipitation_probability_max") if isinstance(daily.get("precipitation_probability_max"), list) else []
    wind_list = daily.get("wind_speed_10m_max") if isinstance(daily.get("wind_speed_10m_max"), list) else []

    by_day: Dict[_datetime.date, Dict[str, Any]] = {}
    for idx, raw_day in enumerate(times):
        if not isinstance(raw_day, str):
            continue
        day = _parse_target_date(raw_day[:10])
        if day is None:
            continue
        tmax = t_max_list[idx]
        tmin = t_min_list[idx]
        if not (_is_finite_number(tmax) and _is_finite_number(tmin)):
            continue
        code_raw = codes[idx] if idx < len(codes) else None
        condition = (
            _WMO_CODES_DE.get(int(code_raw), "Wechselhaft")
            if _is_finite_number(code_raw)
            else "Keine Angabe zur Wetterlage"
        )
        app_max = float(app_max_list[idx]) if idx < len(app_max_list) and _is_finite_number(app_max_list[idx]) else None
        app_min = float(app_min_list[idx]) if idx < len(app_min_list) and _is_finite_number(app_min_list[idx]) else None
        precip = float(precip_list[idx]) if idx < len(precip_list) and _is_finite_number(precip_list[idx]) else None
        prob = float(prob_list[idx]) if idx < len(prob_list) and _is_finite_number(prob_list[idx]) else None
        wind = float(wind_list[idx]) if idx < len(wind_list) and _is_finite_number(wind_list[idx]) else None
        by_day[day] = {
            "date": day,
            "condition": condition,
            "temp_min": float(tmin),
            "temp_max": float(tmax),
            "apparent_min": app_min,
            "apparent_max": app_max,
            "precip_sum": precip,
            "precip_prob": prob,
            "wind_max": wind,
            "snapshot": "",
        }

    summaries = [by_day[d] for d in target_dates if d in by_day]
    if not summaries:
        raise _InvalidProviderResponse("Open-Meteo returned no usable daily values for target dates")
    tz_label = str(data.get("timezone") or "").strip()
    return summaries, tz_label


def _format_day_line(row: Mapping[str, Any]) -> str:
    header = _format_day_header(row["date"])
    parts = [
        f"{row['condition']}",
        f"Min {round(row['temp_min'])} °C / Max {round(row['temp_max'])} °C",
    ]
    if row.get("apparent_min") is not None and row.get("apparent_max") is not None:
        parts[-1] += f" (gefühlt {round(row['apparent_min'])} bis {round(row['apparent_max'])} °C)"
    precip = row.get("precip_sum")
    prob = row.get("precip_prob")
    if precip is not None and prob is not None:
        parts.append(f"Niederschlag {_format_mm(precip)} mm ({round(prob)} %)")
    elif precip is not None:
        parts.append(f"Niederschlag {_format_mm(precip)} mm")
    elif prob is not None:
        parts.append(f"Regenwahrscheinlichkeit {round(prob)} %")
    wind = row.get("wind_max")
    if wind is not None:
        parts.append(f"Wind bis {round(wind)} km/h")
    line = f"{header}: " + ", ".join(parts)
    snapshot = str(row.get("snapshot") or "").strip()
    if snapshot:
        line += f" ({snapshot})"
    return line


def _build_success(
    place: str,
    provider_name: str,
    source_url: str,
    tz: str,
    summaries: Sequence[Mapping[str, Any]],
    *,
    station: str = "",
) -> WeatherResult:
    day_lines = [_format_day_line(row) for row in summaries]
    meta_parts = [f"Quelle: {provider_name}"]
    if station:
        meta_parts.append(f"Station: {station}")
    if tz and tz != "auto":
        meta_parts.append(f"Zeitzone: {tz}")
    heading = f"Wettervorhersage für {place} ({', '.join(meta_parts)}):"
    text = heading + "\n" + "\n".join(f"- {line}" for line in day_lines)
    excerpt = " | ".join(day_lines)[:240].rstrip()
    title = f"{provider_name} Wettervorhersage — {place}"
    return WeatherResult(
        ok=True,
        text=text,
        place=place,
        source_title=title,
        source_url=source_url,
        source_excerpt=excerpt,
        error_code="",
    )


def run_weather_forecast(
    location: str = "",
    *,
    days: int = 3,
    date: str = "",
    config_location: Optional[Mapping[str, Any]] = None,
    now: Optional[_datetime.datetime] = None,
    fetch_json: Optional[Callable[[str, float], Any]] = None,
    timeout: float = 10.0,
    maps_config: Optional[Mapping[str, Any]] = None,
) -> WeatherResult:
    """Return a structured, fail-closed German weather forecast."""
    current = now or _datetime.datetime.now()
    today = current.date()

    # Validate target date / days window before making any network calls.
    raw_date = str(date or "").strip()
    if raw_date:
        target = _parse_target_date(raw_date)
        if target is None:
            return WeatherResult(
                ok=False,
                text="Ungültiges Datum für die Wettervorhersage. Bitte verwende das Format YYYY-MM-DD (heute bis +7 Tage).",
                error_code="date_out_of_range",
            )
        delta = (target - today).days
        if delta < 0 or delta > _MAX_FORECAST_DAYS:
            return WeatherResult(
                ok=False,
                text=(
                    f"Für das Datum {target.strftime('%d.%m.%Y')} liegt keine Vorhersage vor. "
                    f"Verfügbar sind nur Daten von heute ({today.strftime('%d.%m.%Y')}) bis maximal 7 Tage im Voraus."
                ),
                error_code="date_out_of_range",
            )
        target_dates = [target]
        open_meteo_days = max(7, delta + 1)
    else:
        if isinstance(days, bool) or not isinstance(days, int):
            try:
                days = int(days)
            except (TypeError, ValueError):
                days = 3
        if days < 1 or days > _MAX_FORECAST_DAYS:
            return WeatherResult(
                ok=False,
                text="Die Wettervorhersage unterstützt nur 1 bis 7 Tage ab heute.",
                error_code="date_out_of_range",
            )
        target_dates = [today + _datetime.timedelta(days=offset) for offset in range(days)]
        open_meteo_days = 7

    explicit_place = _clean_location(location)
    cfg_city, cfg_lat, cfg_lon, cfg_tz = _extract_config_location(config_location)
    do_fetch = fetch_json or _default_fetch_json

    lat: Optional[float] = None
    lon: Optional[float] = None
    place_label = ""
    tz = ""

    if explicit_place:
        try:
            g_lat, g_lon, g_label, g_tz = _geocode_place(
                explicit_place, do_fetch, timeout, maps_config=maps_config
            )
        except _ProviderUnavailable:
            return WeatherResult(
                ok=False,
                text=f"Die Ortssuche für „{explicit_place}“ ist momentan nicht erreichbar. Bitte versuche es später erneut.",
                error_code="provider_unavailable",
            )
        except _InvalidProviderResponse:
            return WeatherResult(
                ok=False,
                text=f"Die Ortssuche für „{explicit_place}“ lieferte eine ungültige Antwort.",
                error_code="invalid_response",
            )
        if math.isnan(g_lat) or math.isnan(g_lon):
            return WeatherResult(
                ok=False,
                text=f"Der Ort „{explicit_place}“ konnte nicht eindeutig gefunden werden. Bitte nenne eine Stadt oder Postleitzahl.",
                error_code="place_not_found",
            )
        lat, lon, place_label, tz = g_lat, g_lon, g_label, g_tz
    elif cfg_lat is not None and cfg_lon is not None:
        lat, lon = cfg_lat, cfg_lon
        place_label = cfg_city or f"{lat:.2f}, {lon:.2f}"
        tz = cfg_tz or ("Europe/Berlin" if _is_de_bbox(lat, lon) else "auto")
    elif cfg_city:
        try:
            g_lat, g_lon, g_label, g_tz = _geocode_place(
                cfg_city, do_fetch, timeout, maps_config=maps_config
            )
        except _ProviderUnavailable:
            return WeatherResult(
                ok=False,
                text=f"Die Ortssuche für den konfigurierten Standort „{cfg_city}“ ist momentan nicht erreichbar.",
                error_code="provider_unavailable",
            )
        except _InvalidProviderResponse:
            return WeatherResult(
                ok=False,
                text=f"Die Ortssuche für den konfigurierten Standort „{cfg_city}“ lieferte eine ungültige Antwort.",
                error_code="invalid_response",
            )
        if math.isnan(g_lat) or math.isnan(g_lon):
            return WeatherResult(
                ok=False,
                text=f"Der konfigurierte Standort „{cfg_city}“ konnte nicht gefunden werden. Bitte nenne einen Ort.",
                error_code="place_not_found",
            )
        lat, lon, place_label, tz = g_lat, g_lon, g_label, cfg_tz or g_tz
    else:
        return WeatherResult(
            ok=False,
            text="Für die Wettervorhersage fehlt der Ort. Bitte nenne eine Stadt (oder konfiguriere einen Standort).",
            error_code="location_required",
        )

    assert lat is not None and lon is not None

    if _is_de_bbox(lat, lon):
        try:
            summaries, station = _fetch_brightsky(lat, lon, target_dates, tz, do_fetch, timeout)
            return _build_success(
                place_label,
                "BrightSky / DWD",
                _BRIGHTSKY_SOURCE_URL,
                tz if tz and tz != "auto" else "Europe/Berlin",
                summaries,
                station=station,
            )
        except (_ProviderUnavailable, _InvalidProviderResponse):
            # Fall back to Open-Meteo cleanly when BrightSky is unavailable or incomplete.
            pass

    try:
        summaries, om_tz = _fetch_open_meteo(lat, lon, target_dates, open_meteo_days, do_fetch, timeout)
    except _ProviderUnavailable:
        return WeatherResult(
            ok=False,
            text=f"Der Wetterdienst für {place_label} ist momentan nicht erreichbar. Bitte versuche es später erneut.",
            place=place_label,
            error_code="provider_unavailable",
        )
    except _InvalidProviderResponse:
        return WeatherResult(
            ok=False,
            text=f"Der Wetterdienst für {place_label} lieferte unvollständige oder ungültige Daten.",
            place=place_label,
            error_code="invalid_response",
        )

    return _build_success(
        place_label,
        "Open-Meteo",
        _OPEN_METEO_SOURCE_URL,
        om_tz or tz,
        summaries,
    )
