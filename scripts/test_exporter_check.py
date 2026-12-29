#!/usr/bin/env python3
"""Tests for exporter_check: the contract third-party exporters must meet."""

from __future__ import annotations

import json
import os
import subprocess
import sys
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
CHECK = os.path.join(HERE, "exporter_check.py")

STATE = {"snapshot": {}, "status": 200, "power": {"tier": "large"}}


class Stub(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path == "/power":
            blob = json.dumps({"decision": STATE["power"]}).encode("utf-8")
        else:
            blob = json.dumps(STATE["snapshot"]).encode("utf-8")
        self.send_response(STATE["status"] if self.path != "/power" else 200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)


class ExporterCheckTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), Stub)
        cls.url = "http://127.0.0.1:%d" % cls.server.server_address[1]
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        STATE.update({"snapshot": {"pv_w": 1000, "load_w": 100, "battery_soc": 50},
                      "status": 200, "power": {"tier": "large"}})

    def check(self, *extra):
        return subprocess.run([sys.executable, CHECK, "--url", self.url + "/energy", "--timeout", "2",
                               *extra], capture_output=True, text=True)

    def test_a_complete_snapshot_passes_and_matches_the_decision(self):
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("exporter ok", result.stdout)
        self.assertIn("allow large", result.stdout)
        self.assertIn("surplus", result.stdout)
        self.assertIn("800 W", result.stdout)

    def test_a_missing_pv_field_names_the_accepted_ones(self):
        STATE["snapshot"] = {"load_w": 100}
        result = self.check()
        self.assertEqual(result.returncode, 1)
        self.assertIn("no PV field", result.stderr)
        self.assertIn("solar_generation_w", result.stderr)

    def test_a_non_numeric_field_is_an_error(self):
        STATE["snapshot"] = {"pv_w": "much"}
        result = self.check()
        self.assertEqual(result.returncode, 1)
        self.assertIn("pv_w: expected a finite number", result.stderr)

    def test_unknown_keys_warn_but_do_not_fail(self):
        STATE["snapshot"] = {"pv_w": 1000, "temperature_c": 21}
        result = self.check()
        self.assertEqual(result.returncode, 0)
        self.assertIn("unused keys: temperature_c", result.stderr)

    def test_an_expired_source_timestamp_fails_even_with_a_healthy_http_status(self):
        STATE["snapshot"]["ts"] = int(1000 * (time.time() - 600))
        result = self.check()
        self.assertEqual(result.returncode, 1)
        self.assertIn("ENERGY_STALE_MAX", result.stderr)

    def test_an_unreachable_exporter_explains_what_to_do(self):
        result = subprocess.run([sys.executable, CHECK, "--url", "http://127.0.0.1:1/energy",
                                 "--timeout", "1"], capture_output=True, text=True)
        self.assertEqual(result.returncode, 1)
        self.assertIn("docs/power-signals.md", result.stderr)

    def test_gate_tier_mismatch_is_a_warning_not_a_failure(self):
        STATE["power"] = {"tier": "small"}
        result = self.check("--gate", self.url)
        self.assertEqual(result.returncode, 0)
        self.assertIn("the gate decided 'small'", result.stderr)


class ExporterCheckV2UnitTest(unittest.TestCase):
    """Socket-free validation tests for /energy v2 renewable grid fields."""

    @classmethod
    def setUpClass(cls):
        if HERE not in sys.path:
            sys.path.insert(0, HERE)
        import exporter_check
        cls.mod = exporter_check

    def test_accepts_v2_fields_aliases_and_negative_surplus_price_without_unused_warnings(self):
        for payload in (
            {"pv_w": 0, "grid_renewable_pct": 82.4, "grid_co2_g_kwh": 95.0, "surplus_price_eur_kwh": -0.05},
            {"pv_w": 0, "renewable_share_pct": 75, "co2_g_kwh": 120, "spot_price_eur_kwh": 0.02},
            {"pv_w": 0, "green_grid_pct": 100.0, "carbon_intensity_g_kwh": 0.0},
        ):
            with self.subTest(payload=payload):
                problems, warnings = self.mod.validate(payload, 30.0, 10.0)
                self.assertEqual(problems, [])
                self.assertEqual(warnings, [])

    def test_rejects_invalid_v2_ranges_and_types(self):
        for bad, expected in (
            ({"pv_w": 0, "grid_renewable_pct": 100.1}, "grid_renewable_pct"),
            ({"pv_w": 0, "grid_renewable_pct": -0.1}, "grid_renewable_pct"),
            ({"pv_w": 0, "grid_renewable_pct": True}, "grid_renewable_pct"),
            ({"pv_w": 0, "grid_co2_g_kwh": -1}, "grid_co2_g_kwh"),
            ({"pv_w": 0, "surplus_price_eur_kwh": "nan"}, "surplus_price_eur_kwh"),
            ({"pv_w": 0, "spot_price_eur_kwh": False}, "spot_price_eur_kwh"),
        ):
            with self.subTest(bad=bad):
                problems, _warnings = self.mod.validate(bad, 30.0, 10.0)
                self.assertTrue(problems)
                self.assertIn(expected, problems[0])


if __name__ == "__main__":
    unittest.main()
