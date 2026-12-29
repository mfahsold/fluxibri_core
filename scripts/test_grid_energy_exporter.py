#!/usr/bin/env python3
"""Offline unit, cache, wire-HTTP, and loopback HTTP tests for grid_energy_exporter.py."""

from __future__ import annotations

import contextlib
import errno
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import io
import json
from pathlib import Path
import socket
import sys
import threading
import time
import unittest
from unittest import mock
import urllib.error
import urllib.parse

SCRIPTS_DIR = Path(__file__).resolve().parent
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import grid_energy_exporter as exp  # noqa: E402


NOW = 1767000000.0  # 2025-12-29T09:20:00Z


def _dispatch_handler_over_socketpair(handler_cls, method: str, path: str):
    """Run BaseHTTPRequestHandler over an in-process socketpair (zero network)."""
    server_sock, client_sock = socket.socketpair()
    dummy_server = mock.Mock()
    dummy_server.server_name = "127.0.0.1"
    dummy_server.server_port = 9102

    def _serve_one():
        try:
            handler_cls(server_sock, ("127.0.0.1", 0), dummy_server)
        finally:
            server_sock.close()

    worker = threading.Thread(target=_serve_one, daemon=True)
    worker.start()
    try:
        req = (
            "%s %s HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n"
            % (method, path)
        ).encode("ascii")
        client_sock.sendall(req)
        response = http.client.HTTPResponse(client_sock, method=method)
        response.begin()
        raw = response.read()
        headers = {k.lower(): v for k, v in response.getheaders()}
        status = response.status
        response.close()
        body = json.loads(raw.decode("utf-8")) if raw else None
        return status, headers, body
    finally:
        client_sock.close()
        worker.join(timeout=5.0)


def _make_stub_handler(state):
    class UpstreamStub(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, *args):
            return

        def do_GET(self):
            path = urllib.parse.urlsplit(self.path).path
            if path == "/redirect":
                self.send_response(302)
                self.send_header("Location", "/energy-charts")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if path == "/oversize":
                body = b"{" + (b" " * (exp.MAX_RESPONSE_BYTES + 64)) + b"}"
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if path == "/nan":
                body = b'{"unix_seconds": [1767000000], "ren_share": [NaN]}'
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if path == "/bad-utf8":
                body = b"\xff\xfe\xfd"
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            mapping = {
                "/energy-charts": ("ec_status", "ec_body"),
                "/awattar": ("aw_status", "aw_body"),
                "/evcc": ("evcc_status", "evcc_body"),
            }
            if path not in mapping:
                self.send_response(404)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            status_key, body_key = mapping[path]
            body = state[body_key]
            self.send_response(state[status_key])
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    return UpstreamStub


class _SocketPairHTTPConnection(http.client.HTTPConnection):
    """HTTPConnection backed by an in-process socketpair to a BaseHTTPRequestHandler."""

    stub_handler_cls = None

    def connect(self):
        server_sock, client_sock = socket.socketpair()
        dummy_server = mock.Mock()
        dummy_server.server_name = "127.0.0.1"
        dummy_server.server_port = 0
        handler_cls = self.stub_handler_cls

        def _serve_one():
            try:
                handler_cls(server_sock, ("127.0.0.1", 0), dummy_server)
            finally:
                server_sock.close()

        self._worker = threading.Thread(target=_serve_one, daemon=True)
        self._worker.start()
        self.sock = client_sock

    def close(self):
        super().close()
        worker = getattr(self, "_worker", None)
        if worker is not None:
            worker.join(timeout=5.0)
            self._worker = None


class EnergyChartsParserTest(unittest.TestCase):
    def test_parses_ren_share_forecast_latest_past_sample(self):
        payload = {
            "unix_seconds": [NOW - 1800, NOW - 900, NOW, NOW + 900],
            "ren_share": [71.2, 78.5, 82.4, 91.0],
        }
        reading = exp.parse_energy_charts(payload, now_s=NOW, max_age_s=900)
        self.assertEqual(reading, {"grid_renewable_pct": 82.4, "ts": int(NOW)})

    def test_parses_signal_endpoint_share_key_and_skips_null_latest_slot(self):
        payload = {
            "unix_seconds": [NOW - 600, NOW],
            "share": [64.5, None],
        }
        reading = exp.parse_energy_charts(payload, now_s=NOW, max_age_s=900)
        self.assertEqual(reading, {"grid_renewable_pct": 64.5, "ts": int(NOW - 600)})

    def test_rejects_out_of_range_nan_and_bool_values(self):
        bad_values = [-0.1, 100.1, float("nan"), float("inf"), True, "high"]
        for bad in bad_values:
            with self.subTest(bad=bad):
                payload = {
                    "unix_seconds": [NOW - 300, NOW],
                    "ren_share": [50.0, bad],
                }
                with self.assertRaises(ValueError):
                    exp.parse_energy_charts(payload, now_s=NOW, max_age_s=900)

    def test_rejects_stale_future_only_and_empty_payloads(self):
        with self.assertRaises(ValueError):
            exp.parse_energy_charts(
                {"unix_seconds": [NOW - 1200], "ren_share": [80.0]},
                now_s=NOW,
                max_age_s=900,
            )
        with self.assertRaises(ValueError):
            exp.parse_energy_charts(
                {"unix_seconds": [NOW + 300], "ren_share": [80.0]},
                now_s=NOW,
                max_age_s=900,
            )
        for empty in (
            {},
            [],
            {"unix_seconds": [], "ren_share": []},
            {"unix_seconds": [NOW], "ren_share": [None]},
        ):
            with self.subTest(empty=empty):
                with self.assertRaises(ValueError):
                    exp.parse_energy_charts(empty, now_s=NOW, max_age_s=900)

    def test_rejects_mismatched_array_lengths(self):
        with self.assertRaises(ValueError):
            exp.parse_energy_charts(
                {"unix_seconds": [NOW - 300, NOW], "ren_share": [50.0]},
                now_s=NOW,
            )


