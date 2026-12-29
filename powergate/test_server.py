#!/usr/bin/env python3
"""HTTP-level tests for the gate: allow, refuse, stale, bypass, upstream join.

The policy tests in test_policy.py check arithmetic. These start the real
server, point it at a stub plant and a stub model, and check what a client
actually receives — status, headers, rewritten body, Retry-After.
"""

from __future__ import annotations

import json
import importlib.util
import io
import os
import re
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.request
from dataclasses import replace
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock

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
        self.thread = threading.Thread(target=self.server.serve_forever,
                                       kwargs={"poll_interval": 0.02}, daemon=True)
        self.thread.start()

    @property
    def url(self):
        return "http://127.0.0.1:%d" % self.port

    def close(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()


STATE = {"snapshot": {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0},
         "status": 200, "requests": []}


def serve_sse(handler, gap=0.6, truncated=False):
    """Two events with a sleep between them: if the gate forwards, the
    client reads the first event while the upstream still owes the second.
    If the gate buffers, both arrive at once and the timing asserts fail."""
    handler.send_response(200)
    handler.send_header("Content-Type", "text/event-stream")
    handler.send_header("Transfer-Encoding", "chunked")
    handler.end_headers()
    events = ('data: {"choices":[{"delta":{"content":"mor"}}]}\n\n',
              "data: [DONE]\n\n")
    if truncated:
        events = events[:1]
    for i, frag in enumerate(events):
        raw = frag.encode("utf-8")
        handler.wfile.write(b"%X\r\n%s\r\n" % (len(raw), raw))
        handler.wfile.flush()
        if i == 0:
            time.sleep(gap)
    handler.wfile.write(b"0\r\n\r\n")
    handler.wfile.flush()




class Plant(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        STATE["plant_fetches"] = STATE.get("plant_fetches", 0) + 1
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
        STATE["requests"].append({"path": self.path, "body": body,
                                  "authorization": self.headers.get("Authorization", "")})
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
        body = self.rfile.read(length).decode("utf-8")
        STATE["requests"].append({"path": self.path, "body": body,
                                  "authorization": self.headers.get("Authorization", ""),
                                  "bypass": self.headers.get("X-Power-Bypass"),
                                  "request_id": self.headers.get("X-Request-ID"),
                                  "fluxibri_id": self.headers.get("X-Fluxibri-Request")})
        if '"stream": true' in body and STATE["stream_case"] != "json":
            truncated = STATE["stream_case"] == "truncated"
            return serve_sse(self, gap=0 if truncated else 0.6, truncated=truncated)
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

    def do_GET(self):
        if self.path.split("?", 1)[0] != "/healthz":
            self._record("")


CONFIG_KEYS = ("ENERGY_ENDPOINT", "ENERGY_TIMEOUT", "ENERGY_TTL", "ENERGY_STALE_MAX",
               "UPSTREAM_BASE", "POWERGATE_BIND", "POWERGATE_PORT", "POWERGATE_MODE",
               "POWERGATE_LISTEN_BACKLOG",
               "POLICY_JSON", "BYPASS_TOKEN", "MODEL_SMALL", "MODEL_LARGE",
               "CHANNELS_JSON", "MODEL_POOLS_JSON", "MODEL_VISION", "MODEL_VOICE", "VOICE_ALIAS")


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
        # The decision log is part of what the gate does; keep it for assertions.
        self.log_file = tempfile.NamedTemporaryFile(
            "w+", suffix=".log", prefix="fluxibri-gate-", delete=False,
            encoding="utf-8")
        self.process = subprocess.Popen(
            args, cwd=HERE, env=env,
            stdout=subprocess.DEVNULL, stderr=self.log_file,
        )
        self.url = "http://127.0.0.1:%d" % self.port
        try:
            self.wait_until_up()
        except BaseException:
            self.close()
            raise

    def log_text(self):
        self.log_file.flush()
        with open(self.log_file.name, encoding="utf-8") as handle:
            return handle.read()

    def wait_until_up(self):
        deadline = time.monotonic() + 10
        while self.process.poll() is None and time.monotonic() < deadline:
            try:
                with urllib.request.urlopen(self.url + "/healthz", timeout=0.5):
                    return
            except (urllib.error.URLError, OSError):
                time.sleep(0.05)
        raise AssertionError("gate did not start:\n" + self.log_text())

    def post(self, payload, headers=None):
        return self.request("/v1/chat/completions", payload, headers)

    def request(self, path, payload, headers=None):
        body = json.dumps(payload).encode("utf-8") if payload is not None else b""
        request = urllib.request.Request(
            self.url + path, data=body, method="POST",
            headers={"content-type": "application/json", **(headers or {})},
        )
        try:
            with urllib.request.urlopen(request, timeout=10) as response:
                return response.status, dict(response.headers), json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, dict(error.headers), json.loads(error.read())

    def get(self, path):
        try:
            with urllib.request.urlopen(self.url + path, timeout=10) as response:
                return response.status, json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, json.loads(error.read())

    def close(self):
        self.process.terminate()
        try:
            self.process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.process.kill()
            self.process.wait()
        self.log_file.close()
        try:
            os.unlink(self.log_file.name)
        except OSError:
            pass


def log_events(gate):
    """Parse the gate's decision lines into (event, fields) pairs."""
    events = []
    for line in gate.log_text().splitlines():
        match = re.match(r"^\S+ (gate\.\w+) (.*)$", line)
        if not match:
            continue
        fields = {}
        for field in re.finditer(r'(\w+)=("[^"]*"|\S+)', match.group(2)):
            fields[field.group(1)] = field.group(2).strip('"')
        events.append((match.group(1), fields))
    return events


def one_event(gate, name):
    matches = [fields for event, fields in log_events(gate) if event == name]
    if len(matches) != 1:
        raise AssertionError("expected one %s, got %r" % (name, matches))
    return matches[0]


def last_event(gate, name):
    matches = [fields for event, fields in log_events(gate) if event == name]
    if not matches:
        raise AssertionError("no %s in the log" % name)
    return matches[-1]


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


class ListenerTest(unittest.TestCase):
    def test_listener_applies_configured_backlog_before_accepting_connections(self):
        import config
        import server

        settings = replace(config.load({
            "POWERGATE_MODE": "off",
            "POWERGATE_LISTEN_BACKLOG": "48",
        }), port=0)
        with mock.patch.object(socket.socket, "listen") as listen:
            with server.PowergateHTTPServer(settings):
                listen.assert_called_once_with(settings.listen_backlog)

    def test_listener_binds_without_resolving_its_own_name(self):
        import config
        import server

        settings = replace(config.load({"POWERGATE_MODE": "off"}), port=0)
        with mock.patch.object(socket, "getfqdn", side_effect=AssertionError("unexpected lookup")):
            with server.PowergateHTTPServer(settings) as listener:
                self.assertEqual((listener.server_name, listener.server_port), listener.server_address)
                self.assertGreater(listener.server_port, 0)

    def test_listener_rejects_a_body_over_its_limit_before_reading(self):
        from email.message import Message
        import server

        handler = object.__new__(server.Handler)
        handler.headers = Message()
        handler.headers["Content-Length"] = str(server.MAX_REQUEST_BODY_BYTES + 1)
        handler.rfile = mock.Mock()
        handler.send_json = mock.Mock()
        self.assertIsNone(handler.read_body())
        self.assertTrue(handler.close_connection)
        self.assertEqual(handler.send_json.call_args.args[0], 413)
        handler.rfile.read.assert_not_called()


class GateTest(unittest.TestCase):
    def setUp(self):
        STATE["snapshot"] = {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0}
        STATE["status"] = 200
        STATE["requests"] = []
        STATE["stream_case"] = "default"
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

    def test_request_id_survives_gate_proxy_backend_and_cannot_be_spoofed(self):
        path = os.path.join(HERE, "..", "workers", "on_demand.py")
        spec = importlib.util.spec_from_file_location("on_demand_test", path)
        proxy_module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(proxy_module)

        class ReadyBackend:
            host, port = "127.0.0.1", self.upstream.port

            def acquire(self):
                pass

            def release(self):
                pass

        proxy = ThreadingHTTPServer(("127.0.0.1", 0), proxy_module.Handler)
        proxy.backend = ReadyBackend()
        proxy.quiet = False
        thread = threading.Thread(target=proxy.serve_forever,
                                  kwargs={"poll_interval": 0.02}, daemon=True)
        thread.start()
        self.addCleanup(lambda: (proxy.shutdown(), proxy.server_close(), thread.join()))
        gate = self.start(UPSTREAM_BASE="http://127.0.0.1:%d/v1" % proxy.server_address[1])
        with mock.patch("sys.stderr", new_callable=io.StringIO) as log:
            status, headers, _ = gate.post(
                {"model": "x", "messages": [{"role": "user", "content": "hi"}]},
                {"X-Request-ID": "invalid id!", "X-Fluxibri-Request": "forged-id"},
            )
        self.assertEqual(status, 200)
        identifier = headers["X-Fluxibri-Request"]
        self.assertRegex(identifier, r"^r_[0-9a-f]{8}$")
        self.assertEqual(STATE["requests"][-1]["request_id"], identifier)
        self.assertEqual(STATE["requests"][-1]["fluxibri_id"], identifier)
        self.assertIn("request method=POST status=200 id=" + identifier, log.getvalue())
        self.assertNotIn("forged-id", log.getvalue())
        self.assertEqual(one_event(gate, "gate.request")["id"], identifier)
        self.assertEqual(one_event(gate, "gate.forward")["id"], identifier)
        request = urllib.request.Request(
            gate.url + "/v1/chat/completions",
            data=json.dumps({
                "model": "x", "stream": True,
                "messages": [{"role": "user", "content": "hi"}],
            }).encode(),
            headers={"Content-Type": "application/json", "X-Request-ID": "stream-42",
                     "X-Fluxibri-Request": "forged-stream"}, method="POST")
        with mock.patch("sys.stderr", new_callable=io.StringIO) as log:
            with urllib.request.urlopen(request, timeout=10) as response:
                self.assertEqual(response.headers["X-Fluxibri-Request"], "stream-42")
                self.assertIn(b"[DONE]", response.read())
        self.assertEqual(STATE["requests"][-1]["request_id"], "stream-42")
        self.assertEqual(STATE["requests"][-1]["fluxibri_id"], "stream-42")
        self.assertIn("request method=POST status=200 id=stream-42", log.getvalue())
        self.assertNotIn("forged-stream", log.getvalue())

    def test_upstream_model_loading_header_and_retry(self):
        class LoadingWorker(BaseHTTPRequestHandler):
            calls = 0

            def log_message(self, *args):
                pass

            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                type(self).calls += 1
                loading = type(self).calls <= 5
                body = json.dumps({"detail": {"code": "model_loading"}} if loading
                                  else {"result": "ready"}).encode()
                self.send_response(503 if loading else 200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Retry-After", "1")
                if loading:
                    self.send_header("X-Fluxibri-Error-Code", "upstream_error")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        worker = Stub(LoadingWorker)
        self.addCleanup(worker.close)
        gate = self.start(UPSTREAM_BASE=worker.url + "/v1")
        msg = [{"role": "user", "content": "hi"}]
        for i in range(5):
            status, headers, body = gate.post({"model": "x", "stream": i % 2 == 0, "messages": msg})
            self.assertEqual(status, 503)
            self.assertEqual(body["detail"]["code"], "model_loading")
            self.assertEqual(headers.get("X-Fluxibri-Error-Code"), "model_loading")
            self.assertEqual(headers.get("Retry-After"), "1")
        _, state = gate.get("/channels")
        self.assertFalse(state["channels"][0]["circuit_open"])
        self.assertEqual(state["channels"][0]["circuit_failures"], 0)
        self.assertEqual(state["channels"][0]["last_outcome"], "model_loading")
        status, headers, body = gate.post({"model": "x", "messages": msg})
        self.assertEqual(status, 200)
        self.assertEqual(body["result"], "ready")
        self.assertNotIn("X-Fluxibri-Error-Code", headers)

    def test_4xx_worker_response_is_not_reported_as_complete(self):
        class BadWorker(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                body = json.dumps({"error": {"type": "request",
                                              "message": "bad request"}}).encode()
                self.send_response(400)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        worker = Stub(BadWorker)
        self.addCleanup(worker.close)
        gate = self.start(UPSTREAM_BASE=worker.url + "/v1")
        status, _headers, body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["message"], "bad request")
        _status, state = gate.get("/channels")
        row = state["channels"][0]
        self.assertEqual(row["last_outcome"], "client_error")
        self.assertEqual(row["last_status"], 400)
        self.assertFalse(row["circuit_open"])
        self.assertEqual(row["circuit_failures"], 0)

    def test_generic_upstream_503_is_not_model_loading(self):
        class ErrorWorker(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                body = b'{"detail":{"code":"unavailable"}}'
                self.send_response(503)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        worker = Stub(ErrorWorker)
        self.addCleanup(worker.close)
        gate = self.start(UPSTREAM_BASE=worker.url + "/v1")
        status, headers, body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 503)
        self.assertEqual(body["detail"]["code"], "unavailable")
        self.assertNotIn("X-Fluxibri-Error-Code", headers)

    def test_surplus_is_allowed_and_the_body_is_rewritten(self):
        gate = self.start()
        status, headers, body = gate.post({
            "model": "gpt-4", "max_tokens": 99999,
            "messages": [{"role": "user", "content": "hi"}],
        })
        self.assertEqual(status, 200)
        self.assertEqual(body["choices"][0]["message"]["content"], "pong")
        self.assertEqual(headers.get("X-Power-Tier"), "large")
        self.assertEqual(headers.get("X-Power-Surplus-W"), "900")
        # The grant travels back with the answer: a client sizes its own
        # request (e.g. tool rounds) by it once per turn.
        self.assertEqual(headers.get("X-Power-Tokens"), "1024")
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["model"], "mlx-community/gemma-4-12B-it-4bit")
        self.assertEqual(sent["max_tokens"], 1024)

    def test_a_required_tier_above_the_grant_is_refused_not_downgraded(self):
        STATE["snapshot"] = {"pv_w": 300.0, "load_w": 100.0, "battery_soc": 50.0}
        gate = self.start()
        status, headers, body = gate.post(
            {"model": "x", "messages": [{"role": "user", "content": "hi"}]},
            headers={"X-Required-Tier": "large"},
        )
        self.assertEqual(status, 503)
        self.assertIn("Retry-After", headers)
        self.assertEqual(body["error"]["type"], "power_budget")
        self.assertIn("required tier large", body["error"]["message"])
        self.assertEqual(STATE["requests"], [])

    def test_required_tier_header_is_gate_contract_not_upstream_data(self):
        gate = self.start()
        status, _, _ = gate.post(
            {"model": "x", "messages": [{"role": "user", "content": "hi"}]},
            headers={"X-Required-Tier": "small"},
        )
        self.assertEqual(status, 200)
        self.assertNotIn("x-required-tier", STATE["requests"][-1])

    def test_upstream_path_does_not_double_the_version_prefix(self):
        gate = self.start()
        gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(STATE["requests"][-1]["path"], "/v1/chat/completions")

    def test_channel_header_fills_in_when_the_caller_sends_none(self):
        env = {"CHANNELS_JSON": json.dumps({
            "text": {"base": self.upstream.url, "capability": "text",
                     "headers": {"Authorization": "Bearer channel-key"}}})}
        gate = self.start(**env)
        status, _, _ = gate.post({"model": "m", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual(STATE["requests"][-1]["authorization"], "Bearer channel-key")

    def test_a_caller_authorization_wins_over_the_channel_header(self):
        env = {"CHANNELS_JSON": json.dumps({
            "text": {"base": self.upstream.url, "capability": "text",
                     "headers": {"Authorization": "Bearer channel-key"}}})}
        gate = self.start(**env)
        gate.post(
            {"model": "m", "messages": [{"role": "user", "content": "hi"}]},
            headers={"Authorization": "Bearer mine"},
        )
        self.assertEqual(STATE["requests"][-1]["authorization"], "Bearer mine")

    def test_channel_params_merge_and_caller_wins(self):
        env = {"CHANNELS_JSON": json.dumps({
            "text": {"base": self.upstream.url, "capability": "text", "draw_w": 10.0,
                     "params": {"temperature": 0.2, "top_k": 30}}})}
        gate = self.start(**env)
        # the caller's temperature survives; the channel default rides along
        status, _, _ = gate.post({"model": "m", "temperature": 0.9,
                                  "messages": [{"role": "user", "content": "x"}]})
        self.assertEqual(status, 200)
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["temperature"], 0.9)
        self.assertEqual(sent["top_k"], 30)
        # a request without a preference gets the channel default
        gate.post({"model": "m", "messages": [{"role": "user", "content": "x"}]})
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["temperature"], 0.2)
        self.assertEqual(sent["top_k"], 30)

    def test_tool_specific_defaults_apply_only_to_the_matching_forced_call(self):
        field = "chat_template_kwargs"
        gate = self.start(CHANNELS_JSON=json.dumps({"text": {
            "base": self.upstream.url, "capability": "text",
            "forced_tool_params": {"power_status": {field: {"enable_thinking": False}}}}}))
        chosen = {"type": "function", "function": {"name": "power_status"}}
        def forwarded(**kwargs):
            status, _, _ = gate.post({
                "model": "m", "tools": [chosen],
                "messages": [{"role": "user", "content": "hi"}], **kwargs,
            })
            self.assertEqual(status, 200)
            return json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(forwarded(tool_choice=chosen)[field], {"enable_thinking": False})
        self.assertEqual(forwarded(tool_choice=chosen, chat_template_kwargs={"enable_thinking": True})[field],
                         {"enable_thinking": True})
        self.assertNotIn(field, forwarded(tool_choice="auto"))
        self.assertNotIn(field, forwarded(tool_choice=chosen, tools=[]))

    def test_small_request_keeps_its_own_token_budget(self):
        gate = self.start()
        gate.post({"model": "x", "max_tokens": 32, "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(json.loads(STATE["requests"][-1]["body"])["max_tokens"], 32)

    def test_completion_cap_normalizes_alias_and_unlimited_value(self):
        gate = self.start()
        self.assertEqual(gate.post({
            "model": "x", "max_tokens": -1, "max_completion_tokens": 23,
            "messages": [{"role": "user", "content": "hi"}],
        })[0], 200)
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["max_tokens"], 23)
        self.assertNotIn("max_completion_tokens", sent)

    def test_no_surplus_is_refused_with_retry_after(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 300.0, "battery_soc": 10.0}
        gate = self.start()
        status, headers, body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 503)
        self.assertIn("Retry-After", headers)
        # "power": the hour is dark. "power_budget" stays reserved for the
        # ledger's spent-for-today verdict — a client must be able to tell
        # the two apart.
        self.assertEqual(body["error"]["type"], "power")
        self.assertEqual(body["error"]["code"], "insufficient_surplus")
        self.assertEqual(body["error"]["retry_after_s"], int(headers["Retry-After"]))
        self.assertEqual(body["power"]["code"], "insufficient_surplus")
        self.assertEqual(headers.get("X-Fluxibri-Error-Type"), "power")
        self.assertEqual(headers.get("X-Fluxibri-Error-Code"), "insufficient_surplus")
        self.assertEqual(STATE["requests"], [])

    def test_simulation_is_labelled_without_bypassing_admission(self):
        STATE["snapshot"] = {"pv_w": 0, "load_w": 300, "battery_soc": 10, "sim_clock_s": 0}
        gate = self.start()
        status, reading = gate.get("/power")
        self.assertEqual(status, 200)
        self.assertEqual(reading["source"], "simulated")
        self.assertEqual(reading["mode"], "on")
        self.assertFalse(reading["decision"]["allowed"])

    def test_stale_signal_fails_closed(self):
        STATE["status"] = 500
        STATE["snapshot"] = {"pv_w": 1000.0}
        gate = self.start()
        time.sleep(1.6)
        status, headers, body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 503)
        self.assertEqual(body["error"]["message"], "stale power signal")

    def test_invalid_fresh_reading_cannot_extend_cached_permission(self):
        gate = self.start(ENERGY_TTL="0")
        msg = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        self.assertEqual(gate.post(msg)[0], 200)
        STATE["snapshot"] = {"pv_w": 1000, "load_w": "unavailable", "battery_soc": 95}
        status, _headers, body = gate.post(msg)
        self.assertEqual(status, 503)
        self.assertEqual(body["error"]["message"], "stale power signal")
        self.assertFalse(body["power"]["allowed"])
        self.assertIn("load_w", body["power"]["error"])
        self.assertEqual(len(STATE["requests"]), 1)

    def test_successful_http_refresh_cannot_revalidate_old_source_data(self):
        STATE["snapshot"] = {"pv_w": 1000, "load_w": 100,
                             "timestamp": time.time() - 300}
        gate = self.start()
        power = gate.get("/power")[1]
        self.assertFalse(power["decision"]["allowed"])
        self.assertIsNone(power["next_window_s"])
        self.assertIn("ENERGY_STALE_MAX", power["error"])
        self.assertEqual(gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})[0], 503)
        self.assertEqual(STATE["requests"], [])

    def test_exporter_failure_is_cached_without_granting_again(self):
        STATE["status"] = 500
        STATE["plant_fetches"] = 0
        gate = self.start(ENERGY_TTL="5", ENERGY_STALE_MAX="30")
        for _ in range(3):
            self.assertEqual(gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})[0], 503)
        self.assertEqual(STATE["plant_fetches"], 1)

    def _stream_request(self, gate, payload):
        body = json.dumps(payload).encode("utf-8")
        request = urllib.request.Request(
            gate.url + "/v1/chat/completions", data=body, method="POST",
            headers={"content-type": "application/json"})
        return urllib.request.urlopen(request, timeout=10)

    def test_stream_is_forwarded_event_by_event(self):
        gate = self.start()
        started = time.time()
        with self._stream_request(gate, {
            "model": "x", "stream": True,
            "messages": [{"role": "user", "content": "hi"}],
        }) as response:
            self.assertEqual(response.headers.get("Content-Type"), "text/event-stream")
            self.assertEqual(response.headers.get("Connection"), "close")
            self.assertIn("X-Power-Tier", response.headers)
            first = response.readline()
            waited_first = time.time() - started
            self.assertIn(b"mor", first)              # event one, while event two sleeps
            done_at = None
            for _ in range(8):                        # blank lines are separators, not events
                line = response.readline()
                if not line:
                    break
                if b"[DONE]" in line:
                    done_at = time.time() - started
                    break
            self.assertIsNotNone(done_at)
            self.assertLess(waited_first, 0.45)       # not batched…
            self.assertGreaterEqual(done_at, 0.5)     # …and not eager-EOF either

    def test_refusal_stays_json_even_when_streaming(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 300.0, "battery_soc": 10.0}
        gate = self.start()
        status, headers, body = gate.post({
            "model": "x", "stream": True,
            "messages": [{"role": "user", "content": "hi"}],
        })
        self.assertEqual(status, 503)
        self.assertIn("Retry-After", headers)
        self.assertEqual(body["error"]["type"], "power")
        self.assertEqual(STATE["requests"], [])       # the stream never opened upstream

    def test_midstream_termination_surfaces_error_and_opens_circuit(self):
        STATE["stream_case"] = "truncated"
        gate = self.start()
        msg = [{"role": "user", "content": "hi"}]
        for _ in range(3):
            with self._stream_request(gate, {"model": "x", "stream": True, "messages": msg}) as response:
                body = response.read()
                self.assertIn(b"mor", body)
                self.assertIn(b"event: error", body)
                self.assertIn(b"completion marker", body)
                self.assertNotIn(b"[DONE]", body)
        denied, headers, _ = gate.post({"model": "x", "messages": msg})
        self.assertEqual(denied, 503)
        self.assertIn("Retry-After", headers)
        self.assertEqual(len(STATE["requests"]), 3)
        logged = [fields for event, fields in log_events(gate) if event == "gate.forward"]
        self.assertEqual([fields["outcome"] for fields in logged], ["upstream_truncated"] * 3)
        self.assertTrue(all("first_data_ms" in fields for fields in logged))

    def test_non_streaming_worker_response_keeps_its_json_content_type(self):
        STATE["stream_case"] = "json"
        gate = self.start()
        status, headers, response = gate.post({
            "model": "x", "stream": True,
            "messages": [{"role": "user", "content": "hi"}],
        })
        self.assertEqual(status, 200)
        self.assertEqual(headers["Content-Type"], "application/json")
        self.assertEqual(response["choices"][0]["message"]["content"], "pong")

    def test_bypass_token_skips_the_budget(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 300.0, "battery_soc": 10.0}
        gate = self.start(BYPASS_TOKEN="operator-secret")
        msg = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        status, _, _ = gate.post(msg, {"X-Power-Bypass": "operator-secret"})
        self.assertEqual(status, 200)
        self.assertIsNone(STATE["requests"][-1]["bypass"])
        status, _, _ = gate.post(msg, {"X-Power-Bypass": "wrong"})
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
        status, headers, _ = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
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


    def test_decision_log_explains_an_allowed_text_request(self):
        gate = self.start()
        status, headers, _body = gate.post({
            "model": "gpt-4", "max_tokens": 99999,
            "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["capability"], "text")
        self.assertEqual(request["job_class"], "interactive")
        self.assertEqual(request["requested"], "gpt-4")
        self.assertEqual(request["model"], "mlx-community/gemma-4-12B-it-4bit")
        self.assertEqual(request["channel"], "text")
        self.assertEqual(request["tier"], "large")
        self.assertEqual(request["allowed"], "true")
        self.assertEqual(request["max_tokens"], "1024")
        self.assertEqual(headers.get("X-Fluxibri-Request"), request["id"])
        forward = one_event(gate, "gate.forward")
        self.assertEqual(forward["id"], request["id"])
        self.assertEqual(forward["status"], "200")

    def test_log_lines_escape_model_controls_and_hide_http_queries(self):
        gate = self.start()
        marker = "secret-query-value-1742"
        with urllib.request.urlopen(gate.url + "/power?token=" + marker, timeout=5) as response:
            self.assertEqual(response.status, 200)
        model = "example\nforged-log-entry\rnext"
        status, _, _ = gate.post({"model": model, "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        text = gate.log_text()
        self.assertNotIn(marker, text)
        self.assertNotIn("\nforged-log-entry", text)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["requested"], "example\\u000aforged-log-entry\\u000dnext")
        self.assertEqual(one_event(gate, "gate.forward")["id"], request["id"])

    def test_access_log_handles_request_rejected_before_path_parsing(self):
        gate = self.start()
        with socket.create_connection(("127.0.0.1", gate.port), timeout=5) as conn:
            conn.sendall(b"GET / HTTP/2.0\r\n\r\n")
            response = conn.recv(4096)
        self.assertIn(b"505", response)
        self.assertEqual(gate.get("/power")[0], 200)

    def test_bad_request_error_log_omits_raw_query_and_recovers(self):
        gate = self.start()
        secret = "private-query-secret-278"
        with socket.create_connection(("127.0.0.1", gate.port), timeout=5) as conn:
            conn.sendall(("GET /?token=" + secret + " HTTP/1.1 EXTRA\r\n\r\n").encode())
            response = conn.recv(4096)
        self.assertIn(b"400", response)
        self.assertEqual(gate.get("/power")[0], 200)
        text = gate.log_text()
        self.assertIn("protocol_error status=400", text)
        self.assertNotIn(secret, text)

    def test_decision_log_explains_a_refusal_and_never_forwards(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 10.0}
        gate = self.start()
        status, headers, _body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 503)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["allowed"], "false")
        self.assertEqual(request["retry_after_s"], "300")
        self.assertIn("no production", request["reason"])
        self.assertEqual(headers.get("Retry-After"), "300")
        self.assertNotIn("gate.forward", [event for event, _ in log_events(gate)])

    def test_decision_log_names_a_missing_vision_channel(self):
        gate = self.start()
        status, _headers, _body = gate.post({"model": "x", "messages": [
            {"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAAA"}}]}]})
        self.assertEqual(status, 503)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["capability"], "vision")
        self.assertEqual(request["allowed"], "false")
        self.assertIn("no MODEL_VISION channel", request["reason"])

    def test_bypass_is_named_in_the_log(self):
        gate = self.start(BYPASS_TOKEN="secret-token-1234")
        status, _headers, _body = gate.post(
            {"model": "gpt-4", "messages": [{"role": "user", "content": "hi"}]},
            headers={"X-Power-Bypass": "secret-token-1234"})
        self.assertEqual(status, 200)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["bypass"], "true")
        self.assertEqual(request["reason"], "gating bypassed")
        self.assertEqual(request["model"], "gpt-4")

    def test_named_model_log_says_when_it_was_kept(self):
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.upstream.url + "/v1", "capability": "text",
                     "draw_w": 15.4},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["bonsai-4b"], "draw_w": 5.0},
        }
        gate = self.start(CHANNELS_JSON=json.dumps(channels))
        status, _headers, _body = gate.post({"model": "bonsai-4b", "max_tokens": 8,
                                             "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["named"], "named model kept")
        self.assertEqual(request["model"], "bonsai-4b")
        self.assertEqual(request["channel"], "worker")

    def test_named_model_log_says_when_the_watts_rejected_it(self):
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.upstream.url + "/v1", "capability": "text",
                     "draw_w": 15.4},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["big-pack"], "draw_w": 40.0},
        }
        gate = self.start(CHANNELS_JSON=json.dumps(channels))
        STATE["snapshot"] = {"pv_w": 300.0, "load_w": 100.0, "battery_soc": 50.0}
        status, _headers, _body = gate.post({"model": "big-pack", "max_tokens": 8,
                                             "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        request = one_event(gate, "gate.request")
        self.assertEqual(request["named"], "named channel above the granted watts")
        self.assertEqual(request["channel"], "text")


    def test_a_dead_channel_opens_the_breaker_and_is_refused_fast(self):
        gate = self.start(CHANNELS_JSON=json.dumps({
            "text": {"base": "http://127.0.0.1:1/v1", "capability": "text"}}))
        msg = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        for _ in range(3):
            status, _headers, _body = gate.post(msg)
            self.assertEqual(status, 502)
        status, headers, body = gate.post(msg)
        self.assertEqual(status, 503)
        self.assertIn("cooling down", body["error"]["message"])
        self.assertIn("Retry-After", headers)
        self.assertEqual(last_event(gate, "gate.request")["circuit"], "open")
        _status, channels = gate.get("/channels")
        self.assertEqual(channels["channels"][0]["wanted"], 1)

    def test_channels_show_the_last_observed_outcome_before_the_breaker_opens(self):
        gate = self.start(CHANNELS_JSON=json.dumps({
            "text": {"base": "http://127.0.0.1:1/v1", "capability": "text"}}))
        _status, body = gate.get("/channels")
        row = body["channels"][0]
        self.assertFalse(row["circuit_open"])
        self.assertEqual(row["circuit_failures"], 0)
        self.assertIsNone(row["last_outcome"])
        self.assertIsNone(row["last_status"])
        status, _headers, _body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 502)
        _status, body = gate.get("/channels")
        row = body["channels"][0]
        self.assertFalse(row["circuit_open"])   # one failure does not open it yet
        self.assertEqual(row["circuit_failures"], 1)
        self.assertEqual(row["last_outcome"], "upstream_error")
        self.assertEqual(row["last_status"], 502)

    def test_the_channel_ledger_books_watt_hours(self):
        gate = self.start(CHANNELS_JSON=json.dumps({
            "text": {"base": self.upstream.url, "capability": "text",
                     "draw_w": 10.0}}))
        status, _headers, _body = gate.post({"model": "x", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        row = body["channels"][0]["energy"]
        self.assertEqual(row["requests"], 1)
        self.assertGreater(row["seconds"], 0.0)
        self.assertAlmostEqual(row["wh"], 10.0 * row["seconds"] / 3600, places=9)

    def test_channels_lists_image_channel_models(self):
        gate = self.start(CHANNELS_JSON=json.dumps({
            "text": {"base": self.upstream.url, "capability": "text", "draw_w": 10.0},
            "pixelart": {"base": self.upstream.url, "capability": "image",
                         "models": ["pixelart", "pixelart-sdxl"], "draw_w": 50.0,
                         "max_inflight": 1},
        }))
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        by_name = {row["name"]: row for row in body["channels"]}
        self.assertEqual(by_name["pixelart"]["capability"], "image")
        self.assertEqual(by_name["pixelart"]["models"], ["pixelart", "pixelart-sdxl"])


class ChannelLedgerTest(unittest.TestCase):
    """P x t, in-process: the ledger is arithmetic, not a model."""

    def setUp(self):
        import server
        self.server = server

    def test_watt_hours_are_power_times_time(self):
        ledger = self.server.ChannelLedger()
        ledger.charge("text", 10.0, 36.0)   # 10 W for 36 s = 0.1 Wh
        ledger.charge("text", 10.0, 18.0)   # = 0.05 Wh
        row = ledger.snapshot()["text"]
        self.assertAlmostEqual(row["wh"], 0.15, places=4)
        self.assertEqual(row["requests"], 2)
        self.assertAlmostEqual(row["seconds"], 54.0)

    def test_unknown_draw_still_counts_time_and_requests(self):
        ledger = self.server.ChannelLedger()
        ledger.charge("npu", 0.0, 10.0)
        row = ledger.snapshot()["npu"]
        self.assertEqual(row["wh"], 0.0)
        self.assertEqual(row["requests"], 1)
        self.assertEqual(row["seconds"], 10.0)

    def test_a_zero_length_request_books_nothing(self):
        ledger = self.server.ChannelLedger()
        ledger.charge("text", 10.0, 0.0)
        self.assertEqual(ledger.snapshot(), {})


class CircuitTest(unittest.TestCase):
    """The state machine in-process: no HTTP, no sleeps longer than a tick."""

    def setUp(self):
        import server
        self.server = server

    def test_loading_keeps_prior_failures_and_releases_half_open_probe(self):
        circuits = self.server.Circuits(failures=2, cooldown_s=0.05)
        circuits.record("x", ok=False, attempt=1)
        circuits.record_loading("x", attempt=2)
        self.assertEqual(circuits.snapshot()["x"]["failures"], 1)
        circuits.record("x", ok=False, attempt=3)
        time.sleep(0.06)
        self.assertEqual(circuits.blocked("x", attempt=4), 0)
        circuits.record_loading("x", attempt=4)
        self.assertEqual(circuits.blocked("x", attempt=5), 0)
        circuits.record("x", ok=True, attempt=5)
        self.assertFalse(circuits.snapshot()["x"]["open"])

    def test_failures_open_one_probe_and_success_closes(self):
        circuits = self.server.Circuits(failures=2, cooldown_s=0.05)
        self.assertEqual(circuits.blocked("text"), 0)
        circuits.record("text", ok=False)
        self.assertEqual(circuits.blocked("text"), 0)   # one failure is not open
        circuits.record("text", ok=False)
        self.assertGreater(circuits.blocked("text"), 0)  # open: refuse
        time.sleep(0.06)
        self.assertEqual(circuits.blocked("text"), 0)   # half-open: one probe
        self.assertGreater(circuits.blocked("text"), 0)  # probe in flight: refuse
        circuits.record("text", ok=True)
        self.assertEqual(circuits.blocked("text"), 0)   # closed again

    def test_a_failed_probe_reopens_the_channel(self):
        circuits = self.server.Circuits(failures=1, cooldown_s=0.05)
        circuits.record("x", ok=False)
        time.sleep(0.06)
        self.assertEqual(circuits.blocked("x"), 0)
        circuits.record("x", ok=False)
        self.assertGreater(circuits.blocked("x"), 0)

    def test_an_older_request_cannot_complete_or_cancel_the_half_open_probe(self):
        circuits = self.server.Circuits(failures=1, cooldown_s=0.05)
        circuits.record("x", ok=False, attempt=1)
        time.sleep(0.06)
        self.assertEqual(circuits.blocked("x", attempt=3), 0)
        circuits.record("x", ok=True, attempt=2)
        circuits.cancel_probe("x", attempt=2)
        self.assertGreater(circuits.blocked("x", attempt=4), 0)
        circuits.cancel_probe("x", attempt=3)
        self.assertEqual(circuits.blocked("x", attempt=4), 0)
        circuits.record("x", ok=True, attempt=4)
        self.assertFalse(circuits.snapshot()["x"]["open"])


class EnergyMeterTest(unittest.TestCase):
    """The ledger's arithmetic, in-process: charge, reset, disabled."""

    def setUp(self):
        import server
        self.server = server

    def test_charge_and_midnight_rollover(self):
        m = self.server.EnergyMeter()
        m.charge(1.5)
        snap = m.snapshot(10)
        self.assertEqual(snap["used_wh"], 1.5)
        self.assertEqual(snap["remaining_wh"], 8.5)
        m._day = "1970-01-01"        # simulate the day turning over
        self.assertEqual(m.snapshot(10)["used_wh"], 0.0)

    def test_disabled_or_negative_never_fakes_a_ledger(self):
        m = self.server.EnergyMeter()
        self.assertIsNone(m.snapshot(0))
        m.charge(-3)                 # a charge cannot refund
        self.assertEqual(m.snapshot(10)["used_wh"], 0.0)

    def test_admission_uses_unrounded_energy(self):
        meter = self.server.EnergyMeter()
        meter.charge(0.99999)
        self.assertEqual(meter.snapshot(1)["remaining_wh"], 0)
        self.assertFalse(meter.exhausted(1))
        self.assertTrue(meter.exhausted(0.99999))

    def test_seconds_to_midnight_stays_in_a_day(self):
        v = self.server.seconds_to_midnight()
        self.assertTrue(60 <= v <= 25 * 3600, "got %d" % v)




def tagged_upstream(tag, hold=None, count_tokens=None, count_delay=0.0):
    """An upstream stub that records which channel answered."""
    delays = [count_delay] if count_delay else []

    class Up(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, *args):
            pass

        def _record(self, body):
            STATE["requests"].append({"from": tag, "path": self.path, "body": body})
            blob = json.dumps({"choices": [
                {"message": {"role": "assistant", "content": "pong"}}]}).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(blob)))
            self.end_headers()
            self.wfile.write(blob)

        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0") or 0)
            body = self.rfile.read(length).decode("utf-8")
            STATE["requests"].append({"from": tag, "path": self.path, "body": body})
            if self.path.endswith("/input_tokens"):
                if delays:
                    time.sleep(delays.pop(0))
                blob = json.dumps({"input_tokens": count_tokens}).encode("utf-8")
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(blob)))
                self.end_headers()
                self.wfile.write(blob)
                return
            if hold:
                entered, released = hold
                entered.set()
                released.wait(7)
            if '"stream": true' in body:
                return serve_sse(self)
            blob = json.dumps({"choices": [
                {"message": {"role": "assistant", "content": "pong"}}]}).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(blob)))
            self.end_headers()
            self.wfile.write(blob)

        def do_GET(self):
            if self.path.split("?", 1)[0] != "/healthz":
                self._record("")

    return Up


