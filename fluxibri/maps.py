"""Resolve public place names on a local Tachyon worker and preview a local map."""

from __future__ import annotations

from http.client import HTTPConnection, HTTPException
import json
from math import isfinite
from pathlib import Path
import re
import unicodedata
from urllib.parse import urlencode, urlsplit


MAX_PLACES = 3
MAX_PLACE_LENGTH = 120
MAX_GEOCODER_REPLY = 64 * 1024
GEOCODER_TIMEOUT = 2.0


class MapError(ValueError):
    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code


def _place_names(value):
    if not isinstance(value, list) or not 1 <= len(value) <= MAX_PLACES:
        raise MapError("map_input", "Enter one to three places separated by semicolons.")
    names = []
    for item in value:
        if (not isinstance(item, str) or not 0 < len(item) <= MAX_PLACE_LENGTH
                or any(unicodedata.category(char).startswith("C") for char in item)):
            raise MapError("map_input", "Enter short place names or addresses.")
        name = " ".join(item.split())
        if not name or not any(char.isalnum() for char in name):
            raise MapError("map_input", "Enter short place names or addresses.")
        if name not in names:
            names.append(name)
    return names


def _words(value):
    return " ".join(re.findall(r"\w+", value.casefold())) if isinstance(value, str) else ""


def _match(query, properties):
    if properties.get("osm_value") in ("surveillance", "elevator", "subway_entrance"):
        return ""
    name = properties.get("name") or properties.get("street")
    if not isinstance(name, str) or not name:
        return ""
    postcodes = re.findall(r"\b\d{5}\b", query)
    if postcodes and _words(properties.get("postcode")) not in postcodes:
        return ""
    target = _words(query)
    if target != _words(name):
        for field in ("country", "city", "postcode"):
            qualifier = _words(properties.get(field))
            if qualifier:
                target = target.removesuffix(" " + qualifier).removeprefix(qualifier + " ").strip()
    house = properties.get("housenumber")
    street = properties.get("street") or name
    if house and isinstance(street, str) and _words(f"{street} {house}") == target:
        return f"{street} {house}"
    return name if _words(name) == target else ""


def _resolve(endpoint: str, query: str) -> dict:
    origin = urlsplit(endpoint)
    if origin.scheme != "http" or origin.hostname not in ("127.0.0.1", "::1"):
        raise MapError("map_configuration", "Tachyon must run on this device.")
    connection = HTTPConnection(origin.hostname, origin.port or 80, timeout=GEOCODER_TIMEOUT)
    try:
        connection.request("GET", "/api?" + urlencode({"q": query, "limit": 3, "lang": "de"}),
                           headers={"Accept": "application/json"})
        with connection.getresponse() as response:
            if response.status != 200:
                raise MapError("map_unavailable", "Tachyon is unavailable. Try again in a moment.")
            payload = response.read(MAX_GEOCODER_REPLY + 1)
        if len(payload) > MAX_GEOCODER_REPLY:
            raise ValueError("geocoder response too large")
        result = json.loads(payload)
        if not isinstance(result, dict) or not isinstance(result.get("features"), list):
            raise ValueError("geocoder did not return GeoJSON features")
    except MapError:
        raise
    except (OSError, HTTPException, ValueError) as error:
        raise MapError("map_unavailable", "The local Tachyon worker could not return a location.") from error
    finally:
        connection.close()

    matches = []
    for item in result["features"][:3]:
        geometry = item.get("geometry") if isinstance(item, dict) else None
        if not isinstance(geometry, dict) or geometry.get("type") != "Point":
            continue
        point = geometry.get("coordinates")
        if (not isinstance(point, list) or len(point) != 2
                or not all(type(value) in (int, float) and -180 <= value <= 180 and isfinite(value)
                           for value in point)):
            continue
        lon, lat = point
        if abs(lon) > 180 or abs(lat) > 90:
            continue
        properties = item.get("properties")
        if not isinstance(properties, dict) or not (title := _match(query, properties)):
            continue
        title = "".join(char for char in title if not unicodedata.category(char).startswith("C"))
        pin = {"title": " ".join(title.split())[:MAX_PLACE_LENGTH], "lon": lon, "lat": lat}
        matches.append((properties.get("type") != "street", pin))
    if matches:
        return min(matches, key=lambda match: match[0])[1]
    raise MapError("map_place_not_found", f"No location found for {query}. Include the city or postcode.")


def preview(settings: dict, places) -> dict:
    if not settings:
        raise MapError("map_not_configured", "3D maps need a local Tachyon index and map data.")
    from .map_geometry import MapGeometryError, scene

    names = _place_names(places)
    pins = [_resolve(settings["geocoder_url"], query) for query in names]
    try:
        result = scene(Path(settings["geometry"]), pins)
    except MapGeometryError as error:
        raise MapError("map_no_geometry", str(error)) from error
    for marker, pin in zip(result["pins"], pins):
        marker.update(lon=pin["lon"], lat=pin["lat"])
    return result
