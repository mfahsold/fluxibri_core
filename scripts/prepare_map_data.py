#!/usr/bin/env python3
# /// script
# requires-python = ">=3.12"
# dependencies = ["osmium==4.4.0", "shapely==2.2.0"]
# ///
"""Clip a local OpenStreetMap PBF to a small WGS84 GeoJSON map pack."""

import argparse
import json
import math
from pathlib import Path
from tempfile import NamedTemporaryFile

import osmium
import shapely
from shapely.geometry import box


AREA_TAGS = {
    "natural": {"water": "water", "wood": "park", "grassland": "park"},
    "landuse": {"grass": "park", "recreation_ground": "park", "forest": "park"},
    "leisure": {"park": "park", "garden": "park"},
    "waterway": {"riverbank": "water"},
}
PUBLIC_ROADS = frozenset({
    "motorway", "trunk", "primary", "secondary", "tertiary", "residential", "living_street",
    "service", "unclassified", "pedestrian", "footway", "cycleway", "path", "steps",
})
PROPERTY_KEYS = (
    "building", "height", "building:levels", "natural", "landuse", "leisure", "water", "waterway", "highway", "name",
)


def area_kind(tags):
    if tags.get("building") not in (None, "no", "demolished"):
        return "building"
    return next((values[tags.get(key)] for key, values in AREA_TAGS.items() if tags.get(key) in values), None)


def parts(geometry, kind):
    if geometry.is_empty:
        return
    if geometry.geom_type == kind:
        yield geometry
    elif geometry.geom_type.startswith("Multi") or geometry.geom_type == "GeometryCollection":
        for item in geometry.geoms:
            yield from parts(item, kind)


class MapExtract(osmium.SimpleHandler):
    def __init__(self, bounds):
        super().__init__()
        self.bounds = box(*bounds)
        self.features = []
        self.invalid = 0
        self.factory = osmium.geom.WKBFactory()

    def add(self, encoded, kind, expected_type, element, object_id):
        geometry = shapely.from_wkb(bytes.fromhex(encoded))
        if not geometry.intersects(self.bounds):
            return
        if not geometry.is_valid:
            geometry = shapely.make_valid(geometry)
        clipped = geometry.intersection(self.bounds)
        properties = {key: element.tags[key] for key in PROPERTY_KEYS if key in element.tags}
        properties["kind"] = kind
        for part in parts(clipped, expected_type):
            part = shapely.set_precision(part, 1e-7)
            if not part.is_empty:
                self.features.append({
                    "type": "Feature", "id": object_id, "properties": properties,
                    "geometry": json.loads(shapely.to_geojson(part)),
                })

    def area(self, area):
        kind = area_kind(area.tags)
        if not kind:
            return
        object_type = "way" if area.from_way() else "relation"
        try:
            self.add(self.factory.create_multipolygon(area), kind, "Polygon", area,
                     f"{object_type}/{area.orig_id()}")
        except (osmium.InvalidLocationError, RuntimeError, shapely.errors.GEOSException):
            self.invalid += 1

    def way(self, way):
        if way.tags.get("highway") not in PUBLIC_ROADS:
            return
        try:
            self.add(self.factory.create_linestring(way), "road", "LineString", way, f"way/{way.id}")
        except (osmium.InvalidLocationError, RuntimeError, shapely.errors.GEOSException):
            self.invalid += 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pbf", type=Path, help="a local OpenStreetMap .osm.pbf extract")
    parser.add_argument("output", type=Path, help="GeoJSON destination")
    parser.add_argument("--bbox", required=True, type=float, nargs=4, metavar=("WEST", "SOUTH", "EAST", "NORTH"))
    args = parser.parse_args()
    west, south, east, north = args.bbox
    if not (all(math.isfinite(value) for value in args.bbox)
            and -180 <= west < east <= 180 and -85 <= south < north <= 85):
        parser.error("The bounding box must describe one WGS84 region.")
    if args.pbf.resolve() == args.output.resolve():
        parser.error("The input and output must be separate files.")
    with osmium.io.Reader(str(args.pbf)) as reader:
        timestamp = reader.header().get("osmosis_replication_timestamp")
    extract = MapExtract(args.bbox)
    extract.apply_file(str(args.pbf), locations=True)
    if not extract.features:
        parser.error("No map features were found in this region.")
    pack = {
        "type": "FeatureCollection", "bbox": args.bbox,
        "attribution": "© OpenStreetMap contributors (ODbL)",
        "attribution_url": "https://www.openstreetmap.org/copyright",
        "data_timestamp": timestamp,
        "features": extract.features,
    }
    temporary = NamedTemporaryFile(mode="w", encoding="utf-8", dir=args.output.parent, delete=False)
    staged = Path(temporary.name)
    try:
        with temporary as file:
            json.dump(pack, file, ensure_ascii=False, separators=(",", ":"), allow_nan=False)
            file.write("\n")
        staged.replace(args.output)
    finally:
        staged.unlink(missing_ok=True)
    print(f"Wrote {len(extract.features)} features; skipped {extract.invalid} invalid source geometries.")


if __name__ == "__main__":
    main()