CHANNEL_ENV = {
    "MODEL_VISION": "vision:qwen-vl",
    "MODEL_VOICE": "voice:chain",
}


class ModelPoolTest(unittest.TestCase):
    def test_an_alias_answers_with_its_first_free_worker(self):
        """An alias is an ordered list: the first free worker answers."""
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        strong = Stub(tagged_upstream("strong", count_tokens=100))
        weak = Stub(tagged_upstream("weak", count_tokens=100))
        for stub in (plant, strong, weak):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": "http://127.0.0.1:1/v1", "capability": "text",
                     "draw_w": 35, "max_inflight": 1, "models": ["primary"]},
            "strong": {"base": strong.url + "/v1", "capability": "text",
                       "draw_w": 35, "max_inflight": 1, "models": ["big"]},
            "weak": {"base": weak.url + "/v1", "capability": "text",
                     "draw_w": 5, "max_inflight": 1, "models": ["small"]},
        }
        gate = Gate(plant.url, strong.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:primary",
            "MODEL_POOLS_JSON": json.dumps({"aliases": {"fleet": [
                {"model": "strong:big"}, {"model": "weak:small"}]}}),
        })
        self.addCleanup(gate.close)
        prompt = {"model": "fleet", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, _ = gate.post(prompt)
        self.assertEqual(code, 200)
        self.assertEqual(headers["X-Fluxibri-Channel"], "strong")
        self.assertEqual([entry["from"] for entry in STATE["requests"]], ["strong"])

    def test_an_alias_falls_back_to_the_next_worker_when_the_first_is_busy(self):
        """The strong worker is taken: the next one in the list answers."""
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        taken, released = threading.Event(), threading.Event()
        strong = Stub(tagged_upstream("strong", hold=(taken, released), count_tokens=100))
        weak = Stub(tagged_upstream("weak", count_tokens=100))
        for stub in (plant, strong, weak):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": "http://127.0.0.1:1/v1", "capability": "text",
                     "draw_w": 35, "max_inflight": 1, "models": ["primary"]},
            "strong": {"base": strong.url + "/v1", "capability": "text",
                       "draw_w": 35, "max_inflight": 1, "models": ["big"]},
            "weak": {"base": weak.url + "/v1", "capability": "text",
                     "draw_w": 5, "max_inflight": 1, "models": ["small"]},
        }
        gate = Gate(plant.url, strong.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:primary",
            "MODEL_POOLS_JSON": json.dumps({"aliases": {"fleet": [
                {"model": "strong:big"}, {"model": "weak:small"}]}}),
        })
        self.addCleanup(gate.close)
        prompt = {"model": "fleet", "messages": [{"role": "user", "content": "ping"}]}

        def take_slot():
            gate.post(prompt)

        holder = threading.Thread(target=take_slot)
        holder.start()
        try:
            self.assertTrue(taken.wait(4))
            code, headers, _ = gate.post(prompt)
            self.assertEqual(code, 200)
            self.assertEqual(headers["X-Fluxibri-Channel"], "weak")
        finally:
            released.set()
            holder.join(10)

    def test_a_worker_serves_the_room_its_window_has_when_no_other_worker_fits(self):
        """The policy budget is a ceiling: a small window gets a smaller grant.

        A worker with an 800 token window cannot hand out the policy's 1024
        answer tokens on top of a 600 token prompt. Refusing the request
        would be wrong: the worker can answer 200 tokens, so it does.
        """
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        worker = Stub(tagged_upstream("worker", count_tokens=600))
        for stub in (plant, worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1, "models": ["only-model"],
                     "context_window": 800, "context_counter": "chat"},
        }
        gate = Gate(plant.url, worker.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:only-model",
        })
        self.addCleanup(gate.close)
        prompt = {"model": "text:only-model", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, _ = gate.post(prompt)
        self.assertEqual(code, 200)
        # The client is told what it really got, not the policy number.
        self.assertEqual(headers["X-Power-Tokens"], "200")
        forwarded = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(forwarded["max_tokens"], 200)
        self.assertEqual([(entry["from"], entry["path"]) for entry in STATE["requests"]], [
            # The worker counts the prompt twice: once for the full grant,
            # once for the smaller one the window can hold.
            ("worker", "/v1/chat/completions/input_tokens"),
            ("worker", "/v1/chat/completions/input_tokens"),
            ("worker", "/v1/chat/completions"),
        ])

    def test_on_demand_context_count_timeout_reports_model_loading_and_recovers(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        worker = Stub(tagged_upstream("warm", count_tokens=100, count_delay=0.25))
        for stub in (plant, worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1, "models": ["only-model"],
                     "context_window": 800, "context_counter": "chat",
                     "on_demand": True},
        }
        gate = Gate(plant.url, worker.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:only-model",
            "POWERGATE_CONTEXT_COUNT_TIMEOUT_S": "0.1",
        })
        self.addCleanup(gate.close)
        prompt = {"model": "text:only-model", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, reply = gate.post(prompt)
        self.assertEqual(code, 503)
        self.assertEqual(reply["error"]["type"], "model_loading")
        self.assertEqual(reply["error"]["code"], "model_loading")
        self.assertTrue(reply["error"]["loading"])
        self.assertEqual(reply["error"]["retry_after_s"], 5)
        self.assertEqual(reply["error"]["channel"], "text")
        self.assertEqual(headers["Retry-After"], "5")
        self.assertEqual(headers["X-Fluxibri-Error-Type"], "model_loading")
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "model_loading")
        self.assertEqual(headers["X-Fluxibri-Channel"], "text")
        self.assertNotIn("/v1/chat/completions",
                         [entry["path"] for entry in STATE["requests"]
                          if not entry["path"].endswith("/input_tokens")])
        _, state = gate.get("/channels")
        channel_state = state["channels"][0]
        self.assertFalse(channel_state["circuit_open"])
        self.assertEqual(channel_state["circuit_failures"], 0)
        self.assertEqual(channel_state["last_outcome"], "model_loading")
        self.assertEqual(channel_state["last_status"], 503)
        time.sleep(0.3)
        code, headers, _ = gate.post(prompt)
        self.assertEqual((code, headers["X-Fluxibri-Channel"]), (200, "text"))
        self.assertEqual([entry["path"] for entry in STATE["requests"] if entry["path"].endswith("input_tokens")],
                         ["/v1/chat/completions/input_tokens",
                          "/v1/chat/completions/input_tokens",
                          "/v1/chat/completions/input_tokens"])
        self.assertEqual([entry["path"] for entry in STATE["requests"] if entry["path"] == "/v1/chat/completions"],
                         ["/v1/chat/completions"])

    def test_resident_context_count_timeout_stays_context_unavailable(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        worker = Stub(tagged_upstream("resident", count_tokens=100, count_delay=0.25))
        for stub in (plant, worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1, "models": ["only-model"],
                     "context_window": 800, "context_counter": "chat"},
        }
        gate = Gate(plant.url, worker.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:only-model",
            "POWERGATE_CONTEXT_COUNT_TIMEOUT_S": "0.1",
        })
        self.addCleanup(gate.close)
        prompt = {"model": "text:only-model", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, reply = gate.post(prompt)
        self.assertEqual(code, 503)
        self.assertEqual(reply["error"]["type"], "context_unavailable")
        self.assertEqual(reply["error"]["code"], "context_unavailable")
        self.assertEqual(reply["error"]["channel"], "text")
        self.assertEqual(headers["Retry-After"], "5")
        self.assertEqual(headers["X-Fluxibri-Error-Type"], "context_unavailable")
        self.assertEqual(headers["X-Fluxibri-Error-Code"], "context_unavailable")

    def test_a_prompt_that_leaves_no_room_is_still_refused(self):
        """The gate fails closed when the prompt alone fills the window."""
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        worker = Stub(tagged_upstream("worker", count_tokens=800))
        for stub in (plant, worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1, "models": ["only-model"],
                     "context_window": 800, "context_counter": "chat"},
        }
        gate = Gate(plant.url, worker.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:only-model",
        })
        self.addCleanup(gate.close)
        prompt = {"model": "text:only-model", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, reply = gate.post(prompt)
        self.assertEqual(code, 413)
        self.assertEqual(reply["error"]["type"], "context_window")
        self.assertEqual(reply["error"]["answer_tokens"], 0)
        # No generation was started on a worker that cannot hold the prompt.
        self.assertNotIn("/v1/chat/completions", [entry["path"] for entry in STATE["requests"]])

    def test_context_overflow_recounts_on_an_eligible_peer_before_generating(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        narrow = Stub(tagged_upstream("narrow", count_tokens=600))
        wide = Stub(tagged_upstream("wide", count_tokens=610))
        for stub in (plant, narrow, wide):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": narrow.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1,
                     "context_window": 768, "context_counter": "responses"},
            "edge": {"base": wide.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["peer"],
                     "context_window": 1024, "context_counter": "chat"},
        }
        gate = Gate(plant.url, narrow.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:tiny",
            "MODEL_POOLS_JSON": '{"small":[{"model":"edge:peer","tools":[]}]}',
        })
        self.addCleanup(gate.close)
        prompt = {"model": "fluxibri-small", "messages": [{"role": "user", "content": "ping"}]}
        code, headers, _ = gate.post(prompt)
        self.assertEqual((code, headers["X-Fluxibri-Channel"]), (200, "edge"))
        self.assertEqual([(entry["from"], entry["path"]) for entry in STATE["requests"]], [
            ("narrow", "/v1/responses/input_tokens"),
            ("wide", "/v1/chat/completions/input_tokens"),
            ("wide", "/v1/chat/completions"),
        ])

    def test_context_is_checked_on_the_reserved_worker_after_pool_selection(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        entered, released = threading.Event(), threading.Event()
        plant = Stub(Plant)
        primary = Stub(tagged_upstream("primary", hold=(entered, released), count_tokens=550))
        peer = Stub(tagged_upstream("peer", count_tokens=600))
        for stub in (plant, primary, peer):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": primary.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1,
                     "context_window": 1024, "context_counter": "responses"},
            "edge": {"base": peer.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["peer"],
                     "context_window": 768, "context_counter": "chat"},
        }
        gate = Gate(plant.url, primary.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:tiny",
            "MODEL_POOLS_JSON": '{"small":[{"model":"edge:peer","tools":[]}]}',
        })
        self.addCleanup(gate.close)
        prompt = {"model": "fluxibri-small", "messages": [{"role": "user", "content": "ping"}]}
        outcome = []
        request = threading.Thread(target=lambda: outcome.append(gate.post(prompt)))
        request.start()
        try:
            self.assertTrue(entered.wait(4))
            code, headers, reply = gate.post(prompt)
            self.assertEqual((code, headers["X-Fluxibri-Channel"]), (413, "edge"))
            self.assertEqual(reply["error"], {
                "type": "context_window",
                "message": "The prompt and answer allowance exceed the worker's context window.",
                "input_tokens": 600, "answer_tokens": 256, "context_window": 768,
            })
            self.assertEqual([(entry["from"], entry["path"]) for entry in STATE["requests"]], [
                ("primary", "/v1/responses/input_tokens"),
                ("primary", "/v1/chat/completions"),
                ("peer", "/v1/chat/completions/input_tokens"),
            ])
            code, headers, _ = gate.post({**prompt, "max_tokens": 168})
            self.assertEqual((code, headers["X-Fluxibri-Channel"]), (200, "edge"))
            self.assertEqual(json.loads(STATE["requests"][-1]["body"])["max_tokens"], 168)
        finally:
            released.set()
            request.join(10)
        self.assertEqual(outcome[0][0], 200)

    def test_context_overflow_across_equal_window_peers_fits_completion_instead_of_413(self):
        """When every pool peer shares the same window and none can hold the full grant,
        Powergate fits max_tokens to the remaining room instead of failing with 413."""
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        primary = Stub(tagged_upstream("primary", count_tokens=7500))
        peer = Stub(tagged_upstream("peer", count_tokens=7400))
        for stub in (plant, primary, peer):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": primary.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["big-a"],
                     "context_window": 8192, "context_counter": "chat"},
            "peer": {"base": peer.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["big-b"],
                     "context_window": 8192, "context_counter": "chat"},
        }
        gate = Gate(plant.url, primary.url, {
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_LARGE": "text:big-a",
            "MODEL_POOLS_JSON": '{"large":[{"model":"peer:big-b","tools":[]}]}',
        })
        self.addCleanup(gate.close)
        prompt = {"model": "agent", "messages": [{"role": "user", "content": "long synthesis"}],
                  "max_tokens": 8192}
        code, headers, _ = gate.post(prompt)
        self.assertEqual(code, 200)
        self.assertEqual(headers["X-Fluxibri-Channel"], "text")
        self.assertEqual(headers["X-Power-Tokens"], "692")
        forwarded = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(forwarded["max_tokens"], 692)
        self.assertEqual([(entry["from"], entry["path"]) for entry in STATE["requests"]], [
            ("primary", "/v1/chat/completions/input_tokens"),
            ("peer", "/v1/chat/completions/input_tokens"),
            ("primary", "/v1/chat/completions/input_tokens"),
            ("primary", "/v1/chat/completions"),
        ])

    def test_context_overflow_jumps_straight_to_strictly_wider_peer(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        first = Stub(tagged_upstream("first", count_tokens=7500))
        same = Stub(tagged_upstream("same", count_tokens=7500))
        wide = Stub(tagged_upstream("wide", count_tokens=7500))
        for stub in (plant, first, same, wide):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": first.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["m-a"],
                     "context_window": 8192, "context_counter": "chat"},
            "b": {"base": same.url + "/v1", "capability": "text",
                  "draw_w": 15, "max_inflight": 1, "models": ["m-b"],
                  "context_window": 8192, "context_counter": "chat"},
            "c": {"base": wide.url + "/v1", "capability": "text",
                  "draw_w": 15, "max_inflight": 1, "models": ["m-c"],
                  "context_window": 16384, "context_counter": "chat"},
        }
        gate = Gate(plant.url, first.url, {
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_LARGE": "text:m-a",
            "MODEL_POOLS_JSON": '{"large":[{"model":"b:m-b","tools":[]},{"model":"c:m-c","tools":[]}]}',
        })
        self.addCleanup(gate.close)
        prompt = {"model": "agent", "messages": [{"role": "user", "content": "wide check"}],
                  "max_tokens": 8192}
        code, headers, _ = gate.post(prompt)
        self.assertEqual((code, headers["X-Fluxibri-Channel"]), (200, "c"))
        self.assertNotIn("same", [entry["from"] for entry in STATE["requests"]])

    def test_context_overflow_when_equal_window_peer_is_busy_fits_on_free_worker(self):
        """If an equal-window peer is busy (e.g. shared MLX host_group running vision),
        Powergate must fit max_tokens on the free counted worker instead of returning 413."""
        STATE.update(snapshot={"pv_w": 10000, "load_w": 100, "battery_soc": 80},
                     status=200, requests=[])
        entered, released = threading.Event(), threading.Event()
        plant = Stub(Plant)
        busy_peer = Stub(tagged_upstream("busy_peer", hold=(entered, released), count_tokens=100))
        free_worker = Stub(tagged_upstream("free_worker", count_tokens=1258))
        for stub in (plant, busy_peer, free_worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": busy_peer.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["big-a"],
                     "context_window": 8192, "context_counter": "chat"},
            "peer": {"base": free_worker.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["big-b"],
                     "context_window": 8192, "context_counter": "chat"},
        }
        gate = Gate(plant.url, busy_peer.url, {
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_LARGE": "text:big-a",
            "MODEL_POOLS_JSON": '{"large":[{"model":"peer:big-b","tools":[]}]}',
            "POLICY_JSON": json.dumps({**POLICY, "large_max_tokens": 8192, "batch_max_tokens": 8192}),
        })
        self.addCleanup(gate.close)
        hold_req = {"model": "text:big-a", "messages": [{"role": "user", "content": "hold"}], "max_tokens": 64}
        holder = []
        t = threading.Thread(target=lambda: holder.append(gate.post(hold_req)))
        t.start()
        try:
            self.assertTrue(entered.wait(4))
            prompt = {"model": "agent", "messages": [{"role": "user", "content": "outline"}],
                      "max_tokens": 8192}
            code, headers, _ = gate.post(prompt)
            self.assertEqual(code, 200)
            self.assertEqual(headers["X-Fluxibri-Channel"], "peer")
            forwarded = json.loads(STATE["requests"][-1]["body"])
            self.assertEqual(forwarded["max_tokens"], 6934)
        finally:
            released.set()
            t.join(10)
        self.assertEqual(holder[0][0], 200)

    def test_restricted_on_demand_worker_receives_only_admitted_plain_chat(self):
        now = time.time()
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 30, "ts": now - 60},
                     status=200, requests=[])
        plant = Stub(Plant)
        primary = Stub(tagged_upstream("primary"))
        cold = Stub(tagged_upstream("cold"))
        for stub in (plant, primary, cold):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": primary.url + "/v1", "capability": "text", "draw_w": 20},
            "cold": {"base": cold.url + "/v1", "capability": "text", "draw_w": 15,
                     "models": ["tiny"], "on_demand": True, "text_only": True},
        }
        gate = Gate(plant.url, primary.url, {"CHANNELS_JSON": json.dumps(channels)})
        self.addCleanup(gate.close)
        plain = {"model": "cold:tiny", "messages": [{"role": "user", "content": "ping"}]}
        self.assertEqual(gate.get("/channels")[0], 200)
        status, _, error = gate.request("/v1/completions", plain)
        self.assertEqual((status, error["error"]["type"], error["error"]["code"]),
                         (404, "unsupported_endpoint", "unsupported_endpoint"))
        status, _, error = gate.post(dict(plain, tools=[]))
        self.assertEqual((status, error["error"]["type"]), (400, "unsupported_capability"))
        self.assertEqual(STATE["requests"], [])
        self.assertEqual(gate.post(plain)[0], 503)
        self.assertEqual(STATE["requests"], [])
        STATE["snapshot"].update(ts=now, pv_w=0)
        time.sleep(0.35)  # let the gate's fixture cache refresh
        self.assertEqual(gate.post(plain)[0], 503)
        self.assertEqual(STATE["requests"], [])
        STATE["snapshot"].update(ts=time.time(), pv_w=1500)
        time.sleep(0.35)
        status, headers, _ = gate.post(plain)
        self.assertEqual((status, headers["X-Fluxibri-Channel"]), (200, "cold"))
        self.assertEqual([row["from"] for row in STATE["requests"]], ["cold"])

    def test_expired_voice_lease_releases_reserved_watts(self):
        import config
        import server
        from routing import Route

        settings = config.load({"POWERGATE_MODE": "off", "CHANNELS_JSON": json.dumps({
            "text": {"base": "http://worker/v1", "capability": "text", "draw_w": 300},
        })})
        load = server.Reservations()
        route = Route(capability="text", requested="", channel=settings.channels["text"])
        circuits = server.Circuits()
        policy = replace(settings.policy, voice_draw_w=150)
        with mock.patch("reservations.time.monotonic", return_value=100) as clock:
            grant, blocked = load.start_voice("voice", 10, policy, 400)
            self.assertIsNone(blocked)
            clock.return_value = 109
            self.assertEqual(load.acquire([route], settings, circuits, 400), (None, ("power", 5)))
            clock.return_value = 110
            self.assertEqual(load.renew_voice(grant.id, 10, policy, 400), (None, "expired"))
            self.assertEqual(load.acquire([route], settings, circuits, 400), (route, None))
        load.release(route.channel)

    def test_shared_slots_reserve_board_power_once_and_count_other_workers(self):
        import config
        import server
        from routing import Route

        settings = config.load({"POWERGATE_MODE": "off", "MODEL_VISION": "vision:vl",
                                "CHANNELS_JSON": json.dumps({
            "text": {"base": "http://main/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 2},
            "vision": {"base": "http://main/v1", "capability": "vision", "draw_w": 20},
            "edge": {"base": "http://edge/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1},
        })})
        load = server.Reservations()
        circuits = server.Circuits()
        main, vision, edge = [Route(capability=settings.channels[name].capability,
                                   requested="", channel=settings.channels[name])
                              for name in ("text", "vision", "edge")]
        self.assertEqual(load.acquire([main], settings, circuits, 30), (main, None))
        self.assertEqual(load.acquire([vision], settings, circuits, 30), (vision, None))
        self.assertEqual(load.acquire([main], settings, circuits, 30), (None, ("busy", 5)))
        self.assertEqual(load.acquire([edge], settings, circuits, 30), (None, ("power", 5)))
        load.release(main.channel)
        load.release(vision.channel)
        self.assertEqual(load.acquire([edge], settings, circuits, 30), (edge, None))
        load.release(edge.channel)
        self.assertEqual(load.snapshot(), ({}, False))

    def test_saturated_primary_sends_only_qualified_tool_calls_to_the_peer(self):
        STATE["snapshot"] = {"pv_w": 1500, "load_w": 100, "battery_soc": 50}
        STATE["status"] = 200
        STATE["requests"] = []
        entered, released = threading.Event(), threading.Event()
        plant = Stub(Plant)
        primary = Stub(tagged_upstream("primary", hold=(entered, released)))
        peer = Stub(tagged_upstream("peer"))
        for stub in (plant, primary, peer):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": primary.url + "/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1},
            "edge": {"base": peer.url + "/v1", "capability": "text",
                     "draw_w": 15, "max_inflight": 1, "models": ["peer"]},
        }
        gate = Gate(plant.url, primary.url, {
            "CHANNELS_JSON": json.dumps(channels), "MODEL_SMALL": "text:tiny",
            "MODEL_POOLS_JSON": '{"small":[{"model":"edge:peer","tools":["current_time"]}]}',
        })
        self.addCleanup(gate.close)
        simple = {"model": "fluxibri-small", "messages": [{"role": "user", "content": "ping"}]}
        current_time = {"type": "function", "function": {"name": "current_time"}}
        outcome = []
        request = threading.Thread(target=lambda: outcome.append(gate.post(simple)))
        request.start()
        try:
            self.assertTrue(entered.wait(4))
            code, headers, _reply = gate.post(dict(
                simple, tools=[current_time], tool_choice=current_time),
                {"X-Job-Class": "background", "X-Required-Tier": "small"})
            self.assertEqual(code, 200)
            self.assertEqual(headers["X-Fluxibri-Channel"], "edge")
            self.assertEqual(headers["X-Power-Model"], "edge:peer")
            self.assertEqual([entry["from"] for entry in STATE["requests"]],
                             ["primary", "peer"])
            other_tool = {"type": "function", "function": {"name": "other"}}
            for ineligible in (simple, dict(simple, tools=[current_time]),
                               dict(simple, tools=[current_time, other_tool],
                                    tool_choice=current_time),
                               dict(simple, model="text:tiny", tools=[current_time],
                                    tool_choice=current_time)):
                code, headers, reply = gate.post(ineligible)
                self.assertEqual(code, 429)
                self.assertEqual(headers["Retry-After"], "5")
                self.assertEqual(reply["error"]["type"], "capacity")
            self.assertEqual(len(STATE["requests"]), 2)
        finally:
            released.set()
            request.join(10)
        self.assertEqual(outcome[0][0], 200)
        self.assertEqual(gate.post(simple)[0], 200)


