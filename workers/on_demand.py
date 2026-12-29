#!/usr/bin/env python3
"""On-demand HTTP worker proxy: start a local model backend on first request.

The proxy stays resident on the channel's public port and owns one backend
process. A request starts the backend if needed, waits for its readiness, and
is proxied unchanged (including streaming responses). After an idle window
without an active request the backend process group is stopped and its memory
is released; the next request starts it again.

Stdlib only, so every worker node can run it. When the compiled
``fluxibri-on-demand`` Rust binary is present (and ``FLUXIBRI_ON_DEMAND_PYTHON``
is not enabled), the CLI entrypoint hands off via ``os.execv`` so resident idle
proxies shed the Python interpreter footprint under the same service PID while
preserving instant stdlib rollback. Powergate remains the admission authority:
the proxy never decides whether work is allowed, it only starts the worker
after the gate has already routed an admitted request to this port.
"""

from __future__ import annotations

import argparse
import http.client
import json
import os
from pathlib import Path
import re
import signal
import socket
import subprocess
import sys
import threading
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOP_HEADERS = {
    "connection",
    "keep-alive",
    "proxy-authenticate",
    "proxy-authorization",
    "te",
    "trailers",
    "transfer-encoding",
    "upgrade",
}
DEFAULT_IDLE_SECONDS = 900.0
DEFAULT_START_TIMEOUT = 180.0
MAX_BODY_BYTES = 256 * 1024 * 1024
CLIENT_READ_TIMEOUT_S = 60.0


class _RequestBodyError(ValueError):
    def __init__(self, message, *, status=400):
        super().__init__(message)
        self.status = int(status)


def native_binary(script_path=None):
    """Return an executable fluxibri-on-demand Rust binary, or None for Python fallback."""
    if os.environ.get("FLUXIBRI_ON_DEMAND_PYTHON", "").strip().lower() in ("1", "true", "yes"):
        return None
    override = os.environ.get("FLUXIBRI_ON_DEMAND_BIN", "").strip()
    here = Path(script_path or __file__).resolve()
    candidates = []
    if override:
        candidates.append((Path(override), True))
    candidates.append((here.with_name("fluxibri-on-demand"), False))
    if len(here.parents) > 1:
        candidates.append((
            here.parents[1] / "build" / "cargo.noindex" / "release" / "fluxibri-on-demand",
            False,
        ))
    for candidate, explicit in candidates:
        if not (candidate.is_file() and os.access(candidate, os.X_OK)):
            continue
        try:
            if candidate.resolve() == here:
                continue
            if not explicit:
                with candidate.open("rb") as handle:
                    first_line = handle.readline(128)
                if first_line.startswith(b"#!") and b"python" in first_line.lower():
                    continue
        except OSError:
            continue
        return candidate
    return None


def _correlation_id(headers):
    if headers is not None:
        for name in ("X-Fluxibri-Request", "X-Request-ID"):
            values = headers.get_all(name, [])
            if len(values) == 1 and re.fullmatch(r"[A-Za-z0-9._-]{1,64}", values[0]):
                return values[0]
    return ""


def _write_log(message, *, flush=False):
    timestamp = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    sys.stderr.write("%s on-demand %s\n" % (timestamp, message))
    if flush:
        sys.stderr.flush()


def _json_reply(handler, status, payload):
    body = json.dumps(payload).encode("utf-8")
    handler.send_response(status)
    handler.send_header("Content-Type", "application/json")
    handler.send_header("Content-Length", str(len(body)))
    handler.end_headers()
    if handler.command != "HEAD":
        handler.wfile.write(body)


