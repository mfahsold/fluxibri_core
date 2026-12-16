"""Build a bounded metric map scene from an installed WGS84 GeoJSON pack."""

from __future__ import annotations

from dataclasses import dataclass
import json
import math
import os
from pathlib import Path
import re
import stat
import unicodedata

MAX_PACK_BYTES = 24 * 1024 * 1024
MAX_PACK_FEATURES = 20_000
MAX_PATH_POINTS = 4_096
MAX_PINS = 4
MIN_SPAN_M = 640
MAX_SPAN_M = 2_400
PADDING_M = 140
METERS_PER_DEGREE = math.pi * 6_371_008.8 / 180
ATTRIBUTION = "© OpenStreetMap contributors"
HEIGHT = re.compile(r"([0-9]+(?:[.,][0-9]+)?)\s*(m|ft)?", re.IGNORECASE)
LAYER_ORDER = {"water": 0, "park": 1, "road": 2, "building": 3}
# Reserve space for each map layer in a dense city. Footpaths alone can
# otherwise exhaust the entire scene budget before any buildings are drawn.
LAYER_LIMITS = {"water": (24, 2400), "park": (55, 2000),
                "road": (300, 2800), "building": (341, 4800)}
MAIN_ROADS = frozenset({"motorway", "trunk", "primary", "secondary", "tertiary",
                        "residential", "unclassified", "living_street", "pedestrian"})


class MapGeometryError(ValueError):
    """The local map pack cannot render the selected places."""


@dataclass(frozen=True)
class _Part:
    kind: str
    height: float
    estimated: bool
    rings: tuple
    bounds: tuple
    minor_road: bool = False


def _read_pack(path):
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NONBLOCK)
        try:
            info = os.fstat(fd)
            if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_PACK_BYTES:
                raise MapGeometryError("Use a regular GeoJSON pack up to 24 MiB.")
            with os.fdopen(fd, "rb", closefd=False) as handle:
                contents = handle.read(MAX_PACK_BYTES + 1)
        finally:
            os.close(fd)
    except OSError as error:
        raise MapGeometryError("The local map data pack is unavailable.") from error
    if len(contents) > MAX_PACK_BYTES:
        raise MapGeometryError("Use a regular GeoJSON pack up to 24 MiB.")
    try:
        data = json.loads(contents)
    except (ValueError, RecursionError) as error:
        raise MapGeometryError("The local map pack contains invalid GeoJSON.") from error
    if not isinstance(data, dict) or data.get("type") != "FeatureCollection":
        raise MapGeometryError("The local map pack must be a GeoJSON FeatureCollection.")
    features = data.get("features")
    if not isinstance(features, list) or not 0 < len(features) <= MAX_PACK_FEATURES:
        raise MapGeometryError("The local map pack must contain 1 to 20,000 features.")
    return data


def _text(value, limit):
    if not isinstance(value, str):
        return ""
    words = " ".join(value[:limit * 2].split())
    return "".join(c for c in words if unicodedata.category(c)[0] != "C")[:limit]


def _point(lon, lat):
    if (type(lon) not in (int, float) or type(lat) not in (int, float)
            or not -180 <= lon <= 180 or not -85 <= lat <= 85):
        return None
    return float(lon), float(lat)


def _pins(values):
    if not isinstance(values, (tuple, list)) or not 1 <= len(values) <= MAX_PINS:
        raise MapGeometryError("Choose one to four places for a local map.")
    points = []
    for pin in values:
        if not isinstance(pin, dict):
            raise MapGeometryError("The map contains an invalid place.")
        point = _point(pin.get("lon"), pin.get("lat"))
        title = _text(pin.get("title"), 120)
        if point is None or not title:
            raise MapGeometryError("The map contains an invalid place.")
        points.append((title, point))
    return points


def _bounds(points):
    xs, ys = zip(*points)
    return min(xs), min(ys), max(xs), max(ys)


def _coverage(data, parts):
    if "bbox" not in data:
        bounds = [min(item.bounds[0] for item in parts), min(item.bounds[1] for item in parts),
                  max(item.bounds[2] for item in parts), max(item.bounds[3] for item in parts)]
    else:
        bounds = data["bbox"]
    if (not isinstance(bounds, list) or len(bounds) != 4
            or _point(*bounds[:2]) is None or _point(*bounds[2:]) is None
            or not bounds[0] < bounds[2] or not bounds[1] < bounds[3]):
        raise MapGeometryError("The local map pack has invalid coverage bounds.")
    return bounds