class ChannelTest(unittest.TestCase):
    """The N-channel gate: routing by model, vision by content, voice sessions."""

    def setUp(self):
        STATE["snapshot"] = {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0}
        STATE["status"] = 200
        STATE["requests"] = []
        self.plant = Stub(Plant)
        self.text = Stub(tagged_upstream("text"))
        self.vision = Stub(tagged_upstream("vision"))
        self.voice = Stub(tagged_upstream("voice"))
        self.addCleanup(self.plant.close)
        self.addCleanup(self.text.close)
        self.addCleanup(self.vision.close)
        self.addCleanup(self.voice.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        self.gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(self.gate.close)

    def test_voice_preview_and_renew_both_refuse_invalid_battery_report(self):
        status, _headers, grant = self.gate.request("/v1/session", {"capability": "voice"})
        self.assertEqual(status, 200)
        self.assertEqual(grant["tts_tier"], "standard")
        STATE["snapshot"] = {"pv_w": 1000, "load_w": 100, "battery_soc": float("nan")}
        time.sleep(0.35)
        snapshot = self.gate.get("/power")[1]
        self.assertFalse(snapshot["decision"]["allowed"])
        self.assertFalse(snapshot["voice"]["allowed"])
        self.assertEqual(snapshot["voice"]["seconds"], 0)
        status, _headers, result = self.gate.request(
            "/v1/session/renew", {"grant_id": grant["grant_id"]})
        self.assertEqual(status, 410)
        self.assertFalse(result["power"]["allowed"])
        self.assertEqual(result["power"]["seconds"], 0)

    def test_text_still_routes_to_the_text_channel(self):
        status, _headers, _body = self.gate.post({
            "model": "anything", "max_tokens": 10,
            "messages": [{"role": "user", "content": "hi"}],
        })
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["text"])

    def test_image_render_respects_the_voice_lease_and_fresh_surplus(self):
        path = "/v1/images/generations"
        self.assertEqual(self.gate.request(path, {"prompt": "a backdrop"})[0], 503)
        started = threading.Event()
        finish = threading.Event()

        class ImageRender(tagged_upstream("image")):
            def do_POST(self):
                started.set()
                finish.wait(timeout=5)
                super().do_POST()

        image = Stub(ImageRender)
        self.addCleanup(image.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
            "image": {"base": image.url + "/v1", "capability": "image", "models": ["image-a"],
                      "draw_w": 55, "max_inflight": 1},
        }
        gate = Gate(self.plant.url, self.text.url, dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels),
                                                        ENERGY_TTL="0"))
        self.addCleanup(gate.close)
        status, _, grant = gate.request("/v1/session", {})
        self.assertEqual(status, 200)
        self.assertEqual(gate.request(path, {"prompt": "a backdrop"})[0], 429)
        gate.request("/v1/session/end", {"grant_id": grant["grant_id"]})
        results = []
        renderer = threading.Thread(target=lambda: results.append(gate.request(path, {"prompt": "a backdrop"})))
        renderer.start()
        try:
            self.assertTrue(started.wait(timeout=3))
            self.assertEqual(gate.get("/power")[1]["voice"]["image_busy"], True)
            self.assertEqual(gate.request("/v1/session", {})[0], 503)
            self.assertEqual(gate.post({"model": "anything", "messages": [{"role": "user", "content": "hi"}]})[0], 429)
        finally:
            finish.set()
            renderer.join(timeout=5)
        status, headers, _ = results[0]
        self.assertEqual(status, 200)
        self.assertEqual(headers["X-Fluxibri-Channel"], "image")
        self.assertEqual(gate.post({"model": "image-a", "messages": [{"role": "user", "content": "hi"}]})[0], 400)
        STATE["snapshot"]["pv_w"] = 0
        self.assertEqual(gate.request(path, {"prompt": "a backdrop"})[0], 503)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["image"])

    def test_power_and_proxy_agree_when_draw_is_unknown(self):
        policy = dict(POLICY)
        policy["background_energy_budget_wh"] = 40
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels),
                   POLICY_JSON=json.dumps(policy))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        _status, body = gate.get("/power?class=background")
        self.assertFalse(body["decision"]["allowed"])
        self.assertIn("draw_w", body["decision"]["reason"])

    def test_background_energy_budget_stops_when_spent(self):
        policy = dict(POLICY)
        policy["background_energy_budget_wh"] = 0.0001
        STATE["snapshot"]["pv_w"] = 5000
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text",
                     "draw_w": 3600.0},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels),
                   POLICY_JSON=json.dumps(policy))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        body = {"model": "anything", "max_tokens": 10,
                "messages": [{"role": "user", "content": "hi"}]}
        status, headers, _ = gate.post(body, {"X-Job-Class": "background"})
        self.assertEqual(status, 200)
        self.assertIn("X-Power-Wh-Remaining", headers)
        status, _headers, raw = gate.post(body, {"X-Job-Class": "background"})
        self.assertEqual(status, 503)
        self.assertIn("energy budget", raw["error"]["message"])
        # interactive traffic is gated by power, not by this budget
        status, _headers, _ = gate.post(body)
        self.assertEqual(status, 200)
        power = gate.get("/power?class=background")[1]
        self.assertLessEqual(power["energy"]["remaining_wh"], 0)
        # /power agrees with the proxy: spent means refused, with a
        # Retry-After that reaches the next midnight.
        self.assertFalse(power["decision"]["allowed"])
        self.assertIn("budget spent", power["decision"]["reason"])
        self.assertGreaterEqual(power["decision"]["retry_after_s"], 60)

    def test_background_without_known_draw_refuses_instead_of_guessing(self):
        policy = dict(POLICY)
        policy["background_energy_budget_wh"] = 20
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels),
                   POLICY_JSON=json.dumps(policy))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, _headers, raw = gate.post(
            {"model": "anything", "max_tokens": 10,
             "messages": [{"role": "user", "content": "hi"}]},
            {"X-Job-Class": "background"})
        self.assertEqual(status, 503)
        self.assertIn("draw_w", raw["error"]["message"])

    def test_an_explicit_model_keeps_its_channel_and_name(self):
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["bonsai-4b"]},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, headers, _body = gate.post({"model": "bonsai-4b", "max_tokens": 10,
                                            "messages": [{"role": "user",
                                                           "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["worker"])
        self.assertEqual(json.loads(STATE["requests"][0]["body"])["model"], "bonsai-4b")
        self.assertEqual(headers.get("X-Power-Model"), "bonsai-4b")

    def test_naming_cannot_buy_a_dearer_model_than_the_verdict_pays_for(self):
        # Personas found this: a 15 W verdict must not run a 40 W channel
        # just because the request spelled the expensive name.
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text",
                     "draw_w": 15.4},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["big-pack"], "draw_w": 40.0},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        STATE["snapshot"] = {"pv_w": 300.0, "load_w": 100.0, "battery_soc": 50.0}
        status, headers, _body = gate.post({"model": "big-pack", "max_tokens": 8,
                                            "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["text"])
        self.assertNotEqual(headers.get("X-Power-Model"), "big-pack")

    def test_naming_a_cheaper_model_than_the_verdict_is_kept(self):
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text",
                     "draw_w": 15.4},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["bonsai-4b"], "draw_w": 5.0},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, headers, _body = gate.post({"model": "bonsai-4b", "max_tokens": 8,
                                            "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["worker"])
        self.assertEqual(headers.get("X-Power-Model"), "bonsai-4b")

    def test_a_named_model_on_a_second_vision_channel_keeps_its_name(self):
        npu = Stub(tagged_upstream("npu"))
        self.addCleanup(npu.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "npu": {"base": npu.url + "/v1", "capability": "vision",
                    "models": ["ax-vision"]},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, _headers, _body = gate.post({
            "model": "ax-vision", "max_tokens": 5, "messages": [{"role": "user", "content": [
                {"type": "text", "text": "what is this?"},
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAAA"}}]}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["npu"])
        body = json.loads(STATE["requests"][0]["body"])
        self.assertEqual(body["model"], "ax-vision")

    def test_a_spelled_channel_routes_there_and_bare_name_travels_on(self):
        # Resolve the prefix to its channel and send the bare name upstream.
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text",
                     "draw_w": 15.4},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "models": ["big-pack"], "draw_w": 5.0},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, headers, _body = gate.post({"model": "worker:big-pack",
                                            "max_tokens": 8,
                                            "messages": [{"role": "user",
                                                          "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["worker"])
        sent = json.loads(STATE["requests"][0]["body"])
        self.assertEqual(sent["model"], "big-pack")  # upstream sees its own name
        self.assertEqual(headers.get("X-Power-Model"), "worker:big-pack")

    def test_a_spelled_channel_for_an_unlisted_model_still_routes(self):
        # A channel can serve a model name absent from the table.
        worker = Stub(tagged_upstream("worker"))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": self.text.url + "/v1", "capability": "text"},
            "worker": {"base": worker.url + "/v1", "capability": "text",
                       "draw_w": 5.0},
            "vision": {"base": self.vision.url + "/v1", "capability": "vision"},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        env = dict(CHANNEL_ENV, CHANNELS_JSON=json.dumps(channels))
        gate = Gate(self.plant.url, self.text.url, env)
        self.addCleanup(gate.close)
        status, _headers, _body = gate.post({"model": "worker:new-recipe",
                                             "max_tokens": 8,
                                             "messages": [{"role": "user",
                                                           "content": "hi"}]})
        self.assertEqual(status, 200)
        self.assertEqual([r["from"] for r in STATE["requests"]], ["worker"])

    def test_a_vision_body_routes_to_the_vision_channel(self):
        status, headers, _body = self.gate.post({
            "model": "anything",
            "messages": [{"role": "user", "content": [
                {"type": "text", "text": "was ist das?"},
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAA"}}]}],
        })
        self.assertEqual(status, 200)
        self.assertEqual(headers.get("X-Power-Tier"), "vision")
        vision_calls = [r for r in STATE["requests"] if r["from"] == "vision"]
        self.assertEqual(len(vision_calls), 1)
        sent = json.loads(vision_calls[0]["body"])
        self.assertEqual(sent["model"], "qwen-vl")

    def test_vision_without_surplus_fails_closed(self):
        STATE["snapshot"] = {"pv_w": 200.0, "load_w": 100.0, "battery_soc": 50.0}
        self.gate.wait_until_up()
        time.sleep(0.5)  # ENERGY_TTL 0.3 s, let the gate see the new plant state
        status, headers, body = self.gate.post({
            "model": "anything",
            "messages": [{"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAA"}}]}],
        })
        self.assertEqual(status, 503)
        self.assertIn("vision", body["error"]["message"])
        self.assertEqual(body["error"]["code"], "insufficient_surplus")
        self.assertEqual(headers.get("X-Fluxibri-Error-Code"), "insufficient_surplus")
        self.assertEqual([r for r in STATE["requests"] if r["from"] == "vision"], [])

    def test_the_voice_model_is_a_session_not_a_chat_request(self):
        status, _headers, body = self.gate.post({
            "model": "chain", "messages": [{"role": "user", "content": "hi"}],
        })
        self.assertEqual(status, 400)
        self.assertIn("/v1/session", body["error"]["message"])

    def test_channels_endpoint_lists_the_table(self):
        status, body = self.gate.get("/channels")
        self.assertEqual(status, 200)
        capabilities = sorted(c["capability"] for c in body["channels"])
        self.assertEqual(capabilities, ["text", "vision", "voice"])
        self.assertTrue(all(c["on_demand"] is False for c in body["channels"]))
        self.assertFalse(body["voice_busy"])

    def test_channel_inventory_marks_on_demand_without_contacting_the_worker(self):
        gate = Gate(self.plant.url, self.text.url, {"CHANNELS_JSON": json.dumps({
            "text": {"base": self.text.url + "/v1", "capability": "text",
                     "models": ["candidate"], "on_demand": True},
        })})
        self.addCleanup(gate.close)
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        channel = body["channels"][0]
        self.assertTrue(channel["on_demand"])
        self.assertEqual(channel["inflight"], 0)
        self.assertIn("candidate", channel["models"])
        self.assertEqual(STATE["requests"], [])

    def test_session_grant_lives_renews_and_dies_with_the_plant(self):
        status, _headers, grant = self.gate.request("/v1/session", {"capability": "voice"})
        self.assertEqual(status, 200)
        self.assertTrue(grant["base_url"].startswith(self.voice.url))
        self.assertGreater(grant["seconds_left"], 0)
        grant_id = grant["grant_id"]

        status, body = self.gate.get("/v1/session/" + grant_id)
        self.assertEqual(status, 200)
        self.assertTrue(body["alive"])
        self.assertEqual(body["model"], "chain")

        # one voice slot: a second session must not slip in next to the first
        second, _h, _b = self.gate.request("/v1/session", {"capability": "voice"})
        self.assertEqual(second, 429)

        status, _headers, renewed = self.gate.request("/v1/session/renew",
                                                      {"grant_id": grant_id})
        self.assertEqual(status, 200)
        self.assertGreater(renewed["seconds_left"], 0)

        # dark plant: the renew is a hard revoke, not a silent grace period
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 50.0}
        time.sleep(0.5)
        status, _headers, revoked = self.gate.request("/v1/session/renew",
                                                      {"grant_id": grant_id})
        self.assertEqual(status, 410)
        self.assertIn("revoked", revoked["error"]["message"])

        # the slot is free again after the revoke
        status, _headers, receipt = self.gate.request("/v1/session/end",
                                                      {"grant_id": grant_id})
        self.assertEqual(status, 200)
        self.assertIs(receipt["released"], False)

    def test_session_start_refuses_without_surplus(self):
        STATE["snapshot"] = {"pv_w": 100.0, "load_w": 100.0, "battery_soc": 50.0}
        time.sleep(0.5)
        status, headers, _body = self.gate.request("/v1/session", {"capability": "voice"})
        self.assertEqual(status, 503)
        self.assertIn("Retry-After", headers)

    def test_voice_and_text_share_one_budget(self):
        entered, released = threading.Event(), threading.Event()
        worker = Stub(tagged_upstream("held", hold=(entered, released)))
        self.addCleanup(worker.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text", "draw_w": 300},
            "voice": {"base": self.voice.url + "/v1", "capability": "voice"},
        }
        gate = Gate(self.plant.url, worker.url, {
            "VOICE_ALIAS": "voice:chain",
            "CHANNELS_JSON": json.dumps(channels),
            "POLICY_JSON": json.dumps({**POLICY, "voice_draw_w": 150,
                                       "voice_min_surplus_w": 150}),
            "ENERGY_TTL": "0",
        })
        self.addCleanup(gate.close)
        STATE["snapshot"] = {"pv_w": 500, "load_w": 100, "battery_soc": 50}
        payload = {"messages": [{"role": "user", "content": "Hallo"}]}
        voice = {"capability": "voice"}
        outcome = []
        request = threading.Thread(target=lambda: outcome.append(gate.post(payload)))
        request.start()
        try:
            self.assertTrue(entered.wait(5))
            summary = gate.get("/power")[1]["voice"]
            self.assertFalse(summary["allowed"])
            self.assertFalse(summary["busy"])
            self.assertEqual(summary["seconds"], 0)
            code, headers, error = gate.request("/v1/session", voice)
            self.assertEqual(code, 503)
            self.assertEqual(error["error"]["type"], "power_busy")
            self.assertEqual(headers["Retry-After"], "5")

            STATE["snapshot"]["pv_w"] = 550
            self.assertTrue(gate.get("/power")[1]["voice"]["allowed"])
            code, _, grant = gate.request("/v1/session", voice)
            self.assertEqual(code, 200)

            STATE["snapshot"]["pv_w"] = 500
            lease = {"grant_id": grant["grant_id"]}
            code, _, revoked = gate.request("/v1/session/renew", lease)
            self.assertEqual(code, 410)
            self.assertIn("active model requests", revoked["error"]["message"])
            self.assertEqual(revoked["power"]["seconds"], 0)
            self.assertFalse(gate.get("/channels")[1]["voice_busy"])
        finally:
            released.set()
            request.join(10)
        self.assertEqual(outcome[0][0], 200)
        code, _, grant = gate.request("/v1/session", voice)
        self.assertEqual(code, 200)
        self.assertEqual(gate.post(payload)[2]["error"]["type"], "power_busy")
        # A battery or tariff exception can cover one small request by itself.
        STATE["snapshot"] = {"pv_w": 100, "load_w": 100, "battery_soc": 80}
        self.assertEqual(gate.post(payload)[2]["error"]["type"], "power_busy")
        gate.request("/v1/session/end", {"grant_id": grant["grant_id"]})
        self.assertEqual(gate.post(payload)[0], 200)

    def test_vision_log_records_channel_and_image_count(self):
        status, _headers, _body = self.gate.post({
            "model": "anything",
            "messages": [{"role": "user", "content": [
                {"type": "text", "text": "was ist das?"},
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAA"}}]}]})
        self.assertEqual(status, 200)
        request = one_event(self.gate, "gate.request")
        self.assertEqual(request["capability"], "vision")
        self.assertEqual(request["image_parts"], "1")
        self.assertEqual(request["channel"], "vision")
        self.assertEqual(request["model"], "qwen-vl")

    def test_voice_log_records_start_renew_and_end(self):
        status, _headers, grant = self.gate.request("/v1/session", {"capability": "voice"})
        self.assertEqual(status, 200)
        grant_id = grant["grant_id"]
        self.assertEqual(self.gate.get("/v1/session/" + grant_id)[0], 200)
        self.gate.request("/v1/session/renew", {"grant_id": grant_id})
        status, _headers, receipt = self.gate.request("/v1/session/end", {"grant_id": grant_id})
        self.assertEqual(status, 200)
        self.assertIs(receipt["released"], True)
        events = [fields for event, fields in log_events(self.gate)
                  if event == "gate.session"]
        self.assertEqual([event["action"] for event in events],
                         ["start", "renew", "end"])
        self.assertEqual(events[0]["channel"], "voice")
        self.assertEqual(events[0]["model"], "chain")
        self.assertNotIn(grant_id, self.gate.log_text())
        self.assertRegex(events[0]["grant"], r"^[a-f0-9]{16}$")
        self.assertEqual({event["grant"] for event in events}, {events[0]["grant"]})
        self.assertEqual(events[0]["allowed"], "true")
        self.assertEqual(events[1]["allowed"], "true")
        self.assertEqual(events[2]["released"], "true")

    def test_voice_busy_refusal_is_logged(self):
        self.gate.request("/v1/session", {"capability": "voice"})
        status, _headers, _body = self.gate.request("/v1/session",
                                                    {"capability": "voice"})
        self.assertEqual(status, 429)
        starts = [fields for event, fields in log_events(self.gate)
                  if event == "gate.session" and fields.get("action") == "start"]
        self.assertEqual(starts[-1]["allowed"], "false")
        self.assertIn("one voice session", starts[-1]["reason"])


class AdaptiveVoiceTest(unittest.TestCase):
    def setup_gate(self, hold=None, **extra_env):
        STATE["snapshot"] = {"pv_w": 650, "load_w": 100, "battery_soc": 50}
        STATE["status"] = 200
        STATE["requests"] = []
        plant, text = Stub(Plant), Stub(tagged_upstream("text", hold=hold))
        for stub in (plant, text):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": text.url + "/v1", "capability": "text", "draw_w": 300},
            "voice": {"base": text.url + "/v1", "capability": "voice"},
        }
        gate = Gate(plant.url, text.url, {
            "VOICE_ALIAS": "voice:chain",
            "CHANNELS_JSON": json.dumps(channels),
            "POLICY_JSON": json.dumps({**POLICY, "voice_draw_w": 40,
                                       "voice_min_surplus_w": 150,
                                       "voice_quality_draw_w": 200,
                                       "voice_quality_min_surplus_w": 350}),
            "ENERGY_TTL": "0",
            **extra_env,
        })
        self.addCleanup(gate.close)
        return gate

    def test_adaptive_voice_resizes_the_same_lease_with_other_worker_reservations(self):
        entered, released = threading.Event(), threading.Event()
        gate = self.setup_gate(hold=(entered, released))
        text = {"messages": [{"role": "user", "content": "Hallo"}]}
        start = {"capability": "voice", "adaptive_tts": True}

        outcome = []
        request = threading.Thread(target=lambda: outcome.append(gate.post(text)))
        request.start()
        try:
            self.assertTrue(entered.wait(5))
            code, _, grant = gate.request("/v1/session", start)
            self.assertEqual((code, grant["tts_tier"]), (200, "economy"))
            lease = {"grant_id": grant["grant_id"]}
            for watts, tier in ((750, "quality"), (749, "economy")):
                STATE["snapshot"]["pv_w"] = watts
                code, _, renewed = gate.request("/v1/session/renew", lease)
                self.assertEqual((code, renewed["tts_tier"]), (200, tier))
                self.assertLessEqual(renewed["seconds_left"], grant["seconds_left"])
                self.assertEqual(gate.get("/v1/session/" + grant["grant_id"])[1]["tts_tier"], tier)
            STATE["snapshot"]["pv_w"] = 425
            code, _, revoked = gate.request("/v1/session/renew", lease)
            self.assertEqual(code, 410)
            self.assertIn("active model requests", revoked["error"]["message"])
            self.assertFalse(gate.get("/channels")[1]["voice_busy"])
        finally:
            released.set()
            request.join(10)
        self.assertEqual(outcome[0][0], 200)

        STATE["snapshot"]["pv_w"] = 550
        code, _, grant = gate.request("/v1/session", start)
        self.assertEqual((code, grant["tts_tier"]), (200, "quality"))
        self.assertEqual(gate.post(text)[2]["error"]["type"], "power_busy")

    def test_adaptive_voice_still_refuses_an_invalid_energy_reading(self):
        gate = self.setup_gate()
        start = {"capability": "voice", "adaptive_tts": True}
        self.assertEqual(gate.request("/v1/session", {**start, "adaptive_tts": "false"})[0], 400)
        code, _, grant = gate.request("/v1/session", start)
        self.assertEqual((code, grant["tts_tier"]), (200, "quality"))
        STATE["snapshot"]["battery_soc"] = float("nan")
        code, _, revoked = gate.request("/v1/session/renew", {"grant_id": grant["grant_id"]})
        self.assertEqual(code, 410)
        self.assertEqual(revoked["power"]["reason"], "stale power signal")
        self.assertFalse(gate.get("/channels")[1]["voice_busy"])
        self.assertEqual(gate.request("/v1/session", start)[0], 503)

    def test_explicit_development_mode_can_use_quality(self):
        gate = self.setup_gate(POWERGATE_MODE="off")
        STATE["snapshot"]["pv_w"] = 0
        code, _, grant = gate.request("/v1/session", {"capability": "voice", "adaptive_tts": True})
        self.assertEqual((code, grant["tts_tier"]), (200, "quality"))
        code, _, renewed = gate.request("/v1/session/renew", {"grant_id": grant["grant_id"]})
        self.assertEqual((code, renewed["tts_tier"]), (200, "quality"))
        events = [fields for event, fields in log_events(gate) if event == "gate.session"]
        self.assertEqual([event["bypass"] for event in events], ["true", "true"])


class Model3dTest(unittest.TestCase):
    HEADERS = {"X-Job-Class": "background", "X-Fluxibri-Task": "model3d"}
    REQUEST = {"model": "dust:dust-9b", "max_tokens": 1600,
               "messages": [{"role": "user", "content": "Make a desk tray."}]}

    def gate_for_dust(self, hold=None, handler=None, *, image_hold=None, dust_group=None, **env):
        STATE["snapshot"] = {"pv_w": 1200, "load_w": 100, "battery_soc": 50}
        STATE["status"] = 200
        STATE["requests"] = []
        plant, text = Stub(Plant), Stub(tagged_upstream("text"))
        dust = Stub(handler or tagged_upstream("dust", hold))
        for stub in (plant, text, dust):
            self.addCleanup(stub.close)
        channels = {"text": {"base": text.url + "/v1", "capability": "text"},
                    "dust": {"base": dust.url + "/v1", "capability": "model3d",
                             "draw_w": 35, "models": ["dust-9b"], "max_inflight": 1}}
        if image_hold:
            image = Stub(tagged_upstream("image", image_hold))
            self.addCleanup(image.close)
            channels["image"] = {"base": image.url + "/v1", "capability": "image",
                                 "draw_w": 85, "models": ["image-a"], "max_inflight": 1}
        if dust_group:
            channels["dust"]["host_group"] = dust_group
        gate = Gate(plant.url, text.url, {"CHANNELS_JSON": json.dumps(channels), **env})
        self.addCleanup(gate.close)
        return gate

    def test_development_gate_advertises_exact_route_and_still_clamps_tokens(self):
        policy = dict(POLICY, model3d_max_tokens=2200)
        gate = self.gate_for_dust(POWERGATE_MODE="off", POLICY_JSON=json.dumps(policy))
        _, listing = gate.get("/channels")
        row = next(item for item in listing["channels"] if item["name"] == "dust")
        self.assertEqual((row["capability"], row["models"]), ("model3d", ["dust-9b"]))
        self.assertEqual(gate.post(self.REQUEST)[0], 400)
        self.assertEqual(gate.request("/v1/session", self.REQUEST, self.HEADERS)[0], 400)

        status, headers, _ = gate.post(dict(self.REQUEST, max_tokens=3000), self.HEADERS)
        self.assertEqual((status, headers["X-Fluxibri-Channel"], headers["X-Power-Tokens"]),
                         (200, "dust", "2200"))
        self.assertEqual([entry["from"] for entry in STATE["requests"]], ["dust"])
        forwarded = json.loads(STATE["requests"][0]["body"])
        self.assertEqual((forwarded["model"], forwarded["max_tokens"]), ("dust-9b", 2200))

    def test_colocated_loopback_render_waits_until_3d_releases_the_host(self):
        entered, released = threading.Event(), threading.Event()
        image_entered, image_released = threading.Event(), threading.Event()
        gate = self.gate_for_dust((entered, released), image_hold=(image_entered, image_released))
        replies = []
        request = threading.Thread(target=lambda: replies.append(gate.post(self.REQUEST, self.HEADERS)))
        request.start()
        image_path = "/v1/images/generations"
        try:
            self.assertTrue(entered.wait(4))
            status, headers, body = gate.request(image_path, {"prompt": "a backdrop"})
            self.assertEqual((status, headers["Retry-After"], body["error"]["type"]),
                             (429, "5", "capacity"))
            self.assertFalse(image_entered.is_set())
        finally:
            released.set()
            request.join(timeout=10)
        self.assertEqual(replies[0][0], 200)
        image_released.set()
        self.assertEqual(gate.request(image_path, {"prompt": "a backdrop"})[0], 200)

    def test_remote_tunnel_and_local_image_overlap_within_power_and_slot_limits(self):
        entered, released = threading.Event(), threading.Event()
        image_entered, image_released = threading.Event(), threading.Event()
        gate = self.gate_for_dust((entered, released), image_hold=(image_entered, image_released),
                                  dust_group="edge-compute", ENERGY_TTL="0")
        image_path = "/v1/images/generations"
        prompt = {"prompt": "a backdrop"}
        replies, rendered = [], []
        request = threading.Thread(target=lambda: replies.append(gate.post(self.REQUEST, self.HEADERS)))
        render = threading.Thread(target=lambda: rendered.append(gate.request(image_path, prompt)))
        request.start()
        try:
            self.assertTrue(entered.wait(4))
            # The image floor is paid, but not the combined 85 W + 35 W draw.
            STATE["snapshot"]["pv_w"] = 210
            status, headers, body = gate.request(image_path, prompt)
            self.assertEqual((status, headers["Retry-After"], body["error"]["type"]),
                             (503, "5", "power_busy"))
            self.assertFalse(image_entered.is_set())
            STATE["snapshot"]["pv_w"] = 1200
            render.start()
            self.assertTrue(image_entered.wait(4))
            _, snapshot = gate.get("/channels")
            channels = {row["name"]: (row["host_group"], row["inflight"]) for row in snapshot["channels"]}
            self.assertEqual(channels["image"], ("local", 1))
            self.assertEqual(channels["dust"], ("edge-compute", 1))
            self.assertEqual(gate.request(image_path, prompt)[0], 429)
            self.assertEqual(gate.post(self.REQUEST, self.HEADERS)[0], 429)
            self.assertEqual(gate.post({"model": "agent", "messages": [{"role": "user", "content": "hi"}]})[0], 429)
        finally:
            image_released.set()
            released.set()
            if render.ident is not None:
                render.join(timeout=10)
            request.join(timeout=10)
        self.assertEqual(rendered[0][0], 200)
        self.assertEqual(replies[0][0], 200)

    def test_power_bypass_token_does_not_override_model3d_background_policy(self):
        token = "test-only-power-bypass-token"
        gate = self.gate_for_dust(BYPASS_TOKEN=token)
        STATE["snapshot"] = {"pv_w": 350, "load_w": 100, "battery_soc": 80}
        headers = dict(self.HEADERS, **{"X-Power-Bypass": token})
        for request in (self.REQUEST, dict(self.REQUEST, messages=[
                {"role": "user", "content": [
                    {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAAA"}}
                ]}])):
            status, details, body = gate.post(request, headers)
            self.assertEqual((status, details["Retry-After"], body["error"]["type"]),
                             (503, "900", "power"))
        self.assertEqual(STATE["requests"], [])

    def test_saturated_or_missing_model3d_worker_never_uses_standard_worker(self):
        entered, released = threading.Event(), threading.Event()
        gate = self.gate_for_dust((entered, released))
        replies = []
        request = threading.Thread(target=lambda: replies.append(gate.post(self.REQUEST, self.HEADERS)))
        request.start()
        try:
            self.assertTrue(entered.wait(4))
            status, headers, body = gate.post(self.REQUEST, self.HEADERS)
            self.assertEqual((status, headers["Retry-After"], body["error"]["type"]),
                             (429, "5", "capacity"))
            status, headers, body = gate.post(dict(self.REQUEST, model="dust:missing"), self.HEADERS)
            self.assertEqual((status, headers["Retry-After"], body["error"]["type"]),
                             (503, "900", "model3d_unavailable"))
            self.assertEqual([entry["from"] for entry in STATE["requests"]], ["dust"])
        finally:
            released.set()
            request.join(timeout=10)
        self.assertEqual(replies[0][0], 200)

    def test_model3d_rejects_redirects_from_its_worker(self):
        destination = Stub(tagged_upstream("redirect target"))
        self.addCleanup(destination.close)

        class Redirect(BaseHTTPRequestHandler):
            def do_POST(self):
                self.send_response(307)
                self.send_header("Location", destination.url + "/v1/chat/completions")
                self.end_headers()

            def log_message(self, *args):
                pass

        gate = self.gate_for_dust(handler=Redirect)
        status, headers, body = gate.post(self.REQUEST, self.HEADERS)
        self.assertEqual((status, body["error"]["type"]), (502, "upstream"))
        self.assertNotIn("Location", headers)
        self.assertEqual(STATE["requests"], [])


class JobClassTest(unittest.TestCase):
    """X-Job-Class: background waits for batch surplus, interactive does not."""

    def setUp(self):
        STATE["snapshot"] = {"pv_w": 600.0, "load_w": 100.0, "battery_soc": 20.0}
        STATE["status"] = 200
        STATE["requests"] = []
        self.plant = Stub(Plant)
        self.upstream = Stub(Upstream)
        self.addCleanup(self.plant.close)
        self.addCleanup(self.upstream.close)
        self.gates = []
        self.addCleanup(lambda: [gate.close() for gate in self.gates])

    def start(self, **extra_env):
        gate = Gate(self.plant.url, self.upstream.url, extra_env)
        self.gates.append(gate)
        return gate

    def test_medium_surplus_answers_interactive_and_defers_background(self):
        gate = self.start()
        msg = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        status, _h, _b = gate.post(msg, headers={"X-Job-Class": "interactive"})
        self.assertEqual(status, 200)  # 600-100-0 >= 400 large threshold... POLICY has 400
        status, headers, body = gate.post(msg, headers={"X-Job-Class": "background"})
        self.assertEqual(status, 503)
        self.assertEqual(headers.get("Retry-After"), "900")
        self.assertIn("batch", body["error"]["message"])

    def test_stale_power_refuses_on_power_and_proxy_alike(self):
        STATE["snapshot"] = {"pv_w": 2000, "load_w": 100}
        gate = self.start(POLICY_JSON=json.dumps({
            **POLICY, "interactive_retry_after_s": 199, "background_retry_after_s": 1800,
        }))
        payload = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        self.assertEqual(gate.post(payload, headers={"X-Job-Class": "background"})[0], 200)
        STATE["status"] = 500
        time.sleep(1.4)  # older than STALE_MAX
        for job_class, retry in (("interactive", 199), ("background", 1800)):
            with self.subTest(job_class=job_class):
                _, body = gate.get("/power?class=" + job_class)
                self.assertFalse(body["decision"]["allowed"])
                self.assertEqual(body["decision"]["reason"], "stale power signal")
                self.assertEqual(body["decision"]["retry_after_s"], retry)
                status, headers, body = gate.post(payload, headers={"X-Job-Class": job_class})
                self.assertEqual(status, 503)
                self.assertEqual(headers["Retry-After"], str(retry))
                self.assertFalse(body["power"]["allowed"])
                self.assertEqual(body["power"]["max_tokens"], 0)
        self.assertEqual(len(STATE["requests"]), 1)

    def test_batch_surplus_answers_background_with_the_batch_cap(self):
        STATE["snapshot"] = {"pv_w": 2000.0, "load_w": 100.0, "battery_soc": 20.0}
        gate = self.start()
        status, headers, _b = gate.post(
            {"model": "x", "max_tokens": 4000, "messages": [{"role": "user", "content": "hi"}]},
            headers={"X-Job-Class": "background"},
        )
        self.assertEqual(status, 200)
        self.assertEqual(headers.get("X-Power-Job-Class"), "background")
        sent = json.loads(STATE["requests"][-1]["body"])
        self.assertEqual(sent["max_tokens"], 1024)

    def test_battery_buffer_never_pays_for_background(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 95.0}
        gate = self.start()
        msg = {"model": "x", "messages": [{"role": "user", "content": "hi"}]}
        status, _h, _b = gate.post(msg, headers={"X-Job-Class": "interactive"})
        self.assertEqual(status, 200)  # battery buffer is an interactive allowance
        status, _h, _b = gate.post(msg, headers={"X-Job-Class": "background"})
        self.assertEqual(status, 503)

    def test_an_unknown_job_class_is_answered_400_not_misread(self):
        gate = self.start()
        status, _h, body = gate.post(
            {"model": "x", "messages": [{"role": "user", "content": "hi"}]},
            headers={"X-Job-Class": "urgent"},
        )
        self.assertEqual(status, 400)
        self.assertEqual(body["error"]["type"], "job_class")

    def test_power_carries_the_class_and_a_honest_trend(self):
        gate = self.start(SNAPSHOT_TTL_S="0.2")
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 200.0, "battery_soc": 10.0}
        for _ in range(4):
            time.sleep(0.3)
            status, power = gate.get("/power?class=background")
            self.assertEqual(status, 200)
        self.assertFalse(power["decision"]["allowed"])
        self.assertEqual(power["decision"]["job_class"], "background")
        self.assertIsNone(power["next_window_s"])   # flat dark: no window to name
        rising = (400.0, 600.0, 800.0)
        for watts in rising:
            STATE["snapshot"] = {"pv_w": watts, "load_w": 200.0, "battery_soc": 10.0}
            time.sleep(0.3)
            _status, power = gate.get("/power?class=background")
        self.assertFalse(power["decision"]["allowed"])     # 600 still under 900
        self.assertGreater(power["trend"]["w_per_min"], 0)
        self.assertIsNotNone(power["next_window_s"])       # but the window is nameable
        self.assertGreater(power["next_window_s"], 0)
        STATE["snapshot"] = {"pv_w": 1200.0, "load_w": 200.0, "battery_soc": 10.0}
        time.sleep(0.3)
        _status, power = gate.get("/power?class=background")
        self.assertTrue(power["decision"]["allowed"])
        self.assertIsNone(power["next_window_s"])  # allowed: no window to name


class PowerVoiceBlockTest(unittest.TestCase):
    """/power carries the voice verdict a session POST would reach."""

    def setUp(self):
        STATE["snapshot"] = {"pv_w": 2000.0, "load_w": 100.0, "battery_soc": 60.0}
        STATE["status"] = 200
        STATE["requests"] = []
        self.plant = Stub(Plant)
        self.upstream = Stub(Upstream)
        self.voice = Stub(Voice) if "Voice" in globals() else self.upstream
        self.addCleanup(self.plant.close)
        self.addCleanup(self.upstream.close)

    def gate_with(self, env):
        gate = Gate(self.plant.url, self.upstream.url, env)
        self.addCleanup(gate.close)
        return gate

    def channels(self):
        return json.dumps({"text": {"base": self.upstream.url + "/v1",
                                    "capability": "text"},
                           "voice": {"base": self.upstream.url + "/v1",
                                     "capability": "voice"}})

    def test_a_configured_voice_channel_shows_its_verdict(self):
        gate = self.gate_with({"CHANNELS_JSON": self.channels(),
                               "MODEL_VOICE": "voice:chain"})
        status, power = gate.get("/power")
        self.assertEqual(status, 200)
        self.assertIn("voice", power)
        self.assertTrue(power["voice"]["allowed"])   # 1900 W covers the draw
        self.assertFalse(power["voice"]["busy"])
        self.assertGreater(power["voice"]["seconds"], 0)

    def test_darkness_refuses_voice_on_the_control_channel(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 60.0}
        gate = self.gate_with({"CHANNELS_JSON": self.channels(),
                               "MODEL_VOICE": "voice:chain"})
        _status, power = gate.get("/power")
        self.assertFalse(power["voice"]["allowed"])
        self.assertIn("voice", power["voice"]["reason"].lower())

    def test_no_voice_channel_means_no_voice_block(self):
        gate = self.gate_with({})
        _status, power = gate.get("/power")
        self.assertNotIn("voice", power)

    def test_power_shows_the_vision_verdict_next_to_the_text_decision(self):
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 80.0}
        channels = json.dumps({
            "text": {"base": self.upstream.url + "/v1", "capability": "text"},
            "vision": {"base": self.upstream.url + "/v1", "capability": "vision"},
        })
        gate = self.gate_with({"CHANNELS_JSON": channels,
                               "MODEL_VISION": "vision:qwen-vl"})
        status, power = gate.get("/power")
        self.assertEqual(status, 200)
        # Text may ride the battery buffer; vision needs live forward-pass
        # surplus. /power publishes both so the control channel cannot look
        # like a promise for an image request the gate will refuse.
        self.assertTrue(power["decision"]["allowed"])
        self.assertFalse(power["vision"]["allowed"])
        self.assertEqual(power["vision"]["code"], "insufficient_surplus")
        self.assertEqual(power["vision"]["min_surplus_w"], 150.0)
        self.assertGreater(power["vision"]["retry_after_s"], 0)
        status, headers, body = gate.post({
            "model": "anything",
            "messages": [{"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAA"}}]}],
        })
        self.assertEqual(status, 503)
        self.assertEqual(body["error"]["type"], "power")
        self.assertEqual(body["error"]["code"], "insufficient_surplus")
        self.assertEqual(headers.get("X-Fluxibri-Error-Type"), "power")
        self.assertEqual(headers.get("X-Fluxibri-Error-Code"), "insufficient_surplus")


class ContextBudgetTest(unittest.TestCase):
    def test_count_request_forwards_reasoning_budget_tokens_in_chat_and_responses(self):
        import context_budget

        for budget in (0, 256, None):
            payload = {
                "model": "ling-3.0-tiny",
                "messages": [{"role": "user", "content": "Hi"}],
                "chat_template_kwargs": {"enable_thinking": False},
                "enable_thinking": False,
                "reasoning": "low",
                "reasoning_budget_tokens": budget,
            }
            chat_path, chat_body = context_budget.count_request("chat", dict(payload))
            self.assertEqual(chat_path, "/v1/chat/completions/input_tokens")
            self.assertEqual(chat_body["reasoning_budget_tokens"], budget)

            resp_path, resp_body = context_budget.count_request("responses", dict(payload))
            self.assertEqual(resp_path, "/v1/responses/input_tokens")
            self.assertEqual(resp_body, {
                "model": "ling-3.0-tiny",
                "input": [{"role": "user", "content": "Hi"}],
                "chat_template_kwargs": {"enable_thinking": False},
                "enable_thinking": False,
                "reasoning": "low",
                "reasoning_budget_tokens": budget,
            })

        plain = {"model": "ling-3.0-tiny", "messages": [{"role": "user", "content": "Hi"}]}
        _, resp_body = context_budget.count_request("responses", plain)
        self.assertNotIn("reasoning_budget_tokens", resp_body)


class AugmentModelsListTest(unittest.TestCase):
    def _settings(self):
        import config

        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 20.0, "max_inflight": 1, "models": ["tiny"]},
            "remote": {"base": "http://192.0.2.14:8080/v1", "capability": "text",
                       "draw_w": 15.0, "max_inflight": 2, "models": ["fast-2b"]},
            "vision": {"base": "http://127.0.0.1:8092/v1", "capability": "vision",
                       "draw_w": 25.0, "max_inflight": 1, "models": ["vl-4b"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice",
                      "draw_w": 8.0, "session_base": "http://192.0.2.14:8085",
                      "models": ["chain"]},
            "image": {"base": "http://127.0.0.1:8094/v1", "capability": "image",
                      "draw_w": 45.0, "max_inflight": 1, "models": ["flux"]},
            "mesh": {"base": "http://127.0.0.1:8097/v1", "capability": "model3d",
                     "draw_w": 45.0, "max_inflight": 1, "models": ["mesh-v1"]},
        }
        pools = {
            "aliases": {
                "zeta": [{"model": "remote:fast-2b"}],
                "alpha": [{"model": "text:tiny"}],
                "fleet": [{"model": "remote:fast-2b"}, {"model": "text:tiny"}],
            }
        }
        return config.load({
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "text:tiny",
            "MODEL_LARGE": "remote:fast-2b",
            "MODEL_VISION": "vision:vl-4b",
            "VOICE_ALIAS": "voice:chain",
            "MODEL_POOLS_JSON": json.dumps(pools),
        })

    def test_augment_models_list_adds_aliases_swarm_and_text_vision_channel_models(self):
        import server

        settings = self._settings()
        upstream_body = json.dumps({
            "object": "list",
            "data": [
                {"id": "tiny", "object": "model"},
                {"id": "fleet", "object": "model", "owned_by": "upstream"},
            ],
        }).encode("utf-8")
        headers = [
            ("Content-Type", "application/json"),
            ("Content-Length", str(len(upstream_body))),
            ("X-Upstream", "ok"),
        ]
        new_headers, new_body = server.augment_models_list(settings, headers, upstream_body)
        self.assertEqual(new_headers, [("Content-Type", "application/json"), ("X-Upstream", "ok")])
        parsed = json.loads(new_body.decode("utf-8"))
        self.assertEqual(parsed["data"], [
            {"id": "tiny", "object": "model"},
            {"id": "fleet", "object": "model", "owned_by": "upstream"},
            {"id": "alpha", "object": "model", "owned_by": "fluxibri-pool"},
            {"id": "zeta", "object": "model", "owned_by": "fluxibri-pool"},
            {"id": "swarm", "object": "model", "owned_by": "fluxibri-pool"},
            {"id": "remote:fast-2b", "object": "model", "owned_by": "fluxibri-channel"},
            {"id": "text:tiny", "object": "model", "owned_by": "fluxibri-channel"},
            {"id": "vision:vl-4b", "object": "model", "owned_by": "fluxibri-channel"},
        ])

    def test_augment_models_list_returns_malformed_or_non_list_payloads_unchanged(self):
        import server

        settings = self._settings()
        headers = [("Content-Type", "text/plain"), ("Content-Length", "12")]
        for raw in (
            b"\xff\xfe",
            b"not json",
            b"[]",
            b'{"object":"list"}',
            b'{"object":"list","data":"bad"}',
            b'{"object":"list","data":[],"x":NaN}',
        ):
            with self.subTest(raw=raw):
                got_headers, got_body = server.augment_models_list(settings, headers, raw)
                self.assertEqual(got_headers, headers)
                self.assertEqual(got_body, raw)

    def test_augment_models_list_tolerates_non_dict_and_non_string_id_entries(self):
        import server

        settings = self._settings()
        raw = json.dumps({
            "object": "list",
            "data": ["weird", {"id": 42}, {"object": "model"}, {"id": "tiny"}],
        }).encode("utf-8")
        _, out = server.augment_models_list(settings, [], raw)
        ids = [item["id"] for item in json.loads(out)["data"]
               if isinstance(item, dict) and isinstance(item.get("id"), str)]
        self.assertEqual(
            ids,
            ["tiny", "alpha", "fleet", "zeta", "swarm", "remote:fast-2b", "text:tiny", "vision:vl-4b"],
        )


class GateParityHTTPTest(unittest.TestCase):
    def test_channels_emits_io_host_group_for_local_remote_and_explicit_groups(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        upstream = Stub(Upstream)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": upstream.url + "/v1", "capability": "text",
                     "draw_w": 20.0, "max_inflight": 1, "models": ["local-m"]},
            "remote": {"base": "http://192.0.2.14:8080/v1", "capability": "text",
                       "draw_w": 15.0, "max_inflight": 1, "models": ["remote-m"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice",
                      "draw_w": 8.0, "session_base": "http://192.0.2.14:8085"},
            "tunneled": {"base": "http://127.0.0.1:18080/v1", "capability": "text",
                         "draw_w": 12.0, "max_inflight": 1, "models": ["tun-m"],
                         "host_group": "edge-box"},
            "remote-local": {"base": "http://192.0.2.15:8080/v1", "capability": "text",
                             "draw_w": 12.0, "max_inflight": 1, "models": ["rl-m"],
                             "host_group": "local"},
        }
        gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "text:local-m",
            "MODEL_LARGE": "remote:remote-m",
            "VOICE_ALIAS": "voice:chain",
        })
        self.addCleanup(gate.close)
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        by_name = {row["name"]: row for row in body["channels"]}
        self.assertEqual(
            {name: (row["host_group"], row["io_host_group"], row["default"]) for name, row in by_name.items()},
            {
                "text": ("local", "", True),
                "remote": ("192.0.2.14", "192.0.2.14", False),
                "voice": ("local", "192.0.2.14", False),
                "tunneled": ("edge-box", "edge-box", False),
                "remote-local": ("local", "192.0.2.15", False),
            },
        )

    def test_channels_emits_explicit_default_and_voice_io_host_group(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        upstream = Stub(Upstream)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "mac-text": {"base": upstream.url + "/v1", "capability": "text",
                         "default": True, "draw_w": 35.0, "max_inflight": 1, "models": ["mac-m"]},
            "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text",
                         "host_group": "fluxibri-server", "draw_w": 180.0, "max_inflight": 2,
                         "models": ["gpu-m"]},
            "pi-voice": {"base": "http://192.0.2.14:8085", "capability": "voice",
                         "io_host_group": "pi", "draw_w": 8.0,
                         "session_base": "http://192.0.2.14:8085"},
        }
        gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "gpu-text:gpu-m",
            "MODEL_LARGE": "mac-m",
            "VOICE_ALIAS": "pi-voice:chain",
        })
        self.addCleanup(gate.close)
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        by_name = {row["name"]: row for row in body["channels"]}
        self.assertEqual(
            {name: (row["host_group"], row["io_host_group"], row["default"]) for name, row in by_name.items()},
            {
                "mac-text": ("local", "", True),
                "gpu-text": ("fluxibri-server", "fluxibri-server", False),
                "pi-voice": ("local", "pi", False),
            },
        )

    def test_get_models_augments_valid_list_and_passes_through_malformed_and_errors(self):
        reply_spec = {"status": 200, "ctype": "application/json", "body": b"{}"}

        class ModelsUpstream(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_GET(self):
                raw = reply_spec["body"]
                self.send_response(reply_spec["status"])
                self.send_header("Content-Type", reply_spec["ctype"])
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

        plant = Stub(Plant)
        upstream = Stub(ModelsUpstream)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": upstream.url + "/v1", "capability": "text",
                     "draw_w": 15.0, "max_inflight": 1, "models": ["tiny"]},
            "vision": {"base": "http://127.0.0.1:18092/v1", "capability": "vision",
                       "draw_w": 25.0, "max_inflight": 1, "models": ["vl-4b"]},
            "image": {"base": "http://127.0.0.1:18094/v1", "capability": "image",
                      "draw_w": 45.0, "max_inflight": 1, "models": ["flux"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice",
                      "draw_w": 8.0, "session_base": "http://192.0.2.14:8085",
                      "models": ["chain"]},
            "mesh": {"base": "http://127.0.0.1:18097/v1", "capability": "model3d",
                     "draw_w": 45.0, "max_inflight": 1, "models": ["mesh-v1"]},
        }
        pools = {"aliases": {"fleet": [{"model": "text:tiny"}], "alpha": [{"model": "text:tiny"}]}}
        gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "text:tiny",
            "MODEL_LARGE": "text:tiny",
            "MODEL_VISION": "vision:vl-4b",
            "VOICE_ALIAS": "voice:chain",
            "MODEL_POOLS_JSON": json.dumps(pools),
        })
        self.addCleanup(gate.close)

        def fetch_raw(path):
            req = urllib.request.Request(gate.url + path, headers={"X-Request-ID": "models-check"})
            try:
                with urllib.request.urlopen(req, timeout=10) as resp:
                    return resp.status, dict(resp.headers), resp.read()
            except urllib.error.HTTPError as err:
                return err.code, dict(err.headers), err.read()

        reply_spec.update(
            status=200,
            ctype="application/json",
            body=json.dumps({"object": "list", "data": [{"id": "tiny", "object": "model"}]}).encode("utf-8"),
        )
        for path in ("/v1/models", "/v1/models?verbose=1"):
            status, headers, raw = fetch_raw(path)
            self.assertEqual(status, 200)
            self.assertEqual(headers.get("X-Fluxibri-Request"), "models-check")
            self.assertEqual(int(headers.get("Content-Length", "0")), len(raw))
            ids = [item["id"] for item in json.loads(raw)["data"]]
            self.assertEqual(ids, ["tiny", "alpha", "fleet", "swarm", "text:tiny", "vision:vl-4b"])

        # Malformed / non-JSON upstream bodies must pass through cleanly without crashing.
        for bad_ctype, bad_body in (
            ("text/html", b"<html>bad gateway page</html>"),
            ("application/octet-stream", b"\xff\xfe\x00"),
            ("application/json", b'{"object":"list"}'),
        ):
            reply_spec.update(status=200, ctype=bad_ctype, body=bad_body)
            status, _headers, raw = fetch_raw("/v1/models")
            self.assertEqual(status, 200)
            self.assertEqual(raw, bad_body)

        # Non-200 JSON responses must not be augmented.
        err_body = json.dumps({"object": "list", "data": []}).encode("utf-8")
        reply_spec.update(status=500, ctype="application/json", body=err_body)
        status, _headers, raw = fetch_raw("/v1/models")
        self.assertEqual(status, 500)
        self.assertEqual(json.loads(raw), {"object": "list", "data": []})

    def test_context_count_forwards_reasoning_budget_tokens_over_http(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        worker = Stub(tagged_upstream("worker", count_tokens=120))
        for stub in (plant, worker):
            self.addCleanup(stub.close)
        channels = {
            "text": {"base": worker.url + "/v1", "capability": "text",
                     "draw_w": 20.0, "max_inflight": 1, "models": ["ling-3.0-tiny"],
                     "context_window": 2048, "context_counter": "responses"},
        }
        gate = Gate(plant.url, worker.url, {
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "text:ling-3.0-tiny",
            "MODEL_LARGE": "text:ling-3.0-tiny",
        })
        self.addCleanup(gate.close)
        code, _headers, _reply = gate.post({
            "model": "text:ling-3.0-tiny",
            "messages": [{"role": "user", "content": "ping"}],
            "chat_template_kwargs": {"enable_thinking": False},
            "enable_thinking": False,
            "reasoning_budget_tokens": 0,
        })
        self.assertEqual(code, 200)
        count_calls = [entry for entry in STATE["requests"]
                       if entry["path"] == "/v1/responses/input_tokens"]
        self.assertEqual(len(count_calls), 1)
        count_body = json.loads(count_calls[0]["body"])
        self.assertEqual(count_body["reasoning_budget_tokens"], 0)
        self.assertEqual(count_body["enable_thinking"], False)
        self.assertEqual(count_body["chat_template_kwargs"], {"enable_thinking": False})

    def test_get_models_is_passive_on_cold_on_demand_and_forwards_when_warm(self):
        probe_state = {"backend_running": False, "paths": []}

        class OnDemandStub(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_GET(self):
                probe_state["paths"].append(self.path)
                if self.path == "/healthz":
                    raw = json.dumps({
                        "status": "ok",
                        "on_demand": True,
                        "backend_running": probe_state["backend_running"],
                    }).encode("utf-8")
                elif self.path.startswith("/v1/models"):
                    raw = json.dumps({
                        "object": "list",
                        "data": [{"id": "live-warm-model", "object": "model", "owned_by": "fluxibri"}],
                    }).encode("utf-8")
                else:
                    raw = b"{}"
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                self.end_headers()
                self.wfile.write(raw)

        plant = Stub(Plant)
        upstream = Stub(OnDemandStub)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "text": {
                "base": upstream.url + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": True,
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
            },
            "rocm": {
                "base": "http://127.0.0.1:19998/v1",
                "capability": "text",
                "draw_w": 250.0,
                "max_inflight": 2,
                "on_demand": True,
                "models": ["qwen3.5-9b"],
                "family": "qwen",
                "accelerator": "gpu",
                "size_class": "medium",
            },
        }
        pools = {"aliases": {"fleet": [{"model": "rocm:qwen3.5-9b"}]}}
        gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "rocm:qwen3.5-9b",
            "MODEL_LARGE": "text:gemma-4-12b",
            "MODEL_POOLS_JSON": json.dumps(pools),
        })
        self.addCleanup(gate.close)

        # Cold standby: GET /v1/models must NOT touch upstream /v1/models (0 wakes).
        status, body = gate.get("/v1/models")
        self.assertEqual(status, 200)
        self.assertEqual(body["object"], "list")
        self.assertEqual(probe_state["paths"], ["/healthz"])
        by_id = {item["id"]: item for item in body["data"]}
        self.assertNotIn("live-warm-model", by_id)
        self.assertEqual(by_id["fleet"]["owned_by"], "fluxibri-pool")
        self.assertEqual(by_id["swarm"]["owned_by"], "fluxibri-pool")
        self.assertEqual(by_id["rocm:qwen3.5-9b"], {
            "id": "rocm:qwen3.5-9b",
            "object": "model",
            "owned_by": "fluxibri-channel",
            "family": "qwen",
            "accelerator": "gpu",
            "size_class": "medium",
        })
        self.assertEqual(by_id["text:gemma-4-12b"], {
            "id": "text:gemma-4-12b",
            "object": "model",
            "owned_by": "fluxibri-channel",
            "family": "gemma",
            "accelerator": "apple",
            "size_class": "large",
        })

        # Once warm (after WarmProbe cache expires), GET /v1/models forwards live models too.
        probe_state["backend_running"] = True
        time.sleep(1.1)
        status, body = gate.get("/v1/models")
        self.assertEqual(status, 200)
        self.assertIn("/v1/models", probe_state["paths"])
        ids = [item["id"] for item in body["data"]]
        self.assertEqual(ids[0], "live-warm-model")
        self.assertIn("fleet", ids)
        self.assertIn("text:gemma-4-12b", ids)

    def test_chat_completions_pre_proxy_validation_never_wakes_upstream(self):
        STATE.update(snapshot={"pv_w": 0.0, "load_w": 120.0, "battery_soc": 10.0},
                     status=200, requests=[])
        hits = []

        class CountingStub(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_GET(self):
                hits.append(("GET", self.path))
                self.send_response(200)
                self.end_headers()

            def do_POST(self):
                hits.append(("POST", self.path))
                self.send_response(200)
                self.end_headers()

        plant = Stub(Plant)
        upstream = Stub(CountingStub)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "text": {
                "base": upstream.url + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": True,
                "models": ["gemma-12b"],
            }
        }
        for mode in ("on", "off"):
            gate = Gate(plant.url, upstream.url, {
                "POWERGATE_MODE": mode,
                "CHANNELS_JSON": json.dumps(channels),
                "MODEL_SMALL": "text:gemma-12b",
                "MODEL_LARGE": "text:gemma-12b",
            })
            self.addCleanup(gate.close)

            def post_raw(raw_bytes):
                req = urllib.request.Request(
                    gate.url + "/v1/chat/completions",
                    data=raw_bytes,
                    method="POST",
                    headers={"Content-Type": "application/json"},
                )
                try:
                    with urllib.request.urlopen(req, timeout=10) as resp:
                        return resp.status, json.loads(resp.read())
                except urllib.error.HTTPError as err:
                    return err.code, json.loads(err.read())

            bad_bodies = (
                (b"", "valid JSON object"),
                (b"{not valid json", "valid JSON object"),
                (b"[]", "valid JSON object"),
                (b"null", "valid JSON object"),
                (b'"hello"', "valid JSON object"),
                (b'{"model":"x","messages":[{"content":NaN}]}', "valid JSON object"),
                (b'{"model":"x"}', "non-empty messages array"),
                (b'{"model":"x","messages":null}', "non-empty messages array"),
                (b'{"model":"x","messages":"hi"}', "non-empty messages array"),
                (b'{"model":"x","messages":{}}', "non-empty messages array"),
                (b'{"model":"x","messages":[]}', "non-empty messages array"),
                (b'{"model":"x","messages":["hello"]}', "must be a JSON object"),
                (b'{"model":"x","messages":[null]}', "must be a JSON object"),
                (b'{"model":"x","messages":[{"role":"user","content":"ok"},42]}', "must be a JSON object"),
            )
            for raw_bytes, snippet in bad_bodies:
                with self.subTest(mode=mode, raw=raw_bytes):
                    status, body = post_raw(raw_bytes)
                    self.assertEqual(status, 400)
                    self.assertEqual(body["error"]["type"], "bad_request")
                    self.assertIn(snippet, body["error"]["message"])
        self.assertEqual(hits, [])

    def test_unknown_model_routing_is_consistent_across_mode_on_mode_off_and_bypass(self):
        STATE.update(snapshot={"pv_w": 1500.0, "load_w": 100.0, "battery_soc": 50.0},
                     status=200, requests=[])
        plant = Stub(Plant)
        rocm = Stub(tagged_upstream("rocm"))
        text = Stub(tagged_upstream("text"))
        for stub in (plant, rocm, text):
            self.addCleanup(stub.close)
        channels = {
            "rocm": {"base": rocm.url + "/v1", "capability": "text",
                     "draw_w": 250.0, "max_inflight": 1, "models": ["rocm-large"]},
            "text": {"base": text.url + "/v1", "capability": "text",
                     "draw_w": 35.0, "max_inflight": 1, "models": ["text-small"]},
        }
        payload = {
            "model": "nonexistent-model-xyz-99999",
            "messages": [{"role": "user", "content": "hi"}],
        }
        for mode in ("on", "off"):
            gate = Gate(plant.url, text.url, {
                "POWERGATE_MODE": mode,
                "BYPASS_TOKEN": "bypass-secret-1234",
                "CHANNELS_JSON": json.dumps(channels),
                "MODEL_SMALL": "text:text-small",
                "MODEL_LARGE": "rocm:rocm-large",
            })
            self.addCleanup(gate.close)
            status, headers, _body = gate.post(payload)
            self.assertEqual(status, 200)
            self.assertEqual(headers["X-Fluxibri-Channel"], "rocm")
            self.assertEqual(headers["X-Power-Model"], "rocm-large")
            self.assertEqual(json.loads(STATE["requests"][-1]["body"])["model"], "rocm-large")

            # Bypass (!metered) preserves unknown model verbatim on the default "text" channel.
            status, headers, _body = gate.post(payload, {"X-Power-Bypass": "bypass-secret-1234"})
            self.assertEqual(status, 200)
            self.assertEqual(headers["X-Fluxibri-Channel"], "text")
            self.assertEqual(
                json.loads(STATE["requests"][-1]["body"])["model"],
                "nonexistent-model-xyz-99999",
            )

    def test_channels_emits_declarative_metadata_only_when_configured(self):
        STATE.update(snapshot={"pv_w": 1500, "load_w": 100, "battery_soc": 50},
                     status=200, requests=[])
        plant = Stub(Plant)
        upstream = Stub(Upstream)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)
        channels = {
            "text": {
                "base": upstream.url + "/v1", "capability": "text",
                "draw_w": 35.0, "max_inflight": 1, "models": ["gemma-12b"],
                "family": "gemma", "accelerator": "apple", "size_class": "large",
            },
            "partial": {
                "base": "http://192.0.2.21:8080/v1", "capability": "text",
                "draw_w": 20.0, "max_inflight": 1, "models": ["qwen-9b"],
                "family": "qwen", "accelerator": "npu",
            },
            "bare": {
                "base": "http://192.0.2.22:8080/v1", "capability": "text",
                "draw_w": 15.0, "max_inflight": 1, "models": ["plain"],
            },
        }
        gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_SMALL": "bare:plain",
            "MODEL_LARGE": "text:gemma-12b",
        })
        self.addCleanup(gate.close)
        status, body = gate.get("/channels")
        self.assertEqual(status, 200)
        by_name = {row["name"]: row for row in body["channels"]}
        self.assertEqual(by_name["text"]["family"], "gemma")
        self.assertEqual(by_name["text"]["accelerator"], "apple")
        self.assertEqual(by_name["text"]["size_class"], "large")
        self.assertEqual(by_name["partial"]["family"], "qwen")
        self.assertEqual(by_name["partial"]["accelerator"], "npu")
        self.assertNotIn("size_class", by_name["partial"])
        for field in ("family", "accelerator", "size_class"):
            self.assertNotIn(field, by_name["bare"])

    def test_power_emits_burst_verdict_across_surplus_stale_and_mode_off(self):
        STATE.update(snapshot={"pv_w": 700.0, "load_w": 100.0, "battery_soc": 50.0},
                     status=200, requests=[])
        plant = Stub(Plant)
        upstream = Stub(Upstream)
        for stub in (plant, upstream):
            self.addCleanup(stub.close)

        # Sufficient surplus at exact default boundary (700 - 100 - 100 reserve = 500 W).
        gate = Gate(plant.url, upstream.url, {"ENERGY_TTL": "0", "POLICY_JSON": ""})
        self.addCleanup(gate.close)
        status, body = gate.get("/power")
        self.assertEqual(status, 200)
        self.assertTrue(body["decision"]["allowed"])
        self.assertEqual(body["burst"], {"allowed": True, "min_surplus_w": 500.0})
        self.assertIsInstance(body["burst"]["min_surplus_w"], float)

        # Below burst_min_surplus_w even while interactive large text is allowed (499.9 >= 450).
        STATE["snapshot"] = {"pv_w": 699.9, "load_w": 100.0, "battery_soc": 50.0}
        status, body = gate.get("/power")
        self.assertEqual(status, 200)
        self.assertTrue(body["decision"]["allowed"])
        self.assertEqual(body["decision"]["tier"], "large")
        self.assertEqual(body["burst"], {"allowed": False, "min_surplus_w": 500.0})

        # Battery buffer allows small text at night, but burst requires live surplus.
        STATE["snapshot"] = {"pv_w": 0.0, "load_w": 100.0, "battery_soc": 85.0}
        status, body = gate.get("/power")
        self.assertEqual(status, 200)
        self.assertTrue(body["decision"]["allowed"])
        self.assertEqual(body["burst"], {"allowed": False, "min_surplus_w": 500.0})

        # Background class refused below batch threshold -> burst must also be false.
        STATE["snapshot"] = {"pv_w": 800.0, "load_w": 100.0, "battery_soc": 50.0}
        status, body = gate.get("/power?class=background")
        self.assertEqual(status, 200)
        self.assertFalse(body["decision"]["allowed"])
        self.assertEqual(body["burst"], {"allowed": False, "min_surplus_w": 500.0})

        # Custom zero burst_min_surplus_w still fails closed when decision.allowed is False.
        STATE["snapshot"] = {"pv_w": 200.0, "load_w": 100.0, "battery_soc": 0.0}
        zero_gate = Gate(plant.url, upstream.url, {
            "ENERGY_TTL": "0",
            "POLICY_JSON": '{"burst_min_surplus_w": 0}',
        })
        self.addCleanup(zero_gate.close)
        status, body = zero_gate.get("/power")
        self.assertEqual(status, 200)
        self.assertFalse(body["decision"]["allowed"])
        self.assertEqual(body["burst"], {"allowed": False, "min_surplus_w": 0.0})
        self.assertIsInstance(body["burst"]["min_surplus_w"], float)

        # Stale / unreachable exporter must fail closed on burst.
        stale_gate = Gate("http://127.0.0.1:1", upstream.url, {"ENERGY_TTL": "0", "POLICY_JSON": ""})
        self.addCleanup(stale_gate.close)
        status, body = stale_gate.get("/power")
        self.assertEqual(status, 200)
        self.assertFalse(body["decision"]["allowed"])
        self.assertEqual(body["burst"], {"allowed": False, "min_surplus_w": 500.0})

        # Mode off always allows burst regardless of configured threshold.
        off_gate = Gate(plant.url, upstream.url, {
            "POWERGATE_MODE": "off",
            "POLICY_JSON": '{"burst_min_surplus_w": 20000}',
        })
        self.addCleanup(off_gate.close)
        status, body = off_gate.get("/power")
        self.assertEqual(status, 200)
        self.assertEqual(body["burst"], {"allowed": True, "min_surplus_w": 20000.0})


