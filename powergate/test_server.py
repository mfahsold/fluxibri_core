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
import tempfile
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


CONFIG_KEYS = ("ENERGY_ENDPOINT", "ENERGY_TIMEOUT", "ENERGY_TTL", "ENERGY_STALE_MAX",
               "UPSTREAM_BASE", "POWERGATE_BIND", "POWERGATE_PORT", "POWERGATE_MODE",
               "POLICY_JSON", "BYPASS_TOKEN", "MODEL_SMALL", "MODEL_LARGE")


def clean_env():
    """The ambient shell must not leak into a test's configuration."""
    return {key: value for key, value in os.environ.items() if key not in CONFIG_KEYS}


class Gate:
    def __init__(self, plant_url, upstream_url, extra_env=None, env_file=None, port=None):
        self.port = port or free_port()
        env = clean_env()
        env.update({
            "ENERGY_ENDPOINT": plant_url + "/energy",
            "UPSTREAM_BASE": upstream_url + "/v1",
            "POWERGATE_PORT": str(self.port),
            "ENERGY_TTL": "0.3",
            "ENERGY_STALE_MAX": "1",
            "POLICY_JSON": json.dumps(POLICY),
        })
        env.update(extra_env or {})
        args = [sys.executable, SERVER]
        if env_file:
            env = clean_env()       # the file is the only source, so it must be read
            args += ["--env-file", env_file]
        self.process = subprocess.Popen(
            args, cwd=HERE, env=env,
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


def write_env(endpoint, upstream, port, extra=""):
    """A minimal EnvironmentFile, which is what systemd hands the unit."""
    handle = tempfile.NamedTemporaryFile("w", suffix=".env", delete=False, encoding="utf-8")
    with handle:
        handle.write("ENERGY_ENDPOINT=%s\n" % endpoint)
        handle.write("UPSTREAM_BASE=%s\n" % upstream)
        handle.write("POWERGATE_PORT=%d\n" % port)
        handle.write("POLICY_JSON=%s\n" % json.dumps(POLICY))
        handle.write(extra)
    return handle.name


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

    def test_check_mode_prints_the_resolved_configuration(self):
        path = write_env(self.plant.url + "/energy", self.upstream.url + "/v1", free_port())
        self.addCleanup(os.unlink, path)
        result = subprocess.run([sys.executable, SERVER, "--check", "--env-file", path],
                                cwd=HERE, env=clean_env(), capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("powergate config ok", result.stdout)
        self.assertIn("mode            on", result.stdout)

    def test_check_mode_reports_every_problem_before_starting(self):
        path = write_env(self.plant.url + "/energy", self.upstream.url + "/v1", free_port(),
                         extra="POWERGATE_PORT=99999\nENERGY_TTL=60\nENERGY_STALE_MAX=10\n")
        self.addCleanup(os.unlink, path)
        result = subprocess.run([sys.executable, SERVER, "--check", "--env-file", path],
                                cwd=HERE, env=clean_env(), capture_output=True, text=True)
        self.assertEqual(result.returncode, 2)
        self.assertIn("65535", result.stderr)
        self.assertIn("must not exceed", result.stderr)

    def test_the_env_file_drives_a_running_gate(self):
        port = free_port()
        path = write_env(self.plant.url + "/energy", self.upstream.url + "/v1", port,
                         extra="ENERGY_TTL=0.3\nENERGY_STALE_MAX=1\n")
        self.addCleanup(os.unlink, path)
        gate = Gate(self.plant.url, self.upstream.url, env_file=path, port=port)
        self.gates.append(gate)
        status, headers, _ = gate.post({"model": "x"})
        self.assertEqual(status, 200)
        self.assertEqual(headers.get("X-Power-Tier"), "large")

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