def _kind(tags):
    kind = tags.get("kind")
    if isinstance(kind, str) and kind in LAYER_ORDER:
        return kind
    if any(isinstance(tags.get(tag), str) and tags[tag] not in ("", "no")
           for tag in ("building", "building:part")):
        return "building"
    if (tags.get("natural") == "water" or tags.get("waterway") == "riverbank"
            or tags.get("landuse") == "reservoir"):
        return "water"
    if (tags.get("leisure") in ("park", "garden", "nature_reserve", "recreation_ground")
            or tags.get("landuse") in ("grass", "forest", "recreation_ground")
            or tags.get("natural") in ("grassland", "wood")):
        return "park"
    road = tags.get("highway")
    if isinstance(road, str) and road not in ("", "no", "proposed", "construction"):
        return "road"
    return ""


def _height(tags):
    raw = tags.get("height")
    match = HEIGHT.fullmatch(str(raw).strip()[:40]) if isinstance(raw, (str, int, float)) else None
    if match:
        amount = float(match[1].replace(",", "."))
        meters = amount * 0.3048 if (match[2] or "").lower() == "ft" else amount
        if 0 < meters <= 1200:
            return meters, False
    levels = tags.get("building:levels")
    try:
        amount = float(str(levels).replace(",", ".")[:40]) * 3
    except ValueError:
        amount = 0
    return (amount if 0 < amount <= 1200 else 8.0), True


def _path(raw, closed):
    if not isinstance(raw, list) or not (4 if closed else 2) <= len(raw) <= MAX_PATH_POINTS:
        return ()
    points = []
    for item in raw:
        point = _point(*item[:2]) if isinstance(item, list) and len(item) >= 2 else None
        if point is None:
            return ()
        if not points or point != points[-1]:
            points.append(point)
    if closed and (len(points) < 4 or points[0] != points[-1]):
        return ()
    return tuple(points) if len(points) >= 2 else ()


def _parts(features):
    for feature in features:
        if not isinstance(feature, dict) or feature.get("type") != "Feature":
            continue
        tags, geometry = feature.get("properties"), feature.get("geometry")
        if not isinstance(tags, dict) or not isinstance(geometry, dict):
            continue
        kind = _kind(tags)
        if not kind:
            continue
        geo_type, coordinates = geometry.get("type"), geometry.get("coordinates")
        if not isinstance(coordinates, list):
            continue
        height, estimated = _height(tags) if kind == "building" else (0.0, False)
        if kind == "road":
            lines = ((coordinates,) if geo_type == "LineString"
                     else coordinates if geo_type == "MultiLineString" else ())
            highway = tags.get("highway")
            minor = not isinstance(highway, str) or highway not in MAIN_ROADS
            for raw in lines:
                if path := _path(raw, False):
                    yield _Part(kind, height, estimated, (path,), _bounds(path), minor)
            continue
        polygons = ((coordinates,) if geo_type == "Polygon"
                    else coordinates if geo_type == "MultiPolygon" else ())
        for polygon in polygons:
            if not isinstance(polygon, list) or not polygon or len(polygon) > 64:
                continue
            rings = tuple(_path(raw, True) for raw in polygon)
            if all(rings):
                yield _Part(kind, height, estimated, rings, _bounds(rings[0]))


def _clip_polygon(ring, extent):
    """Clip a closed polygon to an axis-aligned rectangle."""
    points = ring[:-1]
    edges = ((0, extent[0], 1), (0, extent[2], -1),
             (1, extent[1], 1), (1, extent[3], -1))
    for axis, border, sign in edges:
        if not points:
            return ()
        clipped = []
        previous = points[-1]
        inside = sign * (previous[axis] - border) >= 0
        for point in points:
            current_inside = sign * (point[axis] - border) >= 0
            if current_inside != inside:
                ratio = (border - previous[axis]) / (point[axis] - previous[axis])
                cross = previous[1 - axis] + ratio * (point[1 - axis] - previous[1 - axis])
                clipped.append((border, cross) if axis == 0 else (cross, border))
            if current_inside:
                clipped.append(point)
            previous, inside = point, current_inside
        points = clipped
    return (*points, points[0]) if len(points) >= 3 else ()


def _clip_segment(start, end, extent):
    x, y = start
    dx, dy = end[0] - x, end[1] - y
    low, high = 0.0, 1.0
    for direction, room in ((-dx, x - extent[0]), (dx, extent[2] - x),
                            (-dy, y - extent[1]), (dy, extent[3] - y)):
        if not direction:
            if room < 0:
                return None
        elif direction < 0:
            low = max(low, room / direction)
        else:
            high = min(high, room / direction)
        if low >= high:
            return None
    return ((x + low * dx, y + low * dy) if low else start,
            (x + high * dx, y + high * dy) if high < 1 else end)