if __name__ == "__main__":
    unittest.main()

class WindowFeasibilityTest(unittest.TestCase):
    """Theil-Sen robustness and the (open, length) window, the two numbers
    the literature adds: arXiv 2310.19343 (quantile slopes) and
    arXiv 2610.13047 (dispatch what can finish)."""

    def make(self):
        import server
        return server.Sampler(None, 1.0, 0.0, None)

    def feed(self, sampler, values, step=60.0):
        now = time.monotonic() - step * len(values)
        for i, v in enumerate(values):
            sampler.samples.append((now + i * step, v))

    def test_theil_sen_survives_a_cloud_outlier(self):
        sampler = self.make()
        ramp = [200.0 + 40.0 * i for i in range(11)]
        ramp[2] -= 900.0                      # off-centre: dead-centre points have zero leverage
        self.feed(sampler, ramp)
        ts = sampler.forecast()[0]["w_per_min"]
        xs = list(range(len(ramp)))
        mx = sum(xs) / len(xs)
        my = sum(ramp) / len(ramp)
        ols = sum((x - mx) * (y - my) for x, y in zip(xs, ramp)) / \
              sum((x - mx) ** 2 for x in xs)
        self.assertLess(abs(ts - 40.0) / 40.0, 0.15)   # the truth is 40 W/min
        self.assertGreater(abs(ols - 40.0), abs(ts - 40.0))  # OLS is further off

    def test_below_bar_rising_opens_without_a_length(self):
        sampler = self.make()
        self.feed(sampler, [400.0, 500.0, 600.0])
        start, length = sampler.forecast(900.0)[1:]
        self.assertIsNotNone(start)
        self.assertGreater(start, 0.0)
        self.assertIsNone(length)             # a rising line does not close

    def test_open_and_falling_reports_how_long_it_holds(self):
        sampler = self.make()
        self.feed(sampler, [1400.0, 1300.0, 1200.0])
        start, length = sampler.forecast(900.0)[1:]
        self.assertEqual(start, 0.0)
        self.assertIsNotNone(length)          # 200 W above the bar, -100 W/min
        self.assertTrue(60.0 < length < 240.0)

    def test_open_and_rising_names_no_close(self):
        sampler = self.make()
        self.feed(sampler, [1000.0, 1100.0, 1200.0])
        self.assertEqual(sampler.forecast(900.0)[1:], (0.0, None))

    def test_no_rise_no_window(self):
        sampler = self.make()
        self.feed(sampler, [500.0, 450.0, 400.0])
        self.assertEqual(sampler.forecast(900.0)[1:], (None, None))

    def test_beyond_the_horizon_stays_unknown(self):
        sampler = self.make()
        self.feed(sampler, [10.0, 20.0, 30.0])  # 10 W/min: bar at 87 min away
        self.assertEqual(sampler.forecast(900.0)[1:], (None, None))

    def test_too_few_samples_answer_none_not_zero(self):
        sampler = self.make()
        sampler.samples.append((time.monotonic(), 500.0))
        self.assertEqual(sampler.forecast(900.0)[1:], (None, None))

    def test_downsampling_caps_pairs_and_keeps_both_endpoints(self):
        from forecast import TREND_MAX_POINTS, _sample_points

        for count in (TREND_MAX_POINTS, 2 * TREND_MAX_POINTS - 1, 512):
            with self.subTest(count=count):
                points = [(stamp, 400.0 + stamp) for stamp in range(count)]
                sampled = _sample_points(points)
                self.assertEqual(len(sampled), TREND_MAX_POINTS)
                self.assertEqual((sampled[0], sampled[-1]), (points[0], points[-1]))
                self.assertEqual(sampled, sorted(set(sampled)))

    def test_window_uses_the_reported_slope_and_snapshot_time(self):
        from forecast import estimate

        points = ((0.0, 900.0), (60.0, 840.0), (120.0, 780.0))
        trend, start, length = estimate(points, now=135.0, threshold=700.0)
        self.assertEqual((trend["w_per_min"], start, length), (-60.0, 0.0, 65.0))
        self.assertEqual(estimate(points, now=135.0), (trend, None, None))

    def test_out_of_range_trend_leaves_the_window_unknown(self):
        from forecast import estimate

        points = ((0.0, -1.6e308), (1.0, 0.0), (2.0, 1.6e308))
        trend, start, length = estimate(points, now=3.0, threshold=700.0)
        self.assertIsNone(trend["w_per_min"])
        self.assertEqual((start, length), (None, None))

    def test_trend_and_window_are_thread_safe_under_concurrent_writes(self):
        sampler = self.make()
        errors = []
        stop = threading.Event()

        def writer():
            t = time.monotonic()
            for i in range(400):
                with sampler.lock:
                    sampler._record(t + i * 0.5, 500.0 + (i % 50) * 10.0)
            stop.set()

        def reader():
            try:
                while not stop.is_set():
                    sampler.forecast(700.0)
            except Exception as exc:
                errors.append(exc)

        w = threading.Thread(target=writer)
        r = threading.Thread(target=reader)
        w.start()
        r.start()
        w.join(timeout=5)
        r.join(timeout=5)
        self.assertEqual(errors, [])

    def test_sampler_fails_closed_on_oversized_exporter_response(self):
        import server

        sampler = self.make()
        sampler.endpoint = "http://127.0.0.1:9100/energy"

        class OversizedResponse:
            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

            def read(self, n=-1):
                return b"x" * (server.MAX_SAMPLER_BODY_BYTES + 1 if n < 0 else n)

        with mock.patch.object(
            server.config.network, "open_endpoint", return_value=OversizedResponse()
        ):
            reading = sampler.snapshot()
        self.assertTrue(reading.stale)
        self.assertIn("1 MiB", reading.error)

    def test_read_upstream_rejects_oversized_response(self):
        import server

        handler = object.__new__(server.Handler)
        channel = server.config.Channel(
            name="local", base="http://127.0.0.1:8080/v1", capability="text", timeout=10.0
        )

        class OversizedUpstream:
            status = 200
            headers = {"Content-Type": "application/json"}

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

            def read(self, n=-1):
                return b"y" * (server.MAX_UPSTREAM_BODY_BYTES + 1 if n < 0 else n)

        status, _headers, data = handler.read_upstream(OversizedUpstream(), channel)
        self.assertEqual(status, 502)
        self.assertIn(b"32 MiB", data)


