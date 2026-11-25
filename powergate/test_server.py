#!/usr/bin/env python3
"""HTTP-level tests for the gate: allow, refuse, stale, bypass, upstream join.

The policy tests in test_budget.py check arithmetic. These start the real
server, point it at a stub plant and a stub model, and check what a client
actually receives — status, headers, rewritten body, Retry-After.
"""

from __future__ import annotations

import json
import os
import socket
import subprocess
import sys
import threading
import time
import unittest
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
SERVER = os.path.join(HERE, "server.py")

POLICY = {
    "reserve_w": 0.0,
    "small_threshold_w": 100.0,
    "large_threshold_w": 400.0,
    "batch_threshold_w": 900.0,
    "small_max_tokens": 256,
    "large_max_tokens": 512,
    "batch_max_tokens": 1024,
    "battery_floor": 30.0,
    "battery_buffer": 70.0,
}


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


class Stub:
    """One HTTP server with a handler driven by a mutable dict."""

    def __init__(self, handler_class):
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), handler_class)
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def url(self):
        return "http://127.0.0.1:%d" % self.port

    def close(self):
        self.server.shutdown()
        self.server.server_close()


STATE = {"snapshot": {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0},
         "status": 200, "requests": []}


class Plant(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        status = STATE["status"]
        blob = json.dumps(STATE["snapshot"]).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)


class Upstream(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _record(self, body):
        STATE["requests"].append({"path": self.path, "body": body})
        blob = json.dumps({
            "id": "stub",
            "choices": [{"index": 0, "message": {"role": "assistant", "content": "pong"}}],
            "usage": {"prompt_tokens": 1, "completion_tokens": 1},
        }).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        self._record(self.rfile.read(length).decode("utf-8"))

    def do_GET(self):
        self._record("")


class Gate:
    def __init__(self, plant_url, upstream_url, extra_env=None):
        self.port = free_port()
        env = dict(os.environ)
        env.update({
            "ENERGY_ENDPOINT": plant_url + "/energy",
            "UPSTREAM_BASE": upstream_url + "/v1",
            "POWERGATE_PORT": str(self.port),
            "ENERGY_TTL": "0.3",
            "ENERGY_STALE_MAX": "1",
            "POLICY_JSON": json.dumps(POLICY),
        })
        env.pop("POWERGATE_MODE", None)
        env.pop("BYPASS_TOKEN", None)
        env.update(extra_env or {})
        self.process = subprocess.Popen(
            [sys.executable, SERVER], cwd=HERE, env=env,
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        self.url = "http://127.0.0.1:%d" % self.port
        self.wait_until_up()

    def wait_until_up(self):
        deadline = time.time() + 10
        while time.time() < deadline:
            try:
                with urllib.request.urlopen(self.url + "/healthz", timeout=0.5):
                    return
            except (urllib.error.URLError, OSError):
                time.sleep(0.05)
        raise AssertionError("gate did not start")

    def post(self, payload, headers=None):
        body = json.dumps(payload).encode("utf-8")
        request = urllib.request.Request(
            self.url + "/v1/chat/completions", data=body, method="POST",
            headers={"content-type": "application/json", **(headers or {})},
        )
        try:
            with urllib.request.urlopen(request, timeout=10) as response:
                return response.status, dict(response.headers), json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, dict(error.headers), json.loads(error.read())

    def close(self):
        self.process.terminate()
        try:
            self.process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.process.kill()


class GateTest(unittest.TestCase):
    def setUp(self):
        STATE["snapshot"] = {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0}
        STATE["status"] = 200
        STATE["requests"] = []
        self.plant = Stub(Plant)
        self.upstream = Stub(Upstream)
        self.gates = []
        self.addCleanup(self.plant.close)
        self.addCleanup(self.upstream.close)

    def tearDown(self):
        for gate in self.gates:
            gate.close()

    def start(self, **extra_env):
        gate = Gate(self.plant.url, self.upstream.url, extra_env)
        self.gates.append(gate)
        return gate

    def test_surplus_is_allowed_and_the_body_is_rewritten(self):
        gate = self.start()
        status, headers, body = gate.post({"model": "gpt-4", "max_tokens": 99999})
        self.assertEqual(status, 200)
        self.assertEqual(body["choices"][0]["message"]["content"], "pong")
        self.assertEqual(headers.get("X-Power-Tier"), "large")
        self.assertEqual(headers.get("X-Power-Surplus-W"), "900")
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["model"], "bonsai-27b")
        self.assertEqual(sent["max_tokens"], 1024)

    def test_upstream_path_does_not_double_the_version_prefix(self):
        gate = self.start()
        gate.post({"model": "x"})
        self.assertEqual(STATE["requests"][-1]["path"], "/v1/chat/completions")

    def test_small_request_keeps_its_own_token_budget(self):
        gate = self.start()
        gate.post({"model": "x", "max_tokens": 32})
        self.assertEqual(json.loads(STATE["requests"][-1]["body"])["max_tokens"], 32)

    def test_no_surplus_is_refused_with_retry_after(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 300.0, "battery_soc": 10.0}
        gate = self.start()
        status, headers, body = gate.post({"model": "x"})
        self.assertEqual(status, 503)
        self.assertIn("Retry-After", headers)
        self.assertEqual(body["error"]["type"], "power_budget")
        self.assertEqual(STATE["requests"], [])

    def test_stale_signal_fails_closed(self):
        STATE["status"] = 500
        STATE["snapshot"] = {"pv_w": 1000.0}
        gate = self.start()
        time.sleep(1.6)
        status, headers, body = gate.post({"model": "x"})
        self.assertEqual(status, 503)
        self.assertEqual(body["error"]["message"], "stale power signal")

    def test_bypass_token_skips_the_budget(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 300.0, "battery_soc": 10.0}
        gate = self.start(BYPASS_TOKEN="operator-secret")
        status, _, _ = gate.post({"model": "x"}, {"X-Power-Bypass": "operator-secret"})
        self.assertEqual(status, 200)
        status, _, _ = gate.post({"model": "x"}, {"X-Power-Bypass": "wrong"})
        self.assertEqual(status, 503)

    def test_power_endpoint_explains_the_decision(self):
        gate = self.start()
        with urllib.request.urlopen(gate.url + "/power", timeout=5) as response:
            payload = json.loads(response.read())
        self.assertEqual(payload["decision"]["tier"], "large")
        self.assertTrue(payload["decision"]["allowed"])
        self.assertEqual(payload["signals"]["pv_w"], 1000.0)
        self.assertLess(payload["age_s"], 5)


if __name__ == "__main__":
    unittest.main()