def _clip_line(path, extent):
    segment = []
    for start, end in zip(path, path[1:]):
        part = _clip_segment(start, end, extent)
        if segment and (not part or part[0] != segment[-1]):
            yield segment
            segment = []
        if part:
            if not segment:
                segment.append(part[0])
            segment.append(part[1])
    if segment:
        yield segment


def _round_path(points, polygon):
    rounded = []
    for x, y in points:
        point = (round(x, 1), round(y, 1))
        if not rounded or rounded[-1] != point:
            rounded.append(point)
    if polygon and len(rounded) >= 4:
        area = sum(x1 * y2 - y1 * x2 for (x1, y1), (x2, y2) in zip(rounded, rounded[1:]))
        return rounded if abs(area) >= 0.1 else []
    return rounded if len(rounded) >= 2 and not polygon else []


def _draw(part, project, extent):
    points = [project(point) for point in part.rings[0]]
    if part.kind == "road":
        for segment in _clip_line(points, extent):
            if path := _round_path(segment, False):
                yield {"kind": part.kind, "height": 0.0, "points": path,
                       "minor_road": part.minor_road}
        return
    path = _round_path(_clip_polygon(points, extent), True)
    if not path:
        return
    shape = {"kind": part.kind, "height": round(part.height, 1), "points": path}
    holes = [hole for ring in part.rings[1:] if (hole := _round_path(
        _clip_polygon([project(point) for point in ring], extent), True))]
    if holes:
        shape["holes"] = holes
    if part.estimated:
        shape["height_estimated"] = True
    yield shape


def scene(pack: Path, pins: list[dict]) -> dict:
    """Project nearby points and clipped map geometry into east/north metres."""
    places = _pins(pins)
    data = _read_pack(pack)
    parts = list(_parts(data["features"]))
    if not parts:
        raise MapGeometryError("The local map pack has no supported geometry.")
    west, south, east, north = _coverage(data, parts)
    if any(not (west <= x <= east and south <= y <= north) for _, (x, y) in places):
        raise MapGeometryError("At least one place is outside the installed map area.")
    left, bottom, right, top = _bounds(point for _, point in places)
    lon, lat = (left + right) / 2, (bottom + top) / 2
    east_scale = math.cos(math.radians(lat)) * METERS_PER_DEGREE

    def project(point):
        return ((point[0] - lon) * east_scale, (point[1] - lat) * METERS_PER_DEGREE)

    span = max((right - left) * east_scale, (top - bottom) * METERS_PER_DEGREE)
    if span + PADDING_M * 2 > MAX_SPAN_M:
        raise MapGeometryError("Choose nearby places for a single local map.")
    radius = max(MIN_SPAN_M, span + PADDING_M * 2) / 2
    lower, upper = project((west, south)), project((east, north))
    extent = (max(-radius, lower[0]), max(-radius, lower[1]),
              min(radius, upper[0]), min(radius, upper[1]))
    if round(extent[0], 1) >= round(extent[2], 1) or round(extent[1], 1) >= round(extent[3], 1):
        raise MapGeometryError("The local map viewport has no usable area.")
    viewport = (lon + extent[0] / east_scale, lat + extent[1] / METERS_PER_DEGREE,
                lon + extent[2] / east_scale, lat + extent[3] / METERS_PER_DEGREE)

    def priority(part):
        a, b, c, d = part.bounds
        x, y = project(((a + c) / 2, (b + d) / 2))
        return LAYER_ORDER[part.kind], part.minor_road, x * x + y * y

    nearby = [part for part in parts if all(part.bounds[axis] <= viewport[axis + 2]
              and part.bounds[axis + 2] >= viewport[axis] for axis in (0, 1))]
    features = []
    budgets = {kind: list(limits) for kind, limits in LAYER_LIMITS.items()}
    for part in sorted(nearby, key=priority):
        budget = budgets[part.kind]
        if budget[0] == 0 or budget[1] == 0:
            continue
        for shape in _draw(part, project, extent):
            size = len(shape["points"]) + sum(map(len, shape.get("holes", ())))
            if budget[0] and size <= budget[1]:
                features.append(shape)
                budget[0] -= 1
                budget[1] -= size
    if not features:
        raise MapGeometryError("The installed map pack has no geometry near those places.")
    markers = []
    for title, point in places:
        x, y = project(point)
        markers.append({"title": title, "x": round(x, 1), "y": round(y, 1)})
    metadata = data.get("metadata") if isinstance(data.get("metadata"), dict) else {}
    label = _text(data.get("name") or metadata.get("name"), 120)
    attribution = _text(data.get("attribution") or metadata.get("attribution"), 240)
    return {"label": label or (markers[0]["title"] if len(markers) == 1 else "3D map"),
            "attribution": attribution or ATTRIBUTION, "extent": [round(x, 1) for x in extent],
            "features": features, "pins": markers}
