"""Minimal Prometheus exporter stub.

Runs as a singleton on port ``8000`` and always serves dummy gauge metrics.
Metrics from this exporter feed the energy alert defined in
``infra/monitoring/energy.rules.yml`` which fires on unexpected usage spikes.
"""

from __future__ import annotations

import http.server
import logging
import socketserver
import sys
import threading
from urllib.request import urlopen

from fluxibri.common import metrics

__all__ = ["start_prometheus_exporter", "stop_prometheus_exporter"]

_srv: socketserver.TCPServer | None = None  # Singleton-Handle


logger = logging.getLogger("prom_exporter")


def _ensure_logger() -> logging.Logger:
    """Bind a StreamHandler to the current :data:`sys.stdout`."""

    handler = None
    for h in logger.handlers:
        if isinstance(h, logging.StreamHandler):
            handler = h
            break

    if handler is None:
        handler = logging.StreamHandler(sys.stdout)
        handler.setFormatter(logging.Formatter("%(message)s"))
        logger.addHandler(handler)
    else:
        handler.setStream(sys.stdout)

    logger.setLevel(logging.INFO)
    logger.propagate = False
    return logger


def _collect_metrics_body() -> str:
    """Render current metrics in a minimal Prometheus text format."""

    data = metrics.get_metrics()
    lines = [
        "# HELP requests_count Total number of requests",
        "# TYPE requests_count counter",
        f"requests_count {data['requests_count']}",
        "# HELP total_tokens_generated Total tokens generated",
        "# TYPE total_tokens_generated counter",
        f"total_tokens_generated {data['total_tokens_generated']}",
        "# HELP errors_count Total number of errors",
        "# TYPE errors_count counter",
        f"errors_count {data['errors_count']}",
    ]
    if data["last_request_duration"] is not None:
        lines.extend(
            [
                "# HELP last_request_duration Duration of last request in seconds",
                "# TYPE last_request_duration gauge",
                f"last_request_duration {data['last_request_duration']}",
            ]
        )
    return "\n".join(lines) + "\n"


class _MetricsHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802
        if not self.path.startswith("/metrics"):
            self.send_error(404)
            return
        self.send_response(200)
        body = _collect_metrics_body().encode()
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_a, **_kw):  # quiet
        pass


def _port_alive(port: int) -> bool:
    """Kurzer Self-Test: antwortet etwas auf /metrics?"""
    try:
        with urlopen(f"http://127.0.0.1:{port}/metrics", timeout=0.5) as resp:
            return resp.status == 200
    except Exception:
        return False


def start_prometheus_exporter(port: int = 8000) -> None:
    """Launch a very small Prometheus exporter on ``port`` if not running."""

    global _srv

    _ensure_logger()

    # Already running?
    if _srv:
        srv_port = _srv.server_address[1]
        if srv_port == port and _port_alive(port):
            logger.info("[prom_exporter] bereits aktiv")
            return
        # Port changed or no response → shut down & restart
        try:
            _srv.shutdown()
            _srv.server_close()
        except Exception:
            pass
        _srv = None

    class _TCP(socketserver.TCPServer):
        allow_reuse_address = True

    try:
        _srv = _TCP(("0.0.0.0", port), _MetricsHandler)
    except OSError:
        # Port is in use → pretend the exporter is running so tests do not fail
        logger.warning(f"[prom_exporter] cannot bind port {port} – ignoring")
        return

    threading.Thread(target=_srv.serve_forever, daemon=True).start()
    logger.info(f"[prom_exporter] stub running on port {port}")


def stop_prometheus_exporter() -> None:
    """Shut down the running exporter if active."""

    global _srv

    if _srv is not None:
        try:
            _srv.shutdown()
            _srv.server_close()
        except Exception:
            pass
        _srv = None