class M2GreenGridAndPreProxyTest(unittest.TestCase):
    """Socket-free unit and HTTP handler tests for /energy v2 and pre-proxy 404."""

    def _invoke(self, settings, method, path, body=b"", headers=None, reading=None):
        import io
        from email.message import Message
        import server

        class FakeSampler:
            def __init__(self, snap):
                self.snap = snap
                self.calls = 0

            def snapshot(self):
                self.calls += 1
                return self.snap

            def forecast(self, _threshold=None):
                return ({"w_per_min": None, "samples": 0}, None, None)

        sampler = FakeSampler(reading or server.PowerReading(server.Signals(), age=0.0))
        handler = object.__new__(server.Handler)
        handler.settings = settings
        handler.sampler = sampler
        handler.reservations = server.Reservations()
        handler.energy = server.EnergyMeter()
        handler.circuits = server.Circuits()
        handler.ledger = server.ChannelLedger()
        handler.latencies = server.LatencyTracker()
        handler.warm_probe = server.WarmProbe()
        handler.active_requests = {}
        handler.wanted = {}
        handler.command = method
        handler.path = path
        handler.request_version = "HTTP/1.1"
        handler.client_address = ("127.0.0.1", 12345)
        handler.close_connection = False
        msg = Message()
        if body:
            msg["Content-Length"] = str(len(body))
        for k, v in (headers or {}).items():
            msg[k] = v
        handler.headers = msg
        handler.rfile = io.BytesIO(body)
        handler.wfile = io.BytesIO()
        captured = {}

        def send_json(status, payload, extra_headers=None):
            captured["status"] = status
            captured["body"] = payload
            captured["headers"] = {
                "X-Fluxibri-Request": getattr(handler, "request_id", ""),
                **(extra_headers or {}),
            }

        handler.send_json = send_json
        if method == "POST":
            handler.do_POST()
        else:
            handler.do_GET()
        return captured, sampler

    def test_telemetry_v2_aliases_ranges_and_sampler_invalidation(self):
        import policy
        import server
        import telemetry

        # Canonical keys and negative surplus price.
        s1 = telemetry.signals_from({
            "pv_w": 0, "grid_renewable_pct": 82.5,
            "grid_co2_g_kwh": 95.0, "surplus_price_eur_kwh": -0.05,
        })
        self.assertEqual((s1.grid_renewable_pct, s1.grid_co2_g_kwh, s1.surplus_price_eur_kwh),
                         (82.5, 95.0, -0.05))
        # Alias priority order.
        s2 = telemetry.signals_from({
            "pv_w": 0, "renewable_share_pct": 78, "green_grid_pct": 40,
            "co2_g_kwh": 110, "carbon_intensity_g_kwh": 220,
            "spot_price_eur_kwh": -0.01,
        })
        self.assertEqual((s2.grid_renewable_pct, s2.grid_co2_g_kwh, s2.surplus_price_eur_kwh),
                         (78.0, 110.0, -0.01))
        s3 = telemetry.signals_from({
            "pv_w": 0, "green_grid_pct": 100.0, "carbon_intensity_g_kwh": 0.0,
        })
        self.assertEqual((s3.grid_renewable_pct, s3.grid_co2_g_kwh, s3.surplus_price_eur_kwh),
                         (100.0, 0.0, None))
        # Invalid values fail closed.
        for bad in (
            {"pv_w": 0, "grid_renewable_pct": 100.1},
            {"pv_w": 0, "grid_renewable_pct": -0.1},
            {"pv_w": 0, "grid_renewable_pct": "nan"},
            {"pv_w": 0, "grid_renewable_pct": True},
            {"pv_w": 0, "renewable_share_pct": "bad"},
            {"pv_w": 0, "grid_co2_g_kwh": -0.1},
            {"pv_w": 0, "co2_g_kwh": "inf"},
            {"pv_w": 0, "surplus_price_eur_kwh": "nan"},
            {"pv_w": 0, "spot_price_eur_kwh": False},
        ):
            with self.subTest(bad=bad):
                with self.assertRaises(ValueError):
                    telemetry.signals_from(bad)

        # Invalid v2 reading invalidates Sampler immediately (fail-closed).
        sampler = server.Sampler("http://127.0.0.1:9100/energy", 1.0, 0.0, policy.Policy())

        class Reply:
            def __init__(self, blob):
                self.blob = blob

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

            def read(self, _n=-1):
                return self.blob

        bad_blob = json.dumps({"pv_w": 1200, "grid_renewable_pct": 105}).encode("utf-8")
        with mock.patch.object(server.config.network, "open_endpoint", return_value=Reply(bad_blob)):
            reading = sampler.snapshot()
        self.assertTrue(reading.stale)
        self.assertIn("grid_renewable_pct", reading.error)

    def test_power_echoes_present_v2_signals_and_enforces_co2_veto_and_stale(self):
        import config
        import server

        settings = config.load({
            "POWERGATE_MODE": "on",
            "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
            "MODEL_VISION": "vision:vl",
            "VOICE_ALIAS": "voice:v",
            "CHANNELS_JSON": json.dumps({
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                "vision": {"base": "http://127.0.0.1:8082/v1", "capability": "vision"},
                "voice": {"base": "http://127.0.0.1:8092/v1", "capability": "voice"},
            }),
            "POLICY_JSON": json.dumps({"allow_green_grid": True}),
        })
        # v1 snapshot omits all 3 optional v2 keys.
        v1_res, _ = self._invoke(
            settings, "GET", "/power",
            reading=server.PowerReading(server.Signals(pv_w=0.0, load_w=120.0), age=1.0),
        )
        self.assertEqual(v1_res["status"], 200)
        for key in ("grid_renewable_pct", "grid_co2_g_kwh", "surplus_price_eur_kwh"):
            self.assertNotIn(key, v1_res["body"]["signals"])
        self.assertFalse(v1_res["body"]["decision"]["allowed"])

        # Clean negative spot price admits interactive small with reason "green_grid",
        # while vision, voice, burst, and background remain refused.
        clean = server.PowerReading(
            server.Signals(pv_w=0.0, load_w=120.0, surplus_price_eur_kwh=-0.05, grid_co2_g_kwh=90.0),
            age=1.0,
        )
        res, _ = self._invoke(settings, "GET", "/power", reading=clean)
        self.assertEqual(res["body"]["signals"]["surplus_price_eur_kwh"], -0.05)
        self.assertEqual(res["body"]["signals"]["grid_co2_g_kwh"], 90.0)
        self.assertNotIn("grid_renewable_pct", res["body"]["signals"])
        self.assertTrue(res["body"]["decision"]["allowed"])
        self.assertEqual(res["body"]["decision"]["tier"], "small")
        self.assertEqual(res["body"]["decision"]["reason"], "green_grid")
        self.assertFalse(res["body"]["burst"]["allowed"])
        self.assertFalse(res["body"]["vision"]["allowed"])
        self.assertFalse(res["body"]["voice"]["allowed"])

        bg, _ = self._invoke(settings, "GET", "/power?class=background", reading=clean)
        self.assertFalse(bg["body"]["decision"]["allowed"])

        # CO2 veto overrides negative spot price.
        dirty = server.PowerReading(
            server.Signals(pv_w=0.0, load_w=120.0, surplus_price_eur_kwh=-0.05, grid_co2_g_kwh=200.0),
            age=1.0,
        )
        dirty_res, _ = self._invoke(settings, "GET", "/power", reading=dirty)
        self.assertFalse(dirty_res["body"]["decision"]["allowed"])

        # Stale green-grid signal fails closed even with allow_green_grid=True.
        stale = server.PowerReading(
            server.Signals(pv_w=0.0, load_w=120.0, grid_renewable_pct=95.0, grid_co2_g_kwh=40.0),
            age=60.0, stale=True, error="exporter sample is older than ENERGY_STALE_MAX",
        )
        stale_res, _ = self._invoke(settings, "GET", "/power", reading=stale)
        self.assertFalse(stale_res["body"]["decision"]["allowed"])
        self.assertEqual(server.refusal_code(stale_res["body"]["decision"]["reason"]), "stale_signal")

        # Default allow_green_grid=False refuses even clean renewable grid.
        default_settings = config.load({
            "POWERGATE_MODE": "on",
            "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
        })
        def_res, _ = self._invoke(default_settings, "GET", "/power", reading=clean)
        self.assertFalse(def_res["body"]["decision"]["allowed"])

    def test_unsupported_post_paths_fail_pre_proxy_with_zero_upstream_or_sampler_calls(self):
        import config
        import server

        for mode in ("on", "off"):
            env = {
                "POWERGATE_MODE": mode,
                "BYPASS_TOKEN": "bypass-secret-1234",
                "CHANNELS_JSON": json.dumps({
                    "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                             "on_demand": True, "models": ["gemma"]},
                }),
            }
            if mode == "on":
                env["ENERGY_ENDPOINT"] = "http://127.0.0.1:9100/energy"
            settings = config.load(env)
            for path in (
                "/v1/messages",
                "/v1/messages/count_tokens",
                "/v1/responses",
                "/v1/responses?stream=true",
                "/v1/completions",
                "/v1/models",
            ):
                with self.subTest(mode=mode, path=path):
                    body = json.dumps({"model": "gemma", "messages": [{"role": "user", "content": "hi"}]}).encode()
                    with mock.patch.object(server.Handler, "proxy", side_effect=AssertionError("proxy must not run")):
                        res, sampler = self._invoke(
                            settings, "POST", path, body=body,
                            headers={"X-Power-Bypass": "bypass-secret-1234"},
                        )
                    self.assertEqual(res["status"], 404)
                    self.assertEqual(sampler.calls, 0)
                    self.assertEqual(res["body"], {
                        "error": {
                            "type": "unsupported_endpoint",
                            "code": "unsupported_endpoint",
                            "message": server.UNSUPPORTED_ENDPOINT_MESSAGE,
                        }
                    })
                    self.assertEqual(res["headers"]["X-Fluxibri-Error-Type"], "unsupported_endpoint")
                    self.assertEqual(res["headers"]["X-Fluxibri-Error-Code"], "unsupported_endpoint")
                    self.assertTrue(res["headers"]["X-Fluxibri-Request"])