class AwattarParserTest(unittest.TestCase):
    def test_matches_active_interval_and_preserves_negative_spot_price(self):
        payload = {
            "object": "list",
            "data": [
                {
                    "start_timestamp": int((NOW - 3600) * 1000),
                    "end_timestamp": int(NOW * 1000),
                    "marketprice": 42.0,
                    "unit": "Eur/MWh",
                },
                {
                    "start_timestamp": int(NOW * 1000),
                    "end_timestamp": int((NOW + 3600) * 1000),
                    "marketprice": -12.0,
                    "unit": "Eur/MWh",
                },
            ],
        }
        reading = exp.parse_awattar(payload, now_s=NOW)
        self.assertEqual(
            reading,
            {"surplus_price_eur_kwh": -0.012, "ts": int(NOW)},
        )

    def test_supports_epoch_seconds_and_zero_price(self):
        payload = {
            "data": [
                {
                    "start_timestamp": NOW - 60,
                    "end_timestamp": NOW + 3540,
                    "marketprice": -0.0,
                }
            ]
        }
        reading = exp.parse_awattar(payload, now_s=NOW)
        self.assertEqual(reading["surplus_price_eur_kwh"], 0.0)
        self.assertEqual(reading["ts"], int(NOW))

    def test_rejects_expired_future_and_empty_intervals(self):
        expired = {
            "data": [
                {
                    "start_timestamp": int((NOW - 7200) * 1000),
                    "end_timestamp": int(NOW * 1000),  # half-open: ends at NOW
                    "marketprice": 15.0,
                }
            ]
        }
        with self.assertRaises(ValueError):
            exp.parse_awattar(expired, now_s=NOW)

        future = {
            "data": [
                {
                    "start_timestamp": int((NOW + 1) * 1000),
                    "end_timestamp": int((NOW + 3600) * 1000),
                    "marketprice": 15.0,
                }
            ]
        }
        with self.assertRaises(ValueError):
            exp.parse_awattar(future, now_s=NOW)

        for empty in ({}, {"data": []}, {"data": ["not-a-dict"]}):
            with self.subTest(empty=empty):
                with self.assertRaises(ValueError):
                    exp.parse_awattar(empty, now_s=NOW)

    def test_rejects_nan_bad_unit_and_inverted_bounds(self):
        bad_cases = [
            {"data": [{"start_timestamp": NOW - 10, "end_timestamp": NOW + 10, "marketprice": float("nan")}]},
            {"data": [{"start_timestamp": NOW - 10, "end_timestamp": NOW + 10, "marketprice": True}]},
            {"data": [{"start_timestamp": NOW - 10, "end_timestamp": NOW + 10, "marketprice": 10.0, "unit": "ct/kWh"}]},
            {"data": [{"start_timestamp": NOW + 10, "end_timestamp": NOW - 10, "marketprice": 10.0}]},
        ]
        for payload in bad_cases:
            with self.subTest(payload=payload):
                with self.assertRaises(ValueError):
                    exp.parse_awattar(payload, now_s=NOW)


class EvccParserTest(unittest.TestCase):
    def test_parses_charging_battery_and_tariffs(self):
        payload = {
            "pvPower": 640.0,
            "homePower": 180.0,
            "batterySoc": 72.5,
            "batteryPower": -210.0,  # evcc negative = charging
            "tariffGrid": 0.18,
            "tariffCo2": 95.0,
        }
        reading = exp.parse_evcc(payload, now_s=NOW)
        self.assertEqual(
            reading,
            {
                "pv_w": 640.0,
                "load_w": 180.0,
                "battery_soc": 72.5,
                "battery_charge_w": 210.0,
                "price_eur_kwh": 0.18,
                "grid_co2_g_kwh": 95.0,
                "ts": int(NOW),
            },
        )

    def test_parses_discharging_battery_and_result_wrapper(self):
        payload = {
            "result": {
                "pvPower": 0.0,
                "homePower": 240.0,
                "batterySoc": 40.0,
                "batteryPower": 190.0,  # evcc positive = discharging
                "tariffCo2": None,
                "updated": "2025-12-29T09:20:00Z",  # exact UTC ISO-8601 for NOW
            }
        }
        reading = exp.parse_evcc(payload, now_s=NOW, max_age_s=900)
        self.assertEqual(reading["battery_charge_w"], 0.0)
        self.assertNotIn("grid_co2_g_kwh", reading)
        self.assertEqual(reading["ts"], int(NOW))

    def test_rejects_out_of_range_nan_stale_and_empty_evcc_payloads(self):
        bad_cases = [
            {},
            {"result": {}},
            {"pvPower": -1.0},
            {"homePower": float("nan")},
            {"batterySoc": 101.0},
            {"tariffCo2": -5.0},
            {"pvPower": 100.0, "ts": NOW - 1000},
            {"pvPower": 100.0, "ts": NOW + 60},
        ]
        for payload in bad_cases:
            with self.subTest(payload=payload):
                with self.assertRaises(ValueError):
                    exp.parse_evcc(payload, now_s=NOW, max_age_s=900)


