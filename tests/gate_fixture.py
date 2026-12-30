"""Isolated test fixture spawning the real Rust `fluxibri-gate` binary."""

from __future__ import annotations

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request

from fluxibri.gate_config import gate_binary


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

CONFIG_KEYS = (
    "ENERGY_ENDPOINT", "ENERGY_TIMEOUT", "ENERGY_TTL", "ENERGY_STALE_MAX",
    "UPSTREAM_BASE", "POWERGATE_BIND", "POWERGATE_PORT", "POWERGATE_MODE",
    "POWERGATE_LISTEN_BACKLOG", "POWERGATE_CONTEXT_COUNT_TIMEOUT_S",
    "POLICY_JSON", "BYPASS_TOKEN", "MODEL_SMALL", "MODEL_LARGE",
    "CHANNELS_JSON", "MODEL_POOLS_JSON", "MODEL_VISION", "MODEL_VOICE",
    "VOICE_ALIAS", "FLUXIBRI_NETWORK_CONFIG",
)

STATE = {
    "snapshot": {"pv_w": 1000.0, "load_w": 100.0, "battery_soc": 50.0},
    "status": 200,
    "requests": [],
}


class _CaseInsensitiveHeaders(dict):
    """Mapping supporting case-insensitive HTTP header lookups."""

    def __init__(self, items):
        super().__init__(items)
        self._lower = {k.lower(): v for k, v in self.items()}

    def __getitem__(self, key):
        return self._lower[key.lower()]

    def get(self, key, default=None):
        return self._lower.get(key.lower(), default)

    def __contains__(self, key):
        return isinstance(key, str) and key.lower() in self._lower


def free_port() -> int:
    while True:
        with socket.socket() as probe:
            probe.bind(("127.0.0.1", 0))
            port = probe.getsockname()[1]
        if port != 8091:
            return port


def clean_env() -> dict:
    """Keep ambient Powergate shell variables out of isolated test instances."""
    return {key: value for key, value in os.environ.items() if key not in CONFIG_KEYS}


class Stub:
    """One loopback HTTP server with a handler driven by test state."""

    def __init__(self, handler_class):
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), handler_class)
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(
            target=self.server.serve_forever, kwargs={"poll_interval": 0.02}, daemon=True,
        )
        self.thread.start()

    @property
    def url(self) -> str:
        return "http://127.0.0.1:%d" % self.port

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()


class Plant(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_GET(self):
        STATE["plant_fetches"] = STATE.get("plant_fetches", 0) + 1
        blob = json.dumps(STATE["snapshot"]).encode("utf-8")
        self.send_response(STATE["status"])
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)


class Gate:
    """Isolated Rust `fluxibri-gate --experimental` process on a free loopback port."""

    def __init__(self, plant_url, upstream_url, extra_env=None, env_file=None, port=None):
        self.port = port or free_port()
        self._tmp_env = None
        if env_file:
            env_path = env_file
        else:
            values = {
                "ENERGY_ENDPOINT": plant_url + "/energy",
                "UPSTREAM_BASE": upstream_url + "/v1",
                "POWERGATE_BIND": "127.0.0.1",
                "POWERGATE_PORT": str(self.port),
                "ENERGY_TTL": "0.3",
                "ENERGY_STALE_MAX": "1",
                "POLICY_JSON": json.dumps(POLICY),
            }
            values.update(extra_env or {})
            tmp = tempfile.NamedTemporaryFile(
                "w", suffix=".env", prefix="fluxibri-gate-", delete=False, encoding="utf-8",
            )
            with tmp:
                for key, val in values.items():
                    if val is not None and str(val) != "":
                        tmp.write(f"{key}={val}\n")
            self._tmp_env = tmp.name
            env_path = self._tmp_env

        self.log_file = tempfile.NamedTemporaryFile(
            "w+", suffix=".log", prefix="fluxibri-gate-", delete=False, encoding="utf-8",
        )
        args = [
            str(gate_binary()),
            "--experimental",
            "--bind", "127.0.0.1",
            "--port", str(self.port),
            "--env", env_path,
        ]
        self.process = subprocess.Popen(
            args, env=clean_env(), stdout=subprocess.DEVNULL, stderr=self.log_file,
        )
        self.url = "http://127.0.0.1:%d" % self.port
        try:
            self.wait_until_up()
        except BaseException:
            self.close()
            raise

    def log_text(self) -> str:
        self.log_file.flush()
        with open(self.log_file.name, encoding="utf-8") as handle:
            return handle.read()

    def wait_until_up(self) -> None:
        deadline = time.monotonic() + 10
        while self.process.poll() is None and time.monotonic() < deadline:
            try:
                with urllib.request.urlopen(self.url + "/healthz", timeout=0.5):
                    return
            except (urllib.error.URLError, OSError) as exc:
                cause = getattr(exc, "reason", exc)
                if isinstance(cause, PermissionError):
                    raise AssertionError(f"loopback probe blocked by sandbox ({cause}):\n{self.log_text()}") from exc
                time.sleep(0.05)
        raise AssertionError("gate did not start:\n" + self.log_text())

    def post(self, payload, headers=None):
        return self.request("/v1/chat/completions", payload, headers)

    def request(self, path, payload, headers=None):
        body = json.dumps(payload).encode("utf-8") if payload is not None else b""
        req = urllib.request.Request(
            self.url + path, data=body, method="POST",
            headers={"content-type": "application/json", **(headers or {})},
        )
        try:
            with urllib.request.urlopen(req, timeout=10) as response:
                return response.status, _CaseInsensitiveHeaders(response.headers.items()), json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, _CaseInsensitiveHeaders(error.headers.items()), json.loads(error.read())

    def get(self, path):
        try:
            with urllib.request.urlopen(self.url + path, timeout=10) as response:
                return response.status, json.loads(response.read())
        except urllib.error.HTTPError as error:
            return error.code, json.loads(error.read())

    def close(self) -> None:
        if getattr(self, "process", None) is not None:
            self.process.terminate()
            try:
                self.process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()
        self.log_file.close()
        for path in (self.log_file.name, self._tmp_env):
            if path:
                try:
                    os.unlink(path)
                except OSError:
                    pass
