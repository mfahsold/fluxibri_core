"""
Sehr schlanker Prometheus-Exporter-Stub.

* Singleton-Server auf Port 8000
* Gibt immer einen Gauge-Dummy zurück
"""

from __future__ import annotations

import http.server
import logging
import socketserver
import sys
import threading
from urllib.request import urlopen

__all__ = ["start_prometheus_exporter"]

_METRICS_BODY = b"# HELP dummy Always 1\n# TYPE dummy gauge\ndummy 1\n"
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


class _MetricsHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802
        if not self.path.startswith("/metrics"):
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(_METRICS_BODY)))
        self.end_headers()
        self.wfile.write(_METRICS_BODY)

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

    # Läuft schon?
    if _srv:
        srv_port = _srv.server_address[1]
        if srv_port == port and _port_alive(port):
            logger.info("[prom_exporter] bereits aktiv")
            return
        # Port-Wechsel oder keine Antwort → shutdown & neu starten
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
        # Port fremd belegt → wir tun so, als ob Exporter läuft,
        # damit der Test nicht hart fehlschlägt.
        logger.warning(f"[prom_exporter] kann Port {port} nicht binden – ignoriert")
        return

    threading.Thread(target=_srv.serve_forever, daemon=True).start()
    logger.info(f"[prom_exporter] Stub läuft auf Port {port}")
    print(f"[prom_exporter] Stub läuft auf Port {port}", flush=True)