class MergeAndValidationTest(unittest.TestCase):
    def test_grid_only_merge_for_renters_sets_explicit_zero_pv(self):
        ec = {"grid_renewable_pct": 82.4, "ts": int(NOW - 120)}
        aw = {"surplus_price_eur_kwh": -0.012, "ts": int(NOW)}
        merged = exp.merge_readings([ec, aw])
        self.assertEqual(
            merged,
            {
                "pv_w": 0.0,
                "load_w": 120.0,
                "battery_soc": 0.0,
                "battery_charge_w": 0.0,
                "grid_renewable_pct": 82.4,
                "surplus_price_eur_kwh": -0.012,
                "ts": int(NOW),
            },
        )

    def test_hybrid_merge_combines_evcc_with_public_grid_signals(self):
        evcc = {
            "pv_w": 520.0,
            "load_w": 140.0,
            "battery_soc": 61.0,
            "battery_charge_w": 80.0,
            "price_eur_kwh": 0.18,
            "grid_co2_g_kwh": 95.0,
            "ts": int(NOW),
        }
        ec = {"grid_renewable_pct": 82.4, "ts": int(NOW - 60)}
        aw = {"surplus_price_eur_kwh": -0.012, "ts": int(NOW)}
        merged = exp.merge_readings([evcc, ec, aw])
        self.assertEqual(
            merged,
            {
                "pv_w": 520.0,
                "load_w": 140.0,
                "battery_soc": 61.0,
                "battery_charge_w": 80.0,
                "grid_renewable_pct": 82.4,
                "grid_co2_g_kwh": 95.0,
                "surplus_price_eur_kwh": -0.012,
                "price_eur_kwh": 0.18,
                "ts": int(NOW),
            },
        )

    def test_merge_rejects_empty_and_invalid_readings(self):
        with self.assertRaises(ValueError):
            exp.merge_readings([])
        with self.assertRaises(ValueError):
            exp.merge_readings([{"pv_w": 100.0}])  # missing ts
        with self.assertRaises(ValueError):
            exp.merge_readings([{"grid_renewable_pct": 120.0, "ts": int(NOW)}])

    def test_loopback_validation_and_url_redaction(self):
        self.assertEqual(exp.validate_bind_host("127.0.0.1"), "127.0.0.1")
        self.assertEqual(exp.validate_bind_host("localhost"), "127.0.0.1")
        self.assertEqual(exp.validate_bind_host("::1"), "::1")
        for external in ("0.0.0.0", "::", "192.0.2.10", "example.com"):
            with self.subTest(host=external):
                with self.assertRaises(ValueError):
                    exp.validate_bind_host(external)
        self.assertEqual(
            exp.validate_bind_host("0.0.0.0", allow_non_loopback=True),
            "0.0.0.0",
        )
        redacted = exp.redact_url("https://user:secret@api.example.org/signal?token=abc123")
        self.assertNotIn("secret", redacted)
        self.assertNotIn("abc123", redacted)
        self.assertEqual(redacted, "https://api.example.org/signal?<redacted>")

    def test_cli_validation_rejects_bad_flags_and_missing_sources(self):
        for argv in (
            ["--once"],  # no sources
            ["--host", "0.0.0.0", "--energy-charts-country", "de", "--once"],
            ["--timeout", "15", "--energy-charts-country", "de", "--once"],
            ["--cache-s", "1000", "--max-age-s", "900", "--energy-charts-country", "de", "--once"],
            ["--energy-charts-url", "ftp://127.0.0.1/x", "--once"],
            [
                "--energy-charts-url", "http://127.0.0.1:9999/a",
                "--energy-charts-country", "de",
                "--once",
            ],
        ):
            with self.subTest(argv=argv):
                stderr = io.StringIO()
                with contextlib.redirect_stderr(stderr):
                    rc = exp.main(argv)
                self.assertEqual(rc, 2)


