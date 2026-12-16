"""Local map scenes use bounded, clipped OpenStreetMap geometry."""

import json
from pathlib import Path
import tempfile
import unittest

from fluxibri.map_geometry import LAYER_LIMITS, MAX_PACK_BYTES, MapGeometryError, scene


def feature(geometry, coordinates, **tags):
    return {"type": "Feature", "geometry": {"type": geometry, "coordinates": coordinates},
            "properties": tags}


def box(left, bottom, right, top):
    return [[left, bottom], [right, bottom], [right, top], [left, top], [left, bottom]]


class MapGeometryTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.pack = Path(self.directory.name) / "area.geojson"
        self.places = [{"title": "Town Hall", "lon": 10.000, "lat": 53.55},
                       {"title": "Waterfront", "lon": 10.002, "lat": 53.551}]

    def write(self, features, **fields):
        self.pack.write_text(json.dumps({"type": "FeatureCollection", "features": features,
                                         **fields}), encoding="utf-8")

    def test_projects_east_and_north_and_preserves_courtyards(self):
        courtyard = box(10.0002, 53.5498, 10.0004, 53.5502)
        main = feature("Polygon", [box(9.999, 53.549, 10.001, 53.551), courtyard],
                       building="yes", height="12,5 m")
        nearby = feature("MultiPolygon", [[box(10.0012, 53.55, 10.002, 53.551)]],
                         building="yes", **{"building:levels": "4"})
        self.write([main, nearby], bbox=[9.98, 53.54, 10.02, 53.56],
                   name="Old town", attribution="© OpenStreetMap contributors (ODbL)")

        result = scene(self.pack, self.places)

        self.assertEqual(result["label"], "Old town")
        self.assertEqual(result["attribution"], "© OpenStreetMap contributors (ODbL)")
        west, east = result["pins"]
        self.assertAlmostEqual(east["x"] - west["x"], 132.1, delta=0.3)
        self.assertAlmostEqual(east["y"] - west["y"], 111.2, delta=0.3)
        measured = next(item for item in result["features"] if item["height"] == 12.5)
        estimated = next(item for item in result["features"] if item["height"] == 12)
        self.assertEqual(len(measured["holes"]), 1)
        self.assertNotIn("height_estimated", measured)
        self.assertTrue(estimated["height_estimated"])

    def test_clips_geometry_and_does_not_connect_separated_road_segments(self):
        line = [[10.000, 53.5495], [9.97, 53.5495], [9.97, 53.5515], [10.003, 53.5515]]
        water = box(9.98, 53.549, 9.999, 53.56)
        self.write([feature("LineString", line, highway="primary"),
                    feature("Polygon", [water], natural="water")],
                   bbox=[9.97, 53.54, 10.02, 53.56])

        result = scene(self.pack, self.places)

        left, bottom, right, top = result["extent"]
        road = [item for item in result["features"] if item["kind"] == "road"]
        self.assertEqual(len(road), 2)
        self.assertEqual(road[0]["points"][-1][0], left)
        self.assertEqual(road[1]["points"][0][0], left)
        self.assertNotEqual(road[0]["points"][-1][1], road[1]["points"][0][1])
        for item in result["features"]:
            self.assertTrue(all(left <= x <= right and bottom <= y <= top
                                for x, y in item["points"]))

    def test_dense_minor_roads_leave_room_for_buildings_and_main_streets(self):
        blocks = feature("Polygon", [box(10.0, 53.55, 10.001, 53.551)], building="yes")
        line = [[10.0, 53.55], [10.002, 53.551]]
        paths = [feature("LineString", line, highway="footway")] * (LAYER_LIMITS["road"][0] + 10)
        self.write([*paths, blocks, feature("LineString", line, highway="primary")])

        result = scene(self.pack, self.places)

        roads = [item for item in result["features"] if item["kind"] == "road"]
        self.assertEqual(len(roads), LAYER_LIMITS["road"][0])
        self.assertFalse(roads[0]["minor_road"])
        self.assertEqual(result["features"][-1]["kind"], "building")

    def test_rejects_out_of_coverage_and_widely_separated_places(self):
        self.write([feature("Polygon", [box(10.0, 53.55, 10.002, 53.551)], building="yes")],
                   bbox=[9.0, 52.0, 11.0, 54.0])
        with self.assertRaisesRegex(MapGeometryError, "outside the installed map area"):
            scene(self.pack, [*self.places, {"title": "Outside", "lon": 12.0, "lat": 53.55}])
        with self.assertRaisesRegex(MapGeometryError, "nearby places"):
            scene(self.pack, [*self.places, {"title": "Far away", "lon": 10.0, "lat": 53.6}])

    def test_invalid_place_and_unavailable_or_oversized_pack(self):
        with self.assertRaisesRegex(MapGeometryError, "invalid place"):
            scene(self.pack, [{"title": "Invalid", "lon": float("nan"), "lat": 53.55}])
        with self.assertRaisesRegex(MapGeometryError, "unavailable"):
            scene(self.pack, self.places)
        with self.pack.open("wb") as handle:
            handle.truncate(MAX_PACK_BYTES + 1)
        with self.assertRaisesRegex(MapGeometryError, "24 MiB"):
            scene(self.pack, self.places)


if __name__ == "__main__":
    unittest.main()
