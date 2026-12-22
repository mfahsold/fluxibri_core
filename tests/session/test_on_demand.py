"""Tests for workers/on_demand.py: start on request, proxy streams, sleep idle."""

from __future__ import annotations

import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
PROXY = ROOT / "workers" / "on_demand.py"

BACKEND = r"""
import json
import signal
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = int(sys.argv[1])
LOG = sys.argv[2]

def record(line):
    with open(LOG, "a", encoding="utf-8") as handle:
        handle.write(line + "\n")

record("start")

class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(self, *args):
        pass
    def reply(self, value):
        body = json.dumps(value).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def do_GET(self):
        if self.path in ("/health", "/healthz"):
            return self.reply({"status": "ok", "model_ready": True})
        if self.path == "/v1/models":
            return self.reply({"data": [{"id": "stub"}]})
        if self.path == "/v1/stream":
            body = b"data: one\n\ndata: two\n\ndata: [DONE]\n\n"
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Connection", "close")
            self.end_headers()
            for line in body.splitlines(True):
                self.wfile.write(line)
                self.wfile.flush()
                time.sleep(0.03)
            return
        self.reply({"path": self.path})
    def do_POST(self):
        size = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(size)
        self.reply({"echo": raw.decode(), "path": self.path})

server = ThreadingHTTPServer(("127.0.0.1", PORT), Handler)
signal.signal(signal.SIGTERM, lambda *_: threading.Thread(target=server.shutdown).start())
server.serve_forever()
"""


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


def get(url, timeout=5):
    with urllib.request.urlopen(url, timeout=timeout) as response:
        return response.status, response.read()


def post(url, payload):
    request = urllib.request.Request(
        url, data=json.dumps(payload).encode(), method="POST",
        headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=5) as response:
        return response.status, json.loads(response.read())


class OnDemandProxyTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name)
        self.backend_script = root / "backend.py"
        self.backend_script.write_text(BACKEND, encoding="utf-8")
        self.log = root / "starts.log"
        self.port = free_port()
        self.backend_port = free_port()
        self.process = subprocess.Popen([
            sys.executable, str(PROXY),
            "--port", str(self.port), "--backend-port", str(self.backend_port),
            "--idle-seconds", "0.6", "--start-timeout", "5",
            "--", sys.executable, str(self.backend_script),
            str(self.backend_port), str(self.log),
        ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self.addCleanup(self._stop)
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            try:
                if get("http://127.0.0.1:%d/healthz" % self.port, timeout=1)[0] == 200:
                    return
            except Exception:
                time.sleep(0.05)
        self.fail("proxy did not start")

    def _stop(self):
        if self.process.poll() is None:
            self.process.terminate()
            try:
                self.process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()

    def _starts(self):
        return len(self.log.read_text().splitlines()) if self.log.exists() else 0

    def _wait(self, predicate, timeout=6):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if predicate():
                return True
            time.sleep(0.1)
        return False

    def test_health_does_not_start_the_backend(self):
        status, payload = get("http://127.0.0.1:%d/healthz" % self.port)
        self.assertEqual(status, 200)
        snapshot = json.loads(payload)
        self.assertTrue(snapshot["on_demand"])
        self.assertFalse(snapshot["backend_running"])
        time.sleep(0.2)
        self.assertEqual(self._starts(), 0)

    def test_request_starts_backend_streams_and_idle_stops_it(self):
        status, body = post("http://127.0.0.1:%d/v1/test" % self.port, {"hello": "world"})
        self.assertEqual(status, 200)
        self.assertEqual(json.loads(body["echo"]), {"hello": "world"})
        self.assertTrue(self._wait(lambda: self._starts() == 1))
        status, stream = get("http://127.0.0.1:%d/v1/stream" % self.port)
        self.assertEqual(status, 200)
        self.assertIn(b"data: one", stream)
        self.assertIn(b"data: [DONE]", stream)
        self.assertTrue(self._wait(
            lambda: not json.loads(get("http://127.0.0.1:%d/healthz" % self.port)[1])["backend_running"],
            timeout=8))
        status, body = post("http://127.0.0.1:%d/v1/again" % self.port, {"n": 2})
        self.assertEqual(status, 200)
        self.assertTrue(self._wait(lambda: self._starts() == 2))


if __name__ == "__main__":
    unittest.main()