class Backend:
    """Own one backend process and start/stop it under a lock."""

    def __init__(self, command, *, host="127.0.0.1", port=8080,
                 idle_seconds=DEFAULT_IDLE_SECONDS,
                 start_timeout=DEFAULT_START_TIMEOUT,
                 ready_paths=("/health", "/healthz", "/v1/models"),
                 release_urls=()):
        if not command:
            raise ValueError("an on-demand backend needs a command after --")
        self.command = list(command)
        self.host = host
        self.port = int(port)
        self.idle_seconds = float(idle_seconds)
        self.start_timeout = float(start_timeout)
        self.ready_paths = tuple(ready_paths)
        self.release_urls = tuple(release_urls)
        self._lock = threading.Lock()
        self._start_lock = threading.Lock()
        self._process = None
        self._active = 0
        self._last_activity = time.monotonic()
        self._stop = threading.Event()
        self._monitor = threading.Thread(target=self._idle_loop,
                                         name="on-demand-idle", daemon=True)

    @property
    def running(self):
        with self._lock:
            return self._process is not None and self._process.poll() is None

    def _ready(self):
        for path in self.ready_paths:
            connection = http.client.HTTPConnection(self.host, self.port, timeout=1.0)
            try:
                connection.request("GET", path)
                response = connection.getresponse()
                response.read(1024)
                if 200 <= response.status < 300:
                    return True
            except (OSError, http.client.HTTPException):
                pass
            finally:
                connection.close()
        return False

    def _release_peers(self):
        for url in self.release_urls:
            parsed = urllib.parse.urlsplit(url)
            if parsed.scheme != "http" or (parsed.hostname or "").lower() not in ("127.0.0.1", "localhost", "::1") or not parsed.port:
                continue
            conn = http.client.HTTPConnection(parsed.hostname, parsed.port, timeout=5.0)
            try:
                conn.request("POST", parsed.path or "/_fluxibri/unload")
                resp = conn.getresponse()
                resp.read(256)
            except (OSError, http.client.HTTPException):
                pass
            finally:
                conn.close()

    def _spawn(self):
        with self._lock:
            if self._process is not None and self._process.poll() is None:
                return
        self._release_peers()
        with self._lock:
            if self._process is not None and self._process.poll() is None:
                return
            self._process = subprocess.Popen(
                self.command,
                stdin=subprocess.DEVNULL,
                start_new_session=True,
            )
            process = self._process
        deadline = time.monotonic() + self.start_timeout
        while time.monotonic() < deadline:
            if process.poll() is not None:
                with self._lock:
                    self._process = None
                raise RuntimeError("backend exited with status %s" % process.returncode)
            if self._ready():
                return
            time.sleep(0.2)
        self._stop_process()
        raise RuntimeError("backend did not become ready within %.0f s" % self.start_timeout)

    def ensure(self):
        with self._start_lock:
            self._spawn()

    def acquire(self):
        with self._lock:
            self._active += 1
            self._last_activity = time.monotonic()
        try:
            self.ensure()
        except Exception:
            self.release()
            raise

    def release(self):
        with self._lock:
            self._active = max(0, self._active - 1)
            self._last_activity = time.monotonic()

    def stop(self):
        with self._start_lock:
            self._stop_process()

    def unload_if_idle(self):
        """Stop an idle backend immediately; active requests stay undisturbed."""
        with self._start_lock:
            with self._lock:
                if self._active:
                    return False
            self._stop_process()
            return True

    def _stop_process(self, only_if_idle=False):
        with self._lock:
            if only_if_idle and (self._active or
                    time.monotonic() - self._last_activity < self.idle_seconds):
                return
            process = self._process
            self._process = None
        if process is None or process.poll() is not None:
            return
        try:
            os.killpg(process.pid, signal.SIGTERM)
        except (ProcessLookupError, PermissionError):
            try:
                process.terminate()
            except OSError:
                pass
        try:
            process.wait(timeout=10)
        except subprocess.TimeoutExpired:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except (ProcessLookupError, PermissionError):
                try:
                    process.kill()
                except OSError:
                    pass
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                pass

    def start_monitor(self):
        self._monitor.start()

    def close(self):
        self._stop.set()
        self.stop()

    def _idle_loop(self):
        while not self._stop.wait(min(5.0, max(0.2, self.idle_seconds / 2.0))):
            with self._lock:
                idle = (self._active == 0 and
                        time.monotonic() - self._last_activity >= self.idle_seconds)
            if idle:
                with self._start_lock:
                    self._stop_process(only_if_idle=True)

    def status(self):
        with self._lock:
            return {
                "backend_running": self._process is not None and self._process.poll() is None,
                "active_requests": self._active,
                "idle_seconds": self.idle_seconds,
                "last_activity_age_s": round(time.monotonic() - self._last_activity, 1),
            }


