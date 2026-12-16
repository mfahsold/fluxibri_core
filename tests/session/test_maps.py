import json
import unittest
from unittest.mock import patch

from fluxibri.config import ConfigError, default_config, validate
from fluxibri.maps import MapError, _resolve, preview


def feature(name, kind, value, postcode, point):
    return {"geometry": {"type": "Point", "coordinates": point},
            "properties": {"name": name, "type": kind, "osm_value": value,
                           "city": "Hamburg", "postcode": postcode}}


class MapTests(unittest.TestCase):
    def test_map_config_accepts_only_loopback_origin_and_local_geometry(self):
        data = default_config()
        data["maps"] = {"geocoder_url": "http://127.0.0.1:8789", "geometry": "/tmp/region.geojson"}
        validate(data)
        for endpoint in ("http://maps.example", "http://127.0.0.1:8789/api", "http://localhost:8789"):
            data["maps"]["geocoder_url"] = endpoint
            with self.subTest(endpoint=endpoint), self.assertRaises(ConfigError):
                validate(data)

    def test_choose_the_named_street_over_infrastructure_or_a_wrong_postcode(self):
        features = [feature("Jungfernstieg", "house", "elevator", "20354", [9.99, 53.55]),
                    feature("Jungfernstieg", "street", "residential", "20095", [9.9, 53.55]),
                    feature("Jungfernstieg", "street", "residential", "20354", [9.9929, 53.5530])]
        with patch("fluxibri.maps.HTTPConnection") as connection:
            response = connection.return_value.getresponse.return_value.__enter__.return_value
            response.status = 200
            response.read.return_value = json.dumps({"features": features}).encode()
            pin = _resolve("http://127.0.0.1:8789", "Jungfernstieg, 20354 Hamburg")
        self.assertEqual(pin, {"title": "Jungfernstieg", "lon": 9.9929, "lat": 53.5530})

    def test_no_map_without_an_operator_provisioned_pack(self):
        with self.assertRaisesRegex(MapError, "local Tachyon index"):
            preview({}, ["Hamburg"])