class FailClosedCacheTest(unittest.TestCase):
    def test_ttl_hit_grace_within_max_age_and_fail_closed_past_max_age(self):
        clock = {"now": NOW}
        calls = {"count": 0, "fail": False}

        def fake_fetch(_url, _timeout):
            calls["count"] += 1
            if calls["fail"]:
                raise urllib.error.URLError("upstream unreachable")
            return {
                "unix_seconds": [clock["now"]],
                "ren_share": [82.4],
            }

        cache = exp.GridEnergyCache(
            [exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/ren_share_forecast")],
            cache_s=300,
            max_age_s=900,
            fetcher=fake_fetch,
            clock=lambda: clock["now"],
        )

        # Initial fetch populates cache.
        snap1, err1 = cache.snapshot()
        self.assertIsNotNone(snap1)
        self.assertEqual(err1, {})
        self.assertEqual(calls["count"], 1)

        # Within cache_s -> served without refetch.
        clock["now"] = NOW + 120
        snap2, _ = cache.snapshot()
        self.assertEqual(snap2, snap1)
        self.assertEqual(calls["count"], 1)

        # Past cache_s with transient network failure -> grace within max_age_s.
        calls["fail"] = True
        clock["now"] = NOW + 400
        snap3, err3 = cache.snapshot()
        self.assertEqual(snap3, snap1)
        self.assertIn("energy-charts", err3)
        self.assertEqual(calls["count"], 2)

        # Past max_age_s -> fail closed (None -> HTTP 503).
        clock["now"] = NOW + 901
        snap4, err4 = cache.snapshot()
        self.assertIsNone(snap4)
        self.assertIn("energy-charts", err4)

    def test_malformed_payload_fails_closed_immediately(self):
        clock = {"now": NOW}
        state = {"payload": {"unix_seconds": [NOW], "ren_share": [80.0]}}

        cache = exp.GridEnergyCache(
            [exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/signal")],
            cache_s=60,
            max_age_s=900,
            fetcher=lambda _u, _t: state["payload"],
            clock=lambda: clock["now"],
        )
        snap1, _ = cache.snapshot()
        self.assertIsNotNone(snap1)

        # After cache TTL, corrupt payload immediately invalidates cached value.
        clock["now"] = NOW + 61
        state["payload"] = {"unix_seconds": [NOW + 61], "ren_share": [float("nan")]}
        snap2, errors = cache.snapshot()
        self.assertIsNone(snap2)
        self.assertIn("energy-charts", errors)

    def test_awattar_cache_expires_at_interval_end_before_cache_ttl(self):
        clock = {"now": NOW}
        calls = {"count": 0}

        def fake_fetch(_url, _timeout):
            calls["count"] += 1
            if calls["count"] == 1:
                return {
                    "data": [
                        {
                            "start_timestamp": int((NOW - 3500) * 1000),
                            "end_timestamp": int((NOW + 100) * 1000),
                            "marketprice": -15.0,
                        }
                    ]
                }
            raise urllib.error.URLError("down")

        cache = exp.GridEnergyCache(
            [exp.SourceSpec("awattar", "http://127.0.0.1:9999/v1/marketdata")],
            cache_s=300,
            max_age_s=900,
            fetcher=fake_fetch,
            clock=lambda: clock["now"],
        )
        snap1, _ = cache.snapshot()
        self.assertEqual(snap1["surplus_price_eur_kwh"], -0.015)

        # Even though only 105s elapsed (< cache_s=300), the spot slot ended at NOW+100.
        clock["now"] = NOW + 105
        snap2, _ = cache.snapshot()
        self.assertIsNone(snap2)
        self.assertEqual(calls["count"], 2)

    def test_hybrid_partial_source_failure_fails_closed_without_co2_veto_bypass(self):
        clock = {"now": NOW}
        state = {
            "evcc": {"pvPower": 0.0, "homePower": 120.0, "tariffCo2": 300.0},
            "ec": {"unix_seconds": [NOW - 300, NOW], "ren_share": [80.0, 85.0]},
            "aw": {
                "data": [
                    {
                        "start_timestamp": int((NOW - 600) * 1000),
                        "end_timestamp": int((NOW + 7200) * 1000),
                        "marketprice": -20.0,
                        "unit": "Eur/MWh",
                    }
                ]
            },
            "evcc_mode": "ok",
        }

        def fake_fetch(url, _timeout):
            if url.endswith("/evcc"):
                mode = state["evcc_mode"]
                if mode == "bad_json":
                    raise json.JSONDecodeError("Expecting value", "{bad", 1)
                if mode == "bad_value":
                    return {"pvPower": -5.0, "homePower": 120.0}
                if mode == "net_error":
                    raise urllib.error.URLError("evcc unreachable")
                return state["evcc"]
            if url.endswith("/ec"):
                return {
                    "unix_seconds": [clock["now"] - 300, clock["now"]],
                    "ren_share": [80.0, 85.0],
                }
            return state["aw"]

        sources = [
            exp.SourceSpec("evcc", "http://127.0.0.1:9999/evcc"),
            exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/ec"),
            exp.SourceSpec("awattar", "http://127.0.0.1:9999/aw"),
        ]

        # Cold start: evcc fails while energy-charts and awattar succeed -> must fail closed.
        state["evcc_mode"] = "net_error"
        cold_cache = exp.GridEnergyCache(
            sources,
            cache_s=300,
            max_age_s=900,
            fetcher=fake_fetch,
            clock=lambda: clock["now"],
        )
        cold_snap, cold_errors = cold_cache.snapshot()
        self.assertIsNone(cold_snap)
        self.assertIn("evcc", cold_errors)
        self.assertFalse(cold_cache.health()["has_fresh_snapshot"])
        self.assertIsNone(cold_cache.health()["snapshot_age_s"])

        # Warm hybrid snapshot includes grid_co2_g_kwh=300.0 (vetoes green_grid).
        state["evcc_mode"] = "ok"
        cache = exp.GridEnergyCache(
            sources,
            cache_s=300,
            max_age_s=900,
            fetcher=fake_fetch,
            clock=lambda: clock["now"],
        )
        snap1, err1 = cache.snapshot()
        self.assertIsNotNone(snap1)
        self.assertEqual(err1, {})
        self.assertEqual(snap1["grid_co2_g_kwh"], 300.0)
        self.assertEqual(snap1["grid_renewable_pct"], 85.0)
        self.assertEqual(snap1["surplus_price_eur_kwh"], -0.02)

        # Transient transport error within max_age_s preserves evcc CO2 veto (never omits it).
        state["evcc_mode"] = "net_error"
        clock["now"] = NOW + 400
        snap_grace, err_grace = cache.snapshot()
        self.assertIsNotNone(snap_grace)
        self.assertEqual(snap_grace["grid_co2_g_kwh"], 300.0)
        self.assertIn("evcc", err_grace)

        # Past max_age_s while ec and aw stay fresh -> fail closed (None), never omit grid_co2_g_kwh.
        clock["now"] = NOW + 901
        snap_stale, err_stale = cache.snapshot()
        self.assertIsNone(snap_stale)
        self.assertIn("evcc", err_stale)
        self.assertFalse(cache.health()["has_fresh_snapshot"])

        # Recover cleanly, then inject malformed JSON on evcc -> fail closed immediately.
        state["evcc_mode"] = "ok"
        clock["now"] = NOW + 910
        snap_rec, err_rec = cache.snapshot()
        self.assertIsNotNone(snap_rec)
        self.assertEqual(err_rec, {})
        self.assertEqual(snap_rec["grid_co2_g_kwh"], 300.0)

        state["evcc_mode"] = "bad_json"
        clock["now"] = NOW + 1220
        snap_bad, err_bad = cache.snapshot()
        self.assertIsNone(snap_bad)
        self.assertIn("evcc", err_bad)

        # Invalid field value on evcc also fails closed immediately.
        state["evcc_mode"] = "bad_value"
        clock["now"] = NOW + 1225
        snap_bad2, err_bad2 = cache.snapshot()
        self.assertIsNone(snap_bad2)
        self.assertIn("evcc", err_bad2)

        # Any other configured source failing (e.g. energy-charts) also fails closed
        # even when evcc and awattar are healthy.
        state["evcc_mode"] = "ok"
        ec_fail_cache = exp.GridEnergyCache(
            sources,
            cache_s=300,
            max_age_s=900,
            fetcher=lambda u, t: (
                (_ for _ in ()).throw(urllib.error.URLError("ec down"))
                if u.endswith("/ec")
                else fake_fetch(u, t)
            ),
            clock=lambda: clock["now"],
        )
        snap_ec_fail, err_ec_fail = ec_fail_cache.snapshot()
        self.assertIsNone(snap_ec_fail)
        self.assertIn("energy-charts", err_ec_fail)

    def test_no_backwards_timestamp_on_source_failure_or_upstream_rollback(self):
        clock = {"now": NOW}
        state = {
            "evcc": {"pvPower": 500.0, "homePower": 120.0, "ts": NOW},
            "ec": {"unix_seconds": [NOW - 300], "ren_share": [82.0]},
            "evcc_fail": False,
        }

        def fake_fetch(url, _timeout):
            if url.endswith("/evcc"):
                if state["evcc_fail"]:
                    raise json.JSONDecodeError("Expecting value", "{", 1)
                return state["evcc"]
            return state["ec"]

        cache = exp.GridEnergyCache(
            [
                exp.SourceSpec("evcc", "http://127.0.0.1:9999/evcc"),
                exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/ec"),
            ],
            cache_s=60,
            max_age_s=900,
            fetcher=fake_fetch,
            clock=lambda: clock["now"],
        )

        # Initial snapshot has ts=NOW (evcc) while energy-charts is NOW-300.
        snap1, _ = cache.snapshot()
        self.assertIsNotNone(snap1)
        self.assertEqual(snap1["ts"], int(NOW))

        # Dropping evcc must return None (503), never a partial 200 with ts=NOW-300.
        state["evcc_fail"] = True
        clock["now"] = NOW + 61
        snap2, err2 = cache.snapshot()
        self.assertIsNone(snap2)
        self.assertIn("evcc", err2)

        # Recover with evcc at NOW+61, then simulate upstream evcc clock jumping backwards.
        state["evcc_fail"] = False
        state["evcc"] = {"pvPower": 500.0, "homePower": 120.0, "ts": NOW + 61}
        snap3, _ = cache.snapshot()
        self.assertIsNotNone(snap3)
        self.assertEqual(snap3["ts"], int(NOW + 61))

        clock["now"] = NOW + 122
        state["evcc"] = {"pvPower": 500.0, "homePower": 120.0, "ts": NOW + 10}
        snap4, err4 = cache.snapshot()
        self.assertIsNone(snap4)
        self.assertIn("backwards", err4.get("evcc", ""))

        # Single-source energy-charts revision nulling the newest slot also fails closed
        # instead of emitting a backwards timestamp, and recovers once a newer slot arrives.
        ec_clock = {"now": NOW}
        ec_payload = {"value": {"unix_seconds": [NOW - 300, NOW], "ren_share": [78.0, 82.4]}}
        ec_cache = exp.GridEnergyCache(
            [exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/ec")],
            cache_s=60,
            max_age_s=900,
            fetcher=lambda _u, _t: ec_payload["value"],
            clock=lambda: ec_clock["now"],
        )
        ec_snap1, _ = ec_cache.snapshot()
        self.assertIsNotNone(ec_snap1)
        self.assertEqual(ec_snap1["ts"], int(NOW))

        ec_clock["now"] = NOW + 61
        ec_payload["value"] = {"unix_seconds": [NOW - 300, NOW], "ren_share": [78.0, None]}
        ec_snap2, ec_err2 = ec_cache.snapshot()
        self.assertIsNone(ec_snap2)
        self.assertIn("backwards", ec_err2.get("energy-charts", ""))

        ec_clock["now"] = NOW + 122
        ec_payload["value"] = {"unix_seconds": [NOW, NOW + 120], "ren_share": [80.0, 84.0]}
        ec_snap3, ec_err3 = ec_cache.snapshot()
        self.assertIsNotNone(ec_snap3)
        self.assertEqual(ec_err3, {})
        self.assertEqual(ec_snap3["ts"], int(NOW + 120))


class HttpHandlerWireAndFetchContractTest(unittest.TestCase):
    """Unconditional wire-level HTTP handler, fetch_json, and --once CLI tests (zero network)."""

    def setUp(self):
        self.clock = {"now": NOW}
        self.state = {
            "ec_status": 200,
            "ec_body": json.dumps(
                {"unix_seconds": [NOW - 300, NOW], "ren_share": [79.0, 82.4]}
            ).encode("utf-8"),
            "aw_status": 200,
            "aw_body": json.dumps(
                {
                    "data": [
                        {
                            "start_timestamp": int((NOW - 600) * 1000),
                            "end_timestamp": int((NOW + 3000) * 1000),
                            "marketprice": -12.0,
                            "unit": "Eur/MWh",
                        }
                    ]
                }
            ).encode("utf-8"),
            "evcc_status": 200,
            "evcc_body": json.dumps(
                {
                    "pvPower": 0.0,
                    "homePower": 120.0,
                    "batterySoc": 0.0,
                    "batteryPower": 0.0,
                    "tariffGrid": 0.18,
                    "tariffCo2": 95.0,
                }
            ).encode("utf-8"),
        }
        self.stub_cls = _make_stub_handler(self.state)

        class BoundConnection(_SocketPairHTTPConnection):
            stub_handler_cls = self.stub_cls

        self.bound_conn_cls = BoundConnection

    def test_fetch_json_rejects_redirects_oversize_nan_and_bad_utf8(self):
        with mock.patch.object(http.client, "HTTPConnection", self.bound_conn_cls):
            parsed = exp.fetch_json("http://127.0.0.1:9999/energy-charts", timeout_s=2.0)
            self.assertEqual(parsed["ren_share"][-1], 82.4)

            with self.assertRaises(urllib.error.HTTPError) as ctx:
                exp.fetch_json(
                    "http://user:secret@127.0.0.1:9999/redirect?api_key=leak",
                    timeout_s=2.0,
                )
            self.assertEqual(ctx.exception.code, 302)
            self.assertNotIn("secret", str(ctx.exception))
            self.assertNotIn("leak", str(ctx.exception))

            with self.assertRaises(urllib.error.HTTPError) as ctx_404:
                exp.fetch_json(
                    "http://user:secret@127.0.0.1:9999/missing?token=topsecret",
                    timeout_s=2.0,
                )
            self.assertEqual(ctx_404.exception.code, 404)
            self.assertNotIn("secret", str(ctx_404.exception))
            self.assertNotIn("topsecret", str(ctx_404.exception))

            with self.assertRaises(ValueError):
                exp.fetch_json("http://127.0.0.1:9999/oversize", timeout_s=2.0)

            with self.assertRaises(ValueError):
                exp.fetch_json("http://127.0.0.1:9999/nan", timeout_s=2.0)

            with self.assertRaises(ValueError):
                exp.fetch_json("http://127.0.0.1:9999/bad-utf8", timeout_s=2.0)

    def test_wire_http_handler_energy_healthz_head_404_405_and_503(self):
        with mock.patch.object(http.client, "HTTPConnection", self.bound_conn_cls):
            cache = exp.GridEnergyCache(
                [
                    exp.SourceSpec("evcc", "http://127.0.0.1:9999/evcc"),
                    exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/energy-charts"),
                    exp.SourceSpec("awattar", "http://127.0.0.1:9999/awattar"),
                ],
                cache_s=300,
                max_age_s=900,
                timeout_s=2.0,
                clock=lambda: self.clock["now"],
            )
            handler_cls = exp.make_handler(cache)

            # Passive /healthz starts cold without calling upstreams.
            status, headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/healthz")
            self.assertEqual(status, 200)
            self.assertEqual(headers["cache-control"], "no-store")
            self.assertTrue(body["ok"])
            self.assertFalse(body["has_fresh_snapshot"])

            # GET /energy serves full merged v2 snapshot.
            status, headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/energy")
            self.assertEqual(status, 200)
            self.assertEqual(headers["content-type"], "application/json")
            self.assertEqual(
                body,
                {
                    "pv_w": 0.0,
                    "load_w": 120.0,
                    "battery_soc": 0.0,
                    "battery_charge_w": 0.0,
                    "grid_renewable_pct": 82.4,
                    "grid_co2_g_kwh": 95.0,
                    "surplus_price_eur_kwh": -0.012,
                    "price_eur_kwh": 0.18,
                    "ts": int(NOW),
                },
            )

            # HEAD /energy returns 200 with Content-Length and empty body.
            status, headers, body = _dispatch_handler_over_socketpair(handler_cls, "HEAD", "/energy")
            self.assertEqual(status, 200)
            self.assertGreater(int(headers["content-length"]), 0)
            self.assertIsNone(body)

            # /healthz now reports fresh snapshot.
            status, _headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/healthz")
            self.assertEqual(status, 200)
            self.assertTrue(body["has_fresh_snapshot"])
            self.assertEqual(body["snapshot_age_s"], 0.0)

            # 404 and 405.
            status, _headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/missing")
            self.assertEqual(status, 404)
            self.assertEqual(body, {"error": "not_found"})

            status, headers, body = _dispatch_handler_over_socketpair(handler_cls, "POST", "/energy")
            self.assertEqual(status, 405)
            self.assertEqual(headers["allow"], "GET, HEAD")
            self.assertEqual(body, {"error": "method_not_allowed"})

            # All upstreams fail past max_age_s -> HTTP 503 stale_upstream.
            self.state["ec_status"] = 502
            self.state["aw_status"] = 502
            self.state["evcc_status"] = 502
            self.clock["now"] = NOW + 901
            status, _headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/energy")
            self.assertEqual(status, 503)
            self.assertEqual(body, {"error": "stale_upstream"})

    def test_wire_http_hybrid_evcc_bad_json_returns_503_not_co2_omission(self):
        self.state["evcc_body"] = json.dumps(
            {
                "pvPower": 0.0,
                "homePower": 120.0,
                "tariffCo2": 300.0,
                "ts": NOW,
            }
        ).encode("utf-8")
        self.state["ec_body"] = json.dumps(
            {"unix_seconds": [NOW - 300], "ren_share": [85.0]}
        ).encode("utf-8")
        self.state["aw_body"] = json.dumps(
            {
                "data": [
                    {
                        "start_timestamp": int((NOW - 600) * 1000),
                        "end_timestamp": int((NOW + 7200) * 1000),
                        "marketprice": -20.0,
                        "unit": "Eur/MWh",
                    }
                ]
            }
        ).encode("utf-8")

        with mock.patch.object(http.client, "HTTPConnection", self.bound_conn_cls):
            cache = exp.GridEnergyCache(
                [
                    exp.SourceSpec("evcc", "http://127.0.0.1:9999/evcc"),
                    exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/energy-charts"),
                    exp.SourceSpec("awattar", "http://127.0.0.1:9999/awattar"),
                ],
                cache_s=60,
                max_age_s=900,
                timeout_s=2.0,
                clock=lambda: self.clock["now"],
            )
            handler_cls = exp.make_handler(cache)

            status, _headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/energy")
            self.assertEqual(status, 200)
            self.assertEqual(body["grid_co2_g_kwh"], 300.0)
            self.assertEqual(body["ts"], int(NOW))

            # evcc serves malformed JSON while energy-charts and awattar stay healthy:
            # must return 503 (never 200 omitting grid_co2_g_kwh or jumping ts backwards).
            self.state["evcc_body"] = b"{malformed"
            self.clock["now"] = NOW + 61
            status, _headers, body = _dispatch_handler_over_socketpair(handler_cls, "GET", "/energy")
            self.assertEqual(status, 503)
            self.assertEqual(body, {"error": "stale_upstream"})

            status, _headers, health = _dispatch_handler_over_socketpair(handler_cls, "GET", "/healthz")
            self.assertEqual(status, 200)
            self.assertFalse(health["has_fresh_snapshot"])
            self.assertIsNone(health["snapshot_age_s"])
            self.assertEqual(health["source_states"]["evcc"], "error")

    def test_cli_help_documents_energy_stale_max_alignment(self):
        help_text = exp.build_parser().format_help()
        self.assertIn("ENERGY_STALE_MAX=900", help_text)
        self.assertIn("--max-age-s", help_text)

    def test_cli_once_mode_succeeds_and_fails_closed(self):
        live_now = int(time.time())
        self.state["ec_body"] = json.dumps(
            {"unix_seconds": [live_now], "ren_share": [88.5]}
        ).encode("utf-8")

        with mock.patch.object(http.client, "HTTPConnection", self.bound_conn_cls):
            stdout = io.StringIO()
            stderr = io.StringIO()
            with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
                rc = exp.main([
                    "--energy-charts-url", "http://127.0.0.1:9999/energy-charts",
                    "--once",
                    "--timeout", "2",
                ])
            self.assertEqual(rc, 0, stderr.getvalue())
            payload = json.loads(stdout.getvalue())
            self.assertEqual(payload["pv_w"], 0.0)
            self.assertEqual(payload["grid_renewable_pct"], 88.5)

            self.state["ec_status"] = 500
            stdout = io.StringIO()
            stderr = io.StringIO()
            with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
                rc = exp.main([
                    "--energy-charts-url", "http://127.0.0.1:9999/energy-charts",
                    "--once",
                    "--timeout", "2",
                ])
            self.assertEqual(rc, 1)
            self.assertEqual(json.loads(stderr.getvalue())["error"], "stale_upstream")


class LoopbackTcpHttpTest(unittest.TestCase):
    """Real ephemeral 127.0.0.1:0 TCP tests (skipped only when OS sandbox blocks loopback TCP)."""

    @classmethod
    def setUpClass(cls):
        cls.state = {
            "ec_status": 200,
            "ec_body": json.dumps({"unix_seconds": [NOW], "ren_share": [82.4]}).encode("utf-8"),
            "aw_status": 200,
            "aw_body": json.dumps(
                {
                    "data": [
                        {
                            "start_timestamp": int((NOW - 600) * 1000),
                            "end_timestamp": int((NOW + 3000) * 1000),
                            "marketprice": -12.0,
                        }
                    ]
                }
            ).encode("utf-8"),
            "evcc_status": 200,
            "evcc_body": json.dumps({"pvPower": 0.0, "homePower": 120.0}).encode("utf-8"),
        }
        try:
            cls.upstream = ThreadingHTTPServer(("127.0.0.1", 0), _make_stub_handler(cls.state))
        except OSError as exc:
            if exc.errno in (errno.EPERM, errno.EACCES):
                raise unittest.SkipTest("sandbox blocks AF_INET loopback bind")
            raise
        cls.upstream_port = cls.upstream.server_address[1]
        cls.upstream_thread = threading.Thread(target=cls.upstream.serve_forever, daemon=True)
        cls.upstream_thread.start()

        # Probe loopback TCP connect once; clean skip if OS sandbox forbids AF_INET connect.
        probe = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        probe.settimeout(1.0)
        try:
            probe.connect(("127.0.0.1", cls.upstream_port))
        except OSError as exc:
            cls.upstream.shutdown()
            cls.upstream.server_close()
            if exc.errno in (errno.EPERM, errno.EACCES):
                raise unittest.SkipTest("sandbox blocks AF_INET loopback connect")
            raise
        finally:
            probe.close()

    @classmethod
    def tearDownClass(cls):
        cls.upstream.shutdown()
        cls.upstream.server_close()

    def test_ephemeral_loopback_server_energy_healthz_and_503(self):
        clock = {"now": NOW}
        base = "http://127.0.0.1:%d" % self.upstream_port
        cache = exp.GridEnergyCache(
            [
                exp.SourceSpec("energy-charts", base + "/energy-charts"),
                exp.SourceSpec("awattar", base + "/awattar"),
            ],
            cache_s=300,
            max_age_s=900,
            timeout_s=2.0,
            clock=lambda: clock["now"],
        )
        server = exp.make_server("127.0.0.1", 0, cache)
        port = server.server_address[1]
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
            try:
                conn.request("GET", "/healthz")
                resp = conn.getresponse()
                self.assertEqual(resp.status, 200)
                self.assertTrue(json.loads(resp.read().decode("utf-8"))["ok"])

                conn.request("GET", "/energy")
                resp = conn.getresponse()
                self.assertEqual(resp.status, 200)
                data = json.loads(resp.read().decode("utf-8"))
                self.assertEqual(data["pv_w"], 0.0)
                self.assertEqual(data["grid_renewable_pct"], 82.4)
                self.assertEqual(data["surplus_price_eur_kwh"], -0.012)

                self.state["ec_status"] = 503
                self.state["aw_status"] = 503
                clock["now"] = NOW + 901
                conn.request("GET", "/energy")
                resp = conn.getresponse()
                self.assertEqual(resp.status, 503)
                self.assertEqual(
                    json.loads(resp.read().decode("utf-8")),
                    {"error": "stale_upstream"},
                )
            finally:
                conn.close()
        finally:
            server.shutdown()
            server.server_close()


if __name__ == "__main__":
    unittest.main()