class Handler(BaseHTTPRequestHandler):
    timeout = CLIENT_READ_TIMEOUT_S
    protocol_version = "HTTP/1.1"

    def log_message(self, format, *args):  # noqa: A002 - stdlib signature
        if getattr(self.server, "quiet", False):
            return
        _write_log(format % args)

    def log_error(self, format, *args):  # noqa: A002 - may contain a raw request
        value = args[0] if args else ""
        status = str(int(value)) if isinstance(value, int) else str(value)
        if not re.fullmatch(r"[0-9]{3}", status):
            status = "-"
        self.log_message("protocol_error status=%s", status)

    def log_request(self, code="-", size="-"):
        # Paths and query strings can contain private job data. The proxy log
        # needs the method and result, not the original request target.
        method = getattr(self, "command", "") or ""
        if not re.fullmatch(r"[A-Z]{1,16}", method):
            method = "other"
        status = str(int(code)) if isinstance(code, int) else str(code)
        if not re.fullmatch(r"[0-9]{3}", status):
            status = "-"
        correlation = _correlation_id(getattr(self, "headers", None))
        if correlation:
            self.log_message("request method=%s status=%s id=%s", method, status, correlation)
        else:
            self.log_message("request method=%s status=%s", method, status)

    def _status(self, path=""):
        payload = {"status": "ok", "on_demand": True, **self.server.backend.status()}
        _json_reply(self, 200, payload)

    def _read_request_body(self):
        conn = getattr(self, "connection", None)
        if conn is not None and hasattr(conn, "settimeout"):
            conn.settimeout(CLIENT_READ_TIMEOUT_S)
        lengths = self.headers.get_all("Content-Length", ["0"])
        if self.headers.get("Transfer-Encoding") is not None or len(lengths) != 1:
            raise _RequestBodyError("send one Content-Length without Transfer-Encoding", status=400)
        try:
            length = int(lengths[0])
        except ValueError as error:
            raise _RequestBodyError("invalid Content-Length", status=400) from error
        if length < 0:
            raise _RequestBodyError("invalid Content-Length", status=400)
        if length > MAX_BODY_BYTES:
            raise _RequestBodyError("request body exceeds 256 MiB", status=413)
        if not length:
            return None
        try:
            data = self.rfile.read(length)
        except (TimeoutError, socket.timeout) as error:
            raise _RequestBodyError("request body read timed out", status=408) from error
        if len(data) != length:
            raise _RequestBodyError("incomplete request body", status=400)
        return data

    def _proxy(self):
        path = self.path.split("?", 1)[0]
        if path == "/_fluxibri/unload":
            if self.command != "POST":
                return _json_reply(self, 405, {"error": {
                    "type": "request", "message": "use POST for /_fluxibri/unload"}})
            try:
                self._read_request_body()
            except _RequestBodyError as error:
                self.close_connection = True
                return _json_reply(self, error.status, {"error": {
                    "type": "request_body", "message": str(error)}})
            except ValueError as error:
                self.close_connection = True
                return _json_reply(self, 400, {"error": {
                    "type": "request_body", "message": str(error)}})
            backend = self.server.backend
            if backend.unload_if_idle():
                return _json_reply(self, 200, {
                    "status": "unloaded", "on_demand": True, **backend.status()})
            return _json_reply(self, 409, {
                "status": "busy", "on_demand": True, **backend.status()})
        lightweight = path == "/healthz" or (
            path == "/health" and not getattr(self.server, "forward_health", False))
        if self.command in ("GET", "HEAD") and lightweight:
            return self._status()
        try:
            body = self._read_request_body()
        except _RequestBodyError as error:
            self.close_connection = True
            return _json_reply(self, error.status, {"error": {"type": "request_body", "message": str(error)}})
        except ValueError as error:
            self.close_connection = True
            return _json_reply(self, 400, {"error": {"type": "request_body", "message": str(error)}})
        backend = self.server.backend
        try:
            backend.acquire()
        except Exception as error:
            return _json_reply(self, 502, {"error": {
                "type": "upstream",
                "message": "on-demand backend failed to start: %s" % error}})
        connection = http.client.HTTPConnection(backend.host, backend.port, timeout=1800)
        response_started = False
        try:
            headers = {key: value for key, value in self.headers.items()
                       if key.lower() not in HOP_HEADERS | {"host", "content-length"}}
            if body is not None:
                headers["Content-Length"] = str(len(body))
            connection.request(self.command, self.path, body=body, headers=headers)
            response = connection.getresponse()
            self.send_response(response.status)
            length = response.getheader("Content-Length")
            for key, value in response.getheaders():
                if key.lower() in HOP_HEADERS or key.lower() == "content-length":
                    continue
                self.send_header(key, value)
            if length is not None:
                self.send_header("Content-Length", length)
            else:
                self.send_header("Connection", "close")
                self.close_connection = True
            self.end_headers()
            response_started = True
            if self.command != "HEAD":
                while True:
                    if hasattr(response, "read1"):
                        chunk = response.read1(8192)
                    else:
                        chunk = response.read(8192)
                    if not chunk:
                        if response.length is not None and response.length > 0:
                            raise http.client.IncompleteRead(b"", response.length)
                        break
                    self.wfile.write(chunk)
                    self.wfile.flush()
        except (OSError, http.client.HTTPException) as error:
            if response_started:
                # HTTP headers are already on the wire. A second response here
                # would corrupt the stream and can hide a truncated answer.
                self.close_connection = True
                correlation = _correlation_id(getattr(self, "headers", None))
                message = "backend_response_interrupted error=%s" % type(error).__name__
                if correlation:
                    message += " id=" + correlation
                _write_log(message, flush=True)
            else:
                try:
                    _json_reply(self, 502, {"error": {
                        "type": "upstream",
                        "message": "on-demand backend connection failed: %s" % error}})
                except OSError:
                    pass
        finally:
            connection.close()
            backend.release()

    do_GET = _proxy
    do_POST = _proxy
    do_PUT = _proxy
    do_DELETE = _proxy
    do_PATCH = _proxy
    do_HEAD = _proxy


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--backend-host", default="127.0.0.1")
    parser.add_argument("--backend-port", type=int, required=True)
    parser.add_argument("--idle-seconds", type=float, default=DEFAULT_IDLE_SECONDS)
    parser.add_argument("--start-timeout", type=float, default=DEFAULT_START_TIMEOUT)
    parser.add_argument("--ready-path", action="append", default=None)
    parser.add_argument("--release-url", action="append", default=[])
    parser.add_argument("--forward-health", action="store_true",
                        help="forward /health (may wake the backend); /healthz stays lightweight")
    parser.add_argument("--quiet", action="store_true")
    parser.add_argument("command", nargs=argparse.REMAINDER,
                        help="backend command after --")
    args = parser.parse_args(argv)
    command = list(args.command)
    if command and command[0] == "--":
        command = command[1:]
    if not command:
        parser.error("provide the backend command after --")
    args.command = command
    if args.ready_path is None:
        args.ready_path = ["/health", "/healthz", "/v1/models"]
    return args


def main(argv=None):
    args = parse_args(argv)
    backend = Backend(args.command, host=args.backend_host, port=args.backend_port,
                      idle_seconds=args.idle_seconds, start_timeout=args.start_timeout,
                      ready_paths=args.ready_path, release_urls=args.release_url)
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    server.daemon_threads = True
    server.backend = backend
    server.quiet = args.quiet
    server.forward_health = args.forward_health
    backend.start_monitor()
    stopping = threading.Event()

    def stop(signum, frame):
        if not stopping.is_set():
            stopping.set()
            threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        server.serve_forever(poll_interval=0.5)
    finally:
        backend.close()
        server.server_close()
    return 0


if __name__ == "__main__":
    _native = native_binary()
    if _native is not None:
        os.execv(str(_native), [str(_native), *sys.argv[1:]])
    raise SystemExit(main())
